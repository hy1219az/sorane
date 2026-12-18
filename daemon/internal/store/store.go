// Package store is the daemon's data layer: the chat data area IS OCI
// Object Storage (design §5.3). Records exist only as objects in the
// data area; nothing is accumulated locally beyond in-flight buffers.
// Access uses the OCI native REST API with API-key signing from an OCI
// config profile (the credential set the VM tooling already uses).
package store

import (
	"bufio"
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Config selects the OCI identity and data-area bucket.
type Config struct {
	OCIConfigPath string // OCI config file (default ~/.oci/config)
	OCIProfile    string // profile name (default DEFAULT)
	Namespace     string // Object Storage namespace
	Bucket        string
	Region        string // overrides the profile region when set
	// Mode selects the signing identity: "" or "api_key" uses the
	// config profile above; "instance_file" uses an OCI instance
	// principal security token + session private key held in
	// InstanceDir (token.txt + session_key.pem), refreshed out of
	// band by the ocifederate helper on the host (the daemon's
	// network namespace cannot reach the instance metadata
	// endpoint, so federation happens host-side).
	Mode        string
	InstanceDir string
}

type ociIdentity struct {
	user, tenancy, fingerprint, region string
	key                                *rsa.PrivateKey
	// keyIDOverride, when set, replaces the
	// tenancy/user/fingerprint keyId (instance principal mode:
	// "ST$<security token>").
	keyIDOverride string
	// For instance_file mode: where to re-read the token from,
	// and the mtime of the token/key pair currently loaded.
	tokenPath string
	keyPath   string
	loadedAt  time.Time
}

type Client struct {
	cfg  Config
	id   ociIdentity
	http *http.Client
	host string
}

func parseRSAKey(pemBytes []byte) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, fmt.Errorf("oci key: no pem block")
	}
	if k, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return k, nil
	} else if k8, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		key, ok := k8.(*rsa.PrivateKey)
		if !ok {
			return nil, fmt.Errorf("oci key: not RSA")
		}
		return key, nil
	}
	return nil, fmt.Errorf("oci key: parse failed")
}

func loadInstanceIdentity(cfg Config) (ociIdentity, error) {
	if cfg.InstanceDir == "" || cfg.Region == "" {
		return ociIdentity{}, fmt.Errorf(
			"instance_file mode needs instance_dir and region")
	}
	id := ociIdentity{
		region:    cfg.Region,
		tokenPath: filepath.Join(cfg.InstanceDir, "token.txt"),
		keyPath:   filepath.Join(cfg.InstanceDir, "session_key.pem"),
	}
	if err := id.refreshInstanceLocked(); err != nil {
		return ociIdentity{}, err
	}
	return id, nil
}

// refreshInstanceLocked (re)loads the security token + session
// key when the token file has changed since the last load.
func (id *ociIdentity) refreshInstanceLocked() error {
	st, err := os.Stat(id.tokenPath)
	if err != nil {
		return fmt.Errorf("instance token: %w", err)
	}
	if !id.loadedAt.IsZero() && !st.ModTime().After(id.loadedAt) {
		return nil
	}
	tok, err := os.ReadFile(id.tokenPath)
	if err != nil {
		return fmt.Errorf("instance token: %w", err)
	}
	pemBytes, err := os.ReadFile(id.keyPath)
	if err != nil {
		return fmt.Errorf("instance session key: %w", err)
	}
	key, err := parseRSAKey(pemBytes)
	if err != nil {
		return err
	}
	id.key = key
	id.keyIDOverride = "ST$" + strings.TrimSpace(string(tok))
	id.loadedAt = st.ModTime()
	return nil
}

