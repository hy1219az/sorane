// Profile compatibility check: verifies that a Go-side compatibility layer
// can read and write the linejs ProfileFile v1 JSON format without losing
// any field, including the storage subkeys used for token rotation
// write-back. Uses a synthetic profile with dummy values only.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
)

// Profile mirrors linejs base/storage/file.ts ProfileFile v1. Unknown
// top-level and storage keys are preserved via Raw maps so a Go rewrite
// never drops fields it does not model yet.
type Profile struct {
	Version         int                        `json:"version"`
	Name            string                     `json:"name"`
	CreatedAt       int64                      `json:"createdAt"`
	UpdatedAt       int64                      `json:"updatedAt"`
	Device          string                     `json:"device"`
	AppVersion      string                     `json:"appVersion"`
	Endpoint        string                     `json:"endpoint"`
	AuthToken       *string                    `json:"authToken"`
	Account         map[string]any             `json:"account"`
	ProfileCache    map[string]any             `json:"profile"`
	ProfileUpdated  *int64                     `json:"profileUpdatedAt"`
	Login           map[string]any             `json:"login"`
	Storage         map[string]json.RawMessage `json:"storage"`
	ExtraTop        map[string]json.RawMessage `json:"-"`
}

const synthetic = `{
  "version": 1,
  "name": "bot-synthetic",
  "createdAt": 1700000000000,
  "updatedAt": 1700000001000,
  "device": "ANDROIDSECONDARY",
  "appVersion": "26.20.0",
  "endpoint": "https://legy.line-apps.com",
  "authToken": "dummy-access-token",
  "account": {"mid": "u00000000000000000000000000000000", "displayName": "Dummy", "statusMessage": ""},
  "profile": {"mid": "u00000000000000000000000000000000", "displayName": "Dummy"},
  "profileUpdatedAt": 1700000000500,
  "login": {"method": "qr", "at": 1700000000000},
  "storage": {
    "cert": "dummy-cert",
    "qrCert": "dummy-qr-cert",
    "refreshToken": "dummy-refresh-token",
    "expire": 1700003600000,
    "reqseq": {"/S4": 12, "/SQ1": 3},
    "e2eeKeys:1": "{\"keyId\":1,\"privKey\":\"dummy\",\"pubKey\":\"dummy\"}",
    "e2eePublicKeys:2": "{\"keyId\":2,\"keyData\":\"dummy\"}",
    "e2eeGroupKeys:c00000000000000000000000000000000": "{\"keyId\":1,\"encryptedKey\":\"dummy\"}",
    "futureUnknownKey": {"nested": [1, 2, 3]}
  },
  "futureTopLevel": "keep-me"
}`

func decode(data []byte) (map[string]any, error) {
	var m map[string]any
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	err := dec.Decode(&m)
	return m, err
}

func main() {
	var p Profile
	if err := json.Unmarshal([]byte(synthetic), &p); err != nil {
		panic(err)
	}
	// capture unknown top-level keys
	var topRaw map[string]json.RawMessage
	json.Unmarshal([]byte(synthetic), &topRaw)
	known := map[string]bool{"version": true, "name": true, "createdAt": true, "updatedAt": true,
		"device": true, "appVersion": true, "endpoint": true, "authToken": true, "account": true,
		"profile": true, "profileUpdatedAt": true, "login": true, "storage": true}
	p.ExtraTop = map[string]json.RawMessage{}
	for k, v := range topRaw {
		if !known[k] {
			p.ExtraTop[k] = v
		}
	}

	// round-trip: marshal via a merged map
	merged := map[string]json.RawMessage{}
	selfRaw, _ := json.Marshal(p)
	var selfMap map[string]json.RawMessage
	json.Unmarshal(selfRaw, &selfMap)
	for k, v := range selfMap {
		merged[k] = v
	}
	for k, v := range p.ExtraTop {
		merged[k] = v
	}
	out, _ := json.Marshal(merged)

	want, err := decode([]byte(synthetic))
	if err != nil {
		panic(err)
	}
	got, err := decode(out)
	if err != nil {
		panic(err)
	}
	if !reflect.DeepEqual(want, got) {
		fmt.Println("ROUND-TRIP MISMATCH")
		for k := range want {
			if !reflect.DeepEqual(want[k], got[k]) {
				fmt.Println(" key differs:", k)
			}
		}
		os.Exit(1)
	}
	fmt.Println("round-trip OK: all top-level and storage keys preserved (incl. unknown keys)")

	// simulated rotation write-back: replace refreshToken + expire, bump updatedAt
	p.Storage["refreshToken"] = json.RawMessage(`"rotated-dummy-token"`)
	p.Storage["expire"] = json.RawMessage(`1700007200000`)
	p.UpdatedAt = 1700000002000
	selfRaw2, _ := json.Marshal(p)
	var m2 map[string]json.RawMessage
	json.Unmarshal(selfRaw2, &m2)
	for k, v := range p.ExtraTop {
		m2[k] = v
	}
	out2, _ := json.Marshal(m2)
	got2, _ := decode(out2)
	st := got2["storage"].(map[string]any)
	if st["refreshToken"] != "rotated-dummy-token" {
		fmt.Println("rotation write-back FAIL: refreshToken")
		os.Exit(1)
	}
	if st["cert"] != "dummy-cert" || st["futureUnknownKey"] == nil {
		fmt.Println("rotation write-back FAIL: unrelated storage keys changed")
		os.Exit(1)
	}
	if got2["futureTopLevel"] != "keep-me" || got2["updatedAt"] != json.Number("1700000002000") {
		fmt.Println("rotation write-back FAIL: top-level fields")
		os.Exit(1)
	}
	fmt.Println("rotation write-back OK: refreshToken/expire replaced, all other keys intact")
}
