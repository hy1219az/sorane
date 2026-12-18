// Package profile reads and writes linejs ProfileFile v1 JSON profiles,
// preserving every key it does not model (top level and storage), so the
// Go daemon can stand in for linejs without dropping profile state.
package profile

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Profile is a linejs ProfileFile v1 document. Known fields are typed;
// everything else is carried in Extra (top level) and the raw storage map.
type Profile struct {
	Version        int                       `json:"version"`
	Name           string                    `json:"name"`
	CreatedAt      json.RawMessage           `json:"createdAt,omitempty"`
	UpdatedAt      json.RawMessage           `json:"updatedAt,omitempty"`
	Device         string                    `json:"device"`
	AppVersion     string                    `json:"appVersion"`
	Endpoint       string                    `json:"endpoint,omitempty"`
	AuthToken      *string                   `json:"authToken,omitempty"`
	Account        map[string]any            `json:"account,omitempty"`
	ProfileCache   map[string]any            `json:"profile,omitempty"`
	ProfileUpdated json.RawMessage           `json:"profileUpdatedAt,omitempty"`
	Login          map[string]any            `json:"login,omitempty"`
	Storage        map[string]json.RawMessage `json:"storage,omitempty"`
	Extra          map[string]json.RawMessage `json:"-"`

	path string
}

var knownTop = map[string]bool{
	"version": true, "name": true, "createdAt": true, "updatedAt": true,
	"device": true, "appVersion": true, "endpoint": true, "authToken": true,
	"account": true, "profile": true, "profileUpdatedAt": true,
	"login": true, "storage": true,
}

// Load reads a profile file.
func Load(path string) (*Profile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var p Profile
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("profile parse: %w", err)
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		return nil, err
	}
	p.Extra = map[string]json.RawMessage{}
	for k, v := range top {
		if !knownTop[k] {
			p.Extra[k] = v
		}
	}
	if p.Storage == nil {
		p.Storage = map[string]json.RawMessage{}
	}
	p.path = path
	return &p, nil
}

// Mid returns the account mid from the account block (or profile cache).
func (p *Profile) Mid() string {
	if p.Account != nil {
		if m, ok := p.Account["mid"].(string); ok {
			return m
		}
	}
	if p.ProfileCache != nil {
		if m, ok := p.ProfileCache["mid"].(string); ok {
			return m
		}
	}
	return ""
}

// Token returns the current access token ("" when absent).
func (p *Profile) Token() string {
	if p.AuthToken == nil {
		return ""
	}
	return *p.AuthToken
}

// SetToken records a rotated access token (in memory; call Save to persist).
func (p *Profile) SetToken(tok string) {
	p.AuthToken = &tok
}

// StorageString returns a storage value decoded as a JSON string, or the
// raw bytes interpreted as a string when it is not JSON-quoted.
func (p *Profile) StorageString(key string) (string, bool) {
	raw, ok := p.Storage[key]
	if !ok {
		return "", false
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s, true
	}
	return string(raw), true
}

// StorageJSON returns a storage value decoded into v.
func (p *Profile) StorageJSON(key string, v any) bool {
	raw, ok := p.Storage[key]
	if !ok {
		return false
	}
	// Storage values in linejs profiles are frequently JSON strings that
	// themselves contain JSON (e.g. reqseq, e2eeKeys:*).
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return json.Unmarshal([]byte(s), v) == nil
	}
	return json.Unmarshal(raw, v) == nil
}

// SetStorage sets a storage value as a JSON string (linejs convention for
// the keys the daemon writes: refreshToken, expire, reqseq, e2ee keys).
func (p *Profile) SetStorage(key string, raw json.RawMessage) {
	p.Storage[key] = raw
}

// SetStorageString sets a storage value as a plain string.
func (p *Profile) SetStorageString(key, val string) {
	b, _ := json.Marshal(val)
	p.Storage[key] = b
}

// ReqSeq returns the per-path request sequence counters.
func (p *Profile) ReqSeq() map[string]int {
	out := map[string]int{}
	p.StorageJSON("reqseq", &out)
	return out
}

// SetReqSeq stores the request sequence counters.
func (p *Profile) SetReqSeq(m map[string]int) {
	b, _ := json.Marshal(m)
	p.SetStorageString("reqseq", string(b))
}

// Marshal renders the profile back to JSON, re-attaching unknown keys.
func (p *Profile) Marshal() ([]byte, error) {
	base, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(base, &m); err != nil {
		return nil, err
	}
	for k, v := range p.Extra {
		m[k] = v
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(m); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// Save writes the profile atomically (temp file + rename), mode 0600,
// updating updatedAt like linejs ProfileStore does.
func (p *Profile) Save() error {
	now, _ := json.Marshal(time.Now().UTC().Format("2006-01-02T15:04:05.000Z"))
	p.UpdatedAt = now
	data, err := p.Marshal()
	if err != nil {
		return err
	}
	dir := filepath.Dir(p.path)
	tmp, err := os.CreateTemp(dir, ".profile-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	return os.Rename(tmpName, p.path)
}

// Path returns the file the profile was loaded from.
func (p *Profile) Path() string { return p.path }