func loadIdentity(cfg Config) (ociIdentity, error) {
	path := cfg.OCIConfigPath
	if path == "" {
		home, _ := os.UserHomeDir()
		path = filepath.Join(home, ".oci", "config")
	}
	prof := cfg.OCIProfile
	if prof == "" {
		prof = "DEFAULT"
	}
	f, err := os.Open(path)
	if err != nil {
		return ociIdentity{}, err
	}
	defer f.Close()
	vals := map[string]string{}
	current := ""
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			current = strings.Trim(line, "[]")
			continue
		}
		if current != prof {
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok {
			vals[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	keyPath := vals["key_file"]
	if strings.HasPrefix(keyPath, "~") {
		home, _ := os.UserHomeDir()
		keyPath = filepath.Join(home, keyPath[1:])
	}
	pemBytes, err := os.ReadFile(keyPath)
	if err != nil {
		return ociIdentity{}, fmt.Errorf("read oci key: %w", err)
	}
	key, err := parseRSAKey(pemBytes)
	if err != nil {
		return ociIdentity{}, err
	}
	id := ociIdentity{
		user: vals["user"], tenancy: vals["tenancy"],
		fingerprint: vals["fingerprint"], region: vals["region"], key: key,
	}
	if cfg.Region != "" {
		id.region = cfg.Region
	}
	if id.user == "" || id.tenancy == "" || id.region == "" {
		return ociIdentity{}, fmt.Errorf("oci profile %s incomplete", prof)
	}
	return id, nil
}

// New builds a store client.
func New(cfg Config) (*Client, error) {
	var id ociIdentity
	var err error
	if cfg.Mode == "instance_file" {
		id, err = loadInstanceIdentity(cfg)
	} else {
		id, err = loadIdentity(cfg)
	}
	if err != nil {
		return nil, err
	}
	if cfg.Namespace == "" || cfg.Bucket == "" {
		return nil, fmt.Errorf("store: namespace and bucket are required")
	}
	return &Client{
		cfg:  cfg,
		id:   id,
		http: &http.Client{Timeout: 60 * time.Second},
		host: fmt.Sprintf("objectstorage.%s.oraclecloud.com", id.region),
	}, nil
}

func (c *Client) objectURL(key string) string {
	return fmt.Sprintf("https://%s/n/%s/b/%s/o/%s",
		c.host, c.cfg.Namespace, c.cfg.Bucket, url.PathEscape(key))
}

func (c *Client) sign(req *http.Request, body []byte, contentType string) error {
	return c.signHost(req, body, contentType, c.host)
}

// signHost signs req for the given host with the client's identity.
// The data area is the usual target; other OCI REST endpoints
// (e.g. Vault secret bundles) share the same signing identity.
func (c *Client) signHost(req *http.Request, body []byte, contentType string, host string) error {
	if c.id.tokenPath != "" {
		if err := c.id.refreshInstanceLocked(); err != nil {
			return err
		}
	}
	date := time.Now().UTC().Format(http.TimeFormat)
	req.Header.Set("Date", date)
	req.Header.Set("Host", host)
	signing := []string{"(request-target)", "date", "host"}
	target := strings.ToLower(req.Method) + " " + req.URL.EscapedPath()
	if req.URL.RawQuery != "" {
		target += "?" + req.URL.RawQuery
	}
	lines := []string{"(request-target): " + target, "date: " + date, "host: " + host}
	if body != nil {
		sum := sha256.Sum256(body)
		sha := base64.StdEncoding.EncodeToString(sum[:])
		req.Header.Set("Content-Type", contentType)
		req.Header.Set("Content-Length", fmt.Sprintf("%d", len(body)))
		req.Header.Set("X-Content-Sha256", sha)
		signing = append(signing, "content-type", "content-length", "x-content-sha256")
		lines = append(lines,
			"content-type: "+contentType,
			fmt.Sprintf("content-length: %d", len(body)),
			"x-content-sha256: "+sha)
	}
	h := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	sig, err := rsa.SignPKCS1v15(rand.Reader, c.id.key, crypto.SHA256, h[:])
	if err != nil {
		return err
	}
	keyID := c.id.keyIDOverride
	if keyID == "" {
		keyID = fmt.Sprintf("%s/%s/%s", c.id.tenancy, c.id.user,
			c.id.fingerprint)
	}
	auth := fmt.Sprintf(`Signature version="1",keyId="%s",algorithm="rsa-sha256",headers="%s",signature="%s"`,
		keyID,
		strings.Join(signing, " "), base64.StdEncoding.EncodeToString(sig))
	req.Header.Set("Authorization", auth)
	return nil
}

// Put writes one object into the data area, with bounded retries
// (the boundary-layer retry of design §5.3).
func (c *Client) Put(ctx context.Context, key string, body []byte, contentType string) error {
	var lastErr error
	for attempt := 0; attempt < 4; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt*attempt) * 500 * time.Millisecond):
			}
		}
		err := c.putOnce(ctx, key, body, contentType)
		if err == nil {
			return nil
		}
		lastErr = err
	}
	return lastErr
}

