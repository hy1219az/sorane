// ocifederate fetches an OCI instance-principal security token
// from the Auth service federation endpoint, following the OCI
// SDK's X509 federation flow exactly, and writes the token plus
// the freshly generated session private key (the token is bound
// to the session public key) into a directory for the daemon's
// store (instance_file mode). It must run where the instance
// metadata endpoint is reachable (the a1-main host itself); the
// daemon, confined to the linejs network namespace, cannot reach
// it. A host timer re-runs this well before token expiry.
package main

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const metadataBase = "http://169.254.169.254/opc/v2"

func metadataGet(path string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		metadataBase+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer Oracle")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("metadata %s: status %d", path,
			resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

func sanitize(s string) string {
	r := strings.NewReplacer(
		"-----BEGIN CERTIFICATE-----", "",
		"-----END CERTIFICATE-----", "",
		"-----BEGIN PUBLIC KEY-----", "",
		"-----END PUBLIC KEY-----", "",
		"\n", "", "\r", "")
	return r.Replace(s)
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: ocifederate <output-dir>")
		os.Exit(2)
	}
	outDir := os.Args[1]

	instRaw, err := metadataGet("/instance/")
	if err != nil {
		fatal(err)
	}
	var inst struct {
		Region string `json:"region"`
	}
	if err := json.Unmarshal(instRaw, &inst); err != nil {
		fatal(err)
	}
	certPEM, err := metadataGet("/identity/cert.pem")
	if err != nil {
		fatal(err)
	}
	keyPEM, err := metadataGet("/identity/key.pem")
	if err != nil {
		fatal(err)
	}
	interPEM, err := metadataGet("/identity/intermediate.pem")
	if err != nil {
		fatal(err)
	}

	block, _ := pem.Decode(certPEM)
	if block == nil {
		fatal(fmt.Errorf("leaf cert: no pem block"))
	}
	leaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		fatal(err)
	}
	tenancy := ""
	for _, name := range leaf.Subject.Names {
		v, _ := name.Value.(string)
		if strings.HasPrefix(v, "opc-tenant:") {
			tenancy = strings.TrimPrefix(v, "opc-tenant:")
		}
		if strings.HasPrefix(v, "opc-identity:") {
			tenancy = strings.TrimPrefix(v, "opc-identity:")
		}
	}
	if tenancy == "" {
		fatal(fmt.Errorf("tenancy not found in leaf certificate subject"))
	}
	leafKey, err := parseKey(keyPEM)
	if err != nil {
		fatal(err)
	}
	fp := sha1.Sum(leaf.Raw)
	parts := make([]string, len(fp))
	for i, b := range fp {
		parts[i] = fmt.Sprintf("%02X", b)
	}
	fingerprint := strings.Join(parts, ":")

	sessionKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		fatal(err)
	}
	pubDER, err := x509.MarshalPKIXPublicKey(&sessionKey.PublicKey)
	if err != nil {
		fatal(err)
	}
	pubPEM := pem.EncodeToMemory(&pem.Block{
		Type: "PUBLIC KEY", Bytes: pubDER})

	payload, err := json.Marshal(map[string]any{
		"certificate": sanitize(string(certPEM)),
		"publicKey":   sanitize(string(pubPEM)),
		"intermediateCertificates": []string{
			sanitize(string(interPEM))},
	})
	if err != nil {
		fatal(err)
	}
	endpoint := fmt.Sprintf("https://auth.%s.oraclecloud.com/v1/x509",
		inst.Region)
	req, err := http.NewRequest(http.MethodPost, endpoint,
		bytes.NewReader(payload))
	if err != nil {
		fatal(err)
	}
	keyID := fmt.Sprintf("%s/fed-x509/%s", tenancy, fingerprint)
	if err := sign(req, payload, "application/json", leafKey, keyID); err != nil {
		fatal(err)
	}
	resp, err := (&http.Client{Timeout: 60 * time.Second}).Do(req)
	if err != nil {
		fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		fatal(fmt.Errorf("federation: status %d: %s",
			resp.StatusCode, strings.TrimSpace(string(body))[:300]))
	}
	var out struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(body, &out); err != nil || out.Token == "" {
		fatal(fmt.Errorf("federation: bad response"))
	}

	keyDER, err := x509.MarshalPKCS8PrivateKey(sessionKey)
	if err != nil {
		fatal(err)
	}
	keyOut := pem.EncodeToMemory(&pem.Block{
		Type: "PRIVATE KEY", Bytes: keyDER})
	if err := os.MkdirAll(outDir, 0o700); err != nil {
		fatal(err)
	}
	writeAtomic := func(name string, data []byte) error {
		tmp := filepath.Join(outDir, name+".tmp")
		if err := os.WriteFile(tmp, data, 0o400); err != nil {
			return err
		}
		return os.Rename(tmp, filepath.Join(outDir, name))
	}
	if err := writeAtomic("session_key.pem", keyOut); err != nil {
		fatal(err)
	}
	if err := writeAtomic("token.txt", []byte(out.Token)); err != nil {
		fatal(err)
	}
	exp := tokenExpiry(out.Token)
	fmt.Printf("federated ok: region=%s token_exp=%s\n",
		inst.Region, exp.Format(time.RFC3339))
}

func tokenExpiry(token string) time.Time {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return time.Time{}
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return time.Time{}
	}
	var claims struct {
		Exp int64 `json:"exp"`
	}
	if json.Unmarshal(raw, &claims) != nil {
		return time.Time{}
	}
	return time.Unix(claims.Exp, 0).UTC()
}

func parseKey(pemBytes []byte) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, fmt.Errorf("key: no pem block")
	}
	if k, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return k, nil
	} else if k8, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		key, ok := k8.(*rsa.PrivateKey)
		if !ok {
			return nil, fmt.Errorf("key: not RSA")
		}
		return key, nil
	}
	return nil, fmt.Errorf("key: parse failed")
}

// sign applies OCI request signing with the given key and keyId
// (the same header set the SDK's signer uses for a bodied POST).
func sign(req *http.Request, body []byte, contentType string,
	key *rsa.PrivateKey, keyID string) error {
	date := time.Now().UTC().Format(http.TimeFormat)
	host := req.URL.Host
	req.Header.Set("Date", date)
	req.Header.Set("Host", host)
	req.Header.Set("Content-Type", contentType)
	sum := sha256.Sum256(body)
	sha := base64.StdEncoding.EncodeToString(sum[:])
	req.Header.Set("X-Content-Sha256", sha)
	req.Header.Set("Content-Length", fmt.Sprintf("%d", len(body)))
	target := strings.ToLower(req.Method) + " " + req.URL.EscapedPath()
	lines := []string{
		"(request-target): " + target,
		"date: " + date,
		"host: " + host,
		"content-type: " + contentType,
		fmt.Sprintf("content-length: %d", len(body)),
		"x-content-sha256: " + sha,
	}
	headers := "(request-target) date host content-type " +
		"content-length x-content-sha256"
	h := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, h[:])
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", fmt.Sprintf(
		`Signature version="1",keyId="%s",algorithm="rsa-sha256",headers="%s",signature="%s"`,
		keyID, headers, base64.StdEncoding.EncodeToString(sig)))
	return nil
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "ocifederate:", err)
	os.Exit(1)
}
