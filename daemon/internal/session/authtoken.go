package session

import (
	"encoding/base64"
	"encoding/json"
	"strings"
)

// shouldUseLegyEncryptedAccess mirrors linejs auth_token.ts: true when
// the token is a JWT, or a "mid:payload" whose payload is a JWT /
// primary access token / auth key.
func shouldUseLegyEncryptedAccess(token string) bool {
	if token == "" {
		return false
	}
	v := strings.TrimSpace(token)
	if isJWT(v) {
		return true
	}
	colon := strings.Index(v, ":")
	if colon == -1 {
		return false
	}
	payload := v[colon+1:]
	return isJWT(payload) || isPrimaryAccessToken(v) || looksLikeAuthKey(v)
}

func isJWT(v string) bool {
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return false
	}
	hb, err := base64URLDecode(parts[0])
	if err != nil {
		return false
	}
	pb, err := base64URLDecode(parts[1])
	if err != nil {
		return false
	}
	var header struct {
		Alg any `json:"alg"`
	}
	if json.Unmarshal(hb, &header) != nil || header.Alg == nil {
		return false
	}
	var payload map[string]any
	if json.Unmarshal(pb, &payload) != nil {
		return false
	}
	for _, k := range []string{"ver", "scp", "exp", "iat", "sub", "iss", "aud"} {
		if _, ok := payload[k]; ok {
			return true
		}
	}
	return false
}

func isPrimaryAccessToken(v string) bool {
	colon := strings.Index(v, ":")
	if colon == -1 {
		return false
	}
	first := strings.SplitN(v[colon+1:], ".", 2)[0]
	dec, err := base64.StdEncoding.DecodeString(first)
	if err != nil {
		dec, err = base64URLDecode(first)
		if err != nil {
			return false
		}
	}
	return strings.HasPrefix(string(dec), "iat:")
}

func looksLikeAuthKey(v string) bool {
	colon := strings.Index(v, ":")
	if colon == -1 {
		return false
	}
	mid := v[:colon]
	if len(mid) != 33 || mid[0] < 'a' || mid[0] > 'z' {
		return false
	}
	for _, c := range mid[1:] {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	dec, err := base64.StdEncoding.DecodeString(v[colon+1:])
	return err == nil && len(dec) > 0
}

func base64URLDecode(s string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
}

// resolveLineAccessToken mirrors linejs: for "mid:payload" tokens whose
// payload is a JWT, the payload alone is the access token.
func resolveLineAccessToken(token string) string {
	v := strings.TrimSpace(token)
	colon := strings.Index(v, ":")
	if colon == -1 {
		return v
	}
	payload := v[colon+1:]
	if isJWT(payload) {
		return payload
	}
	if isPrimaryAccessToken(v) {
		return v
	}
	return v
}