func (c *Client) putOnce(ctx context.Context, key string, body []byte, contentType string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, c.objectURL(key), bytes.NewReader(body))
	if err != nil {
		return err
	}
	if err := c.sign(req, body, contentType); err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	return fmt.Errorf("put %s: %s: %s", key, resp.Status, strings.TrimSpace(string(msg)))
}

// Get reads one object; returns (nil, nil) when it does not exist.
func (c *Client) Get(ctx context.Context, key string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.objectURL(key), nil)
	if err != nil {
		return nil, err
	}
	if err := c.sign(req, nil, ""); err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("get %s: %s: %s", key, resp.Status, strings.TrimSpace(string(msg)))
	}
	return io.ReadAll(resp.Body)
}

// SecretValue reads the current version of a Vault secret bundle
// and returns its decoded value, signed with the same identity as
// the data-area access. It exists for boundary integrations that
// need a token held in Vault (design §5.3: platform concerns stay
// behind this layer's signing identity). The value is returned to
// the caller only; nothing is logged or persisted here.
func (c *Client) SecretValue(ctx context.Context, secretID string) (string, error) {
	host := fmt.Sprintf("secrets.vaults.%s.oci.oraclecloud.com", c.id.region)
	u := fmt.Sprintf("https://%s/20190301/secretbundles/%s", host, secretID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	if err := c.signHost(req, nil, "", host); err != nil {
		return "", err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return "", fmt.Errorf("get secret bundle: %s: %s",
			resp.Status, strings.TrimSpace(string(msg)))
	}
	var bundle struct {
		SecretBundleContent struct {
			Content string `json:"content"`
		} `json:"secretBundleContent"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&bundle); err != nil {
		return "", fmt.Errorf("decode secret bundle: %w", err)
	}
	raw, err := base64.StdEncoding.DecodeString(
		bundle.SecretBundleContent.Content)
	if err != nil {
		return "", fmt.Errorf("decode secret content: %w", err)
	}
	return string(raw), nil
}

// Head reports whether an object exists.
func (c *Client) Head(ctx context.Context, key string) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, c.objectURL(key), nil)
	if err != nil {
		return false, err
	}
	if err := c.sign(req, nil, ""); err != nil {
		return false, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		return true, nil
	case http.StatusNotFound:
		return false, nil
	}
	return false, fmt.Errorf("head %s: %s", key, resp.Status)
}

// NewUUID returns a random RFC 4122 v4 UUID string.
func NewUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// SHA256Hex is a small helper for verification tooling.
func SHA256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// ListEntry is one object in a List result.
type ListEntry struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// List returns objects under a prefix (single page, up to 1000).
func (c *Client) List(ctx context.Context, prefix string) ([]ListEntry, error) {
	u := fmt.Sprintf("https://%s/n/%s/b/%s/o?prefix=%s&limit=1000",
		c.host, c.cfg.Namespace, c.cfg.Bucket, url.QueryEscape(prefix))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	if err := c.sign(req, nil, ""); err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("store list: status %d", resp.StatusCode)
	}
	var out struct {
		Objects []ListEntry `json:"objects"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return out.Objects, nil
}

// Delete removes one object (cleanup of test artifacts).
func (c *Client) Delete(ctx context.Context, key string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, c.objectURL(key), nil)
	if err != nil {
		return err
	}
	if err := c.sign(req, nil, ""); err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 204 && resp.StatusCode != 404 {
		return fmt.Errorf("store delete: status %d", resp.StatusCode)
	}
	return nil
}
