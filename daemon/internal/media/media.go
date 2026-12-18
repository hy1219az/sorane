// Package media fetches message media bodies from LINE's object
// storage (obs.line-apps.com), following the same three routes as
// linejs TalkMessage.getData: a direct DOWNLOAD_URL when present,
// the E2EE object route (SID/OID + X-Talk-Meta, body decrypted
// with the message's key material) for sealed messages, and the
// plain message-data route otherwise.
package media

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
	"time"

	gen "linedaemon/gen/linedaemon/thrift/line"
	"linedaemon/internal/e2ee"
	"linedaemon/internal/session"
)

const obsPrefix = "https://obs.line-apps.com/"
const maxMediaBytes = 100 << 20

type Fetcher struct {
	Sess *session.Session
	Keys *e2ee.KeySource
	HTTP *http.Client
}

func (f *Fetcher) httpClient() *http.Client {
	if f.HTTP != nil {
		return f.HTTP
	}
	return &http.Client{Timeout: 120 * time.Second}
}

func (f *Fetcher) get(ctx context.Context, url string,
	headers http.Header) ([]byte, http.Header, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, nil, err
	}
	for k, vs := range headers {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	resp, err := f.httpClient().Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	f.Sess.ApplyNextAccess(resp.Header)
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil, resp.Header,
			fmt.Errorf("obs GET %s: status %d", url, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxMediaBytes+1))
	if err != nil {
		return nil, resp.Header, err
	}
	if len(body) > maxMediaBytes {
		return nil, resp.Header, fmt.Errorf("media exceeds %d bytes",
			maxMediaBytes)
	}
	return body, resp.Header, nil
}

func extFromContentType(ct string) string {
	switch {
	case strings.HasPrefix(ct, "image/jpeg"):
		return "jpg"
	case strings.HasPrefix(ct, "image/png"):
		return "png"
	case strings.HasPrefix(ct, "image/gif"):
		return "gif"
	case strings.HasPrefix(ct, "video/mp4"):
		return "mp4"
	case strings.HasPrefix(ct, "audio/mp4"), strings.HasPrefix(ct, "audio/m4a"):
		return "m4a"
	case strings.HasPrefix(ct, "audio/aac"):
		return "aac"
	case strings.HasPrefix(ct, "application/pdf"):
		return "pdf"
	}
	return "bin"
}

func extForMessage(msg *gen.Message, ct string) string {
	if e := extFromContentType(ct); e != "bin" {
		return e
	}
	switch msg.ContentType {
	case gen.ContentType_IMAGE:
		return "jpg"
	case gen.ContentType_VIDEO:
		return "mp4"
	case gen.ContentType_AUDIO:
		return "m4a"
	}
	return "bin"
}

// talkMeta builds the X-Talk-Meta header value: base64 of a JSON
// object whose "message" field is the base64 of a Thrift-binary
// struct holding only field 4 (string: the message id) and field
// 27 (an empty list of structs) — the exact shape linejs writes.
func talkMeta(messageID string) string {
	var buf []byte
	buf = append(buf, 11) // STRING
	var idb [2]byte
	binary.BigEndian.PutUint16(idb[:], 4)
	buf = append(buf, idb[:]...)
	var ln [4]byte
	binary.BigEndian.PutUint32(ln[:], uint32(len(messageID)))
	buf = append(buf, ln[:]...)
	buf = append(buf, messageID...)
	buf = append(buf, 15) // LIST
	binary.BigEndian.PutUint16(idb[:], 27)
	buf = append(buf, idb[:]...)
	buf = append(buf, 12) // elem type STRUCT
	binary.BigEndian.PutUint32(ln[:], 0)
	buf = append(buf, ln[:]...)
	buf = append(buf, 0) // STOP
	inner, _ := json.Marshal(map[string]string{
		"message": base64.StdEncoding.EncodeToString(buf),
	})
	return base64.StdEncoding.EncodeToString(inner)
}

// Fetch returns the plaintext media body and a file extension.
func (f *Fetcher) Fetch(ctx context.Context,
	msg *gen.Message) ([]byte, string, error) {
	meta := msg.ContentMetadata
	if meta != nil {
		if url := meta["DOWNLOAD_URL"]; url != "" {
			body, hdr, err := f.get(ctx, url, nil)
			if err != nil {
				return nil, "", err
			}
			ext := strings.TrimPrefix(path.Ext(
				strings.SplitN(url, "?", 2)[0]), ".")
			if ext == "" {
				ext = extForMessage(msg, hdr.Get("Content-Type"))
			}
			return body, ext, nil
		}
	}
	if len(msg.Chunks) > 0 {
		plain, err := f.Keys.DecryptDataMessage(ctx, msg)
		if err != nil {
			return nil, "", fmt.Errorf("data message decrypt: %w", err)
		}
		km, _ := plain["keyMaterial"].(string)
		if km == "" {
			return nil, "", fmt.Errorf("no keyMaterial in data message")
		}
		fileName, _ := plain["fileName"].(string)
		sid, oid := meta["SID"], meta["OID"]
		if sid == "" || oid == "" {
			return nil, "", fmt.Errorf("missing SID/OID metadata")
		}
		hdr := f.Sess.Headers("GET")
		hdr.Set("X-Talk-Meta", talkMeta(msg.ID))
		body, _, err := f.get(ctx,
			obsPrefix+"r/talk/"+sid+"/"+oid, hdr)
		if err != nil {
			return nil, "", err
		}
		plain2, err := e2ee.DecryptMediaData(body, km)
		if err != nil {
			return nil, "", err
		}
		ext := strings.TrimPrefix(path.Ext(fileName), ".")
		if ext == "" {
			ext = extForMessage(msg, "")
		}
		return plain2, ext, nil
	}
	hdr := f.Sess.Headers("GET")
	body, rhdr, err := f.get(ctx, obsPrefix+"r/talk/m/"+msg.ID, hdr)
	if err != nil {
		return nil, "", err
	}
	return body, extForMessage(msg, rhdr.Get("Content-Type")), nil
}
