package session

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
)

// LegyEncryptedTransport mirrors linejs base/request/legy.ts:
// AES-128-CBC (fixed IV) over [0x07][headers-block][thrift body] plus an
// xxhash32-based trailing tag, RSA-OAEP(sha1)-wrapped session key in
// x-lcs, POSTed to https://gf.line.naver.jp/enc.
type legyTransport struct {
	endpoint string
	aesKey   []byte
	xLcs     string
}

const legyLE = 7

var legyIV = []byte{78, 9, 72, 62, 56, 245, 255, 114, 128, 18, 123, 158, 251, 92, 45, 51}

const linePublicKeyPEM = `-----BEGIN PUBLIC KEY-----
MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEAsMC6HAYeMq4R59e2yRw6
W1OWT2t9aepiAp4fbSCXzRj7A29BOAFAvKlzAub4oxN13Nt8dbcB+ICAufyDnN5N
d3+vXgDxEXZ/sx2/wuFbC3B3evSNKR4hKcs80suRs8aL6EeWi+bAU2oYIc78Bbqh
Nzx0WCzZSJbMBFw1VlsU/HQ/XdiUufopl5QSa0S246XXmwJmmXRO0v7bNvrxaNV0
cbviGkOvTlBt1+RerIFHMTw3SwLDnCOolTz3CuE5V2OrPZCmC0nlmPRzwUfxoxxs
/6qFdpZNoORH/s5mQenSyqPkmH8TBOlHJWPH3eN1k6aZIlK5S54mcUb/oNRRq9wD
1wIDAQAB
-----END PUBLIC KEY-----`

func newLegyTransport(endpoint string) *legyTransport {
	key := make([]byte, 16)
	_, _ = rand.Read(key)
	return &legyTransport{endpoint: endpoint, aesKey: key}
}

func (t *legyTransport) getXLcs() (string, error) {
	if t.xLcs != "" {
		return t.xLcs, nil
	}
	block, _ := pem.Decode([]byte(linePublicKeyPEM))
	pubAny, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return "", err
	}
	pub := pubAny.(*rsa.PublicKey)
	wrapped, err := rsa.EncryptOAEP(sha1.New(), rand.Reader, pub, t.aesKey, nil)
	if err != nil {
		return "", err
	}
	t.xLcs = "0008" + base64.StdEncoding.EncodeToString(wrapped)
	return t.xLcs, nil
}

func (t *legyTransport) fetch(ctx context.Context, s *Session, path string, reqBytes []byte) ([]byte, int, error) {
	inner := map[string]string{"x-lpqs": path}
	if tok := s.prof.Token(); tok != "" {
		inner["x-lt"] = resolveLineAccessToken(tok)
	}
	plain := append(encodeLegyHeaders(inner), reqBytes...)
	payload := append([]byte{legyLE}, plain...)
	encrypted, err := t.encrypt(payload)
	if err != nil {
		return nil, 0, err
	}
	encrypted = append(encrypted, legyTag(t.aesKey, encrypted)...)

	xLcs, err := t.getXLcs()
	if err != nil {
		return nil, 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.endpoint, bytes.NewReader(encrypted))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("X-Line-Application", s.systemType)
	req.Header.Set("X-Le", "7")
	req.Header.Set("X-Lap", "5")
	req.Header.Set("X-Lpv", "1")
	req.Header.Set("X-Lcs", xLcs)
	req.Header.Set("User-Agent", s.userAgent)
	req.Header.Set("Content-Type", "application/x-thrift")
	req.Header.Set("X-Lal", "ja_JP")
	req.Header.Set("X-Lhm", http.MethodPost)
	req.Header.Set("Accept", "application/x-thrift")
	req.Header.Set("Accept-Encoding", "gzip, deflate")
	req.Header.Set("Connection", "keep-alive")

	resp, err := s.http.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if len(respBody) == 0 {
		return respBody, resp.StatusCode, nil
	}
	decrypted, err := t.decrypt(respBody)
	if err != nil {
		return nil, resp.StatusCode, err
	}
	decrypted = decrypted[1:] // LE flag byte
	headers, data := decodeLegyHeaders(decrypted)
	// Surface the inner headers (x-line-next-access, x-lc) to rotation.
	hdr := http.Header{}
	for k, v := range headers {
		hdr.Set(k, v)
	}
	s.applyNextAccess(hdr)
	return data, resp.StatusCode, nil
}

func (t *legyTransport) encrypt(plain []byte) ([]byte, error) {
	block, err := aes.NewCipher(t.aesKey)
	if err != nil {
		return nil, err
	}
	padded := pkcs7Pad(plain, 16)
	out := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, legyIV).CryptBlocks(out, padded)
	return out, nil
}

// decrypt mirrors the linejs quirk: pad the ciphertext up to a block
// multiple, decrypt without unpadding, drop the final block, then unpad.
func (t *legyTransport) decrypt(ct []byte) ([]byte, error) {
	block, err := aes.NewCipher(t.aesKey)
	if err != nil {
		return nil, err
	}
	padded := pkcs7Pad(ct, 16)
	out := make([]byte, len(padded))
	cipher.NewCBCDecrypter(block, legyIV).CryptBlocks(out, padded)
	if len(out) <= 16 {
		return nil, fmt.Errorf("legy decrypt: short plaintext")
	}
	return pkcs7Unpad(out[:len(out)-16]), nil
}

func pkcs7Pad(b []byte, size int) []byte {
	n := size - (len(b) % size)
	out := make([]byte, len(b)+n)
	copy(out, b)
	for i := len(b); i < len(out); i++ {
		out[i] = byte(n)
	}
	return out
}

func pkcs7Unpad(b []byte) []byte {
	if len(b) == 0 {
		return b
	}
	n := int(b[len(b)-1])
	if n > 0 && n <= 16 && n <= len(b) {
		return b[:len(b)-n]
	}
	return b
}

func encodeLegyHeaders(headers map[string]string) []byte {
	// linejs iterates Object.entries in insertion order: x-lpqs, x-lt.
	keys := []string{"x-lpqs", "x-lt"}
	var body bytes.Buffer
	count := 0
	for _, k := range keys {
		if _, ok := headers[k]; ok {
			count++
		}
	}
	_ = binary.Write(&body, binary.BigEndian, uint16(count))
	for _, k := range keys {
		v, ok := headers[k]
		if !ok {
			continue
		}
		_ = binary.Write(&body, binary.BigEndian, uint16(len(k)))
		body.WriteString(k)
		_ = binary.Write(&body, binary.BigEndian, uint16(len(v)))
		body.WriteString(v)
	}
	var out bytes.Buffer
	_ = binary.Write(&out, binary.BigEndian, uint16(body.Len()))
	out.Write(body.Bytes())
	return out.Bytes()
}

func decodeLegyHeaders(data []byte) (map[string]string, []byte) {
	if len(data) < 4 {
		return map[string]string{}, data
	}
	total := int(binary.BigEndian.Uint16(data[:2])) + 2
	off := 2
	readU16 := func() int {
		v := int(binary.BigEndian.Uint16(data[off : off+2]))
		off += 2
		return v
	}
	count := readU16()
	headers := map[string]string{}
	for i := 0; i < count; i++ {
		kl := readU16()
		key := string(data[off : off+kl])
		off += kl
		vl := readU16()
		val := string(data[off : off+vl])
		off += vl
		headers[key] = val
	}
	if total > len(data) {
		total = len(data)
	}
	return headers, data[total:]
}

// legyTag is the xxhash32-based HMAC analogue from linejs legy.ts.
func legyTag(key, data []byte) []byte {
	opad := make([]byte, 16)
	ipad := make([]byte, 16)
	for i := 0; i < 16; i++ {
		opad[i] = 0x5c ^ key[i]
		ipad[i] = 0x36 ^ key[i]
	}
	inner := xxhash32(append(ipad, data...), 0)
	innerBytes := []byte{byte(inner >> 24), byte(inner >> 16), byte(inner >> 8), byte(inner)}
	outer := xxhash32(append(opad, innerBytes...), 0)
	return []byte{byte(outer >> 24), byte(outer >> 16), byte(outer >> 8), byte(outer)}
}

func xxhash32(data []byte, seed uint32) uint32 {
	const (
		p1 = 0x9e3779b1
		p2 = 0x85ebca77
		p3 = 0xc2b2ae3d
		p4 = 0x27d4eb2f
		p5 = 0x165667b1
	)
	rotl := func(v uint32, b uint) uint32 { return v<<b | v>>(32-b) }
	round := func(acc, input uint32) uint32 { return rotl(acc+input*p2, 13) * p1 }
	readU32 := func(off int) uint32 { return binary.LittleEndian.Uint32(data[off:]) }

	n := len(data)
	off := 0
	var h uint32
	if n >= 16 {
		v1 := seed + p1 + p2
		v2 := seed + p2
		v3 := seed
		v4 := seed - p1
		limit := n - 16
		for off <= limit {
			v1 = round(v1, readU32(off))
			off += 4
			v2 = round(v2, readU32(off))
			off += 4
			v3 = round(v3, readU32(off))
			off += 4
			v4 = round(v4, readU32(off))
			off += 4
		}
		h = rotl(v1, 1) + rotl(v2, 7) + rotl(v3, 12) + rotl(v4, 18)
	} else {
		h = seed + p5
	}
	h += uint32(n)
	for off <= n-4 {
		h = rotl(h+readU32(off)*p3, 17) * p4
		off += 4
	}
	for off < n {
		h = rotl(h+uint32(data[off])*p5, 11) * p1
		off++
	}
	h ^= h >> 15
	h *= p2
	h ^= h >> 13
	h *= p3
	h ^= h >> 16
	return h
}
