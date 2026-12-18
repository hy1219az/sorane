// Package wake is the boundary layer for wake notifications
// (design §5.3, D5): on each live talk event the daemon sends the
// same metadata-only notify/v2 envelope the linejs forwarder sent,
// to the same Cloudflare Queue (notify-line-personal), so the VM
// puller and the line-personal lane receive it unchanged. The
// envelope's external contract (id rule, producer name, body form)
// is identical to the forwarder's; the archiver Function's copy
// remains the guaranteed path and the puller's id-keyed dedupe
// drops whichever arrives second.
//
// The Cloudflare producer token is read from OCI Vault through
// the store identity (FetchSecret) and cached in memory only
// (TTL 10 minutes, stale-while-error), mirroring the forwarder.
// The token is never written to disk or logged.
package wake

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Message is one live talk event to wake on. The fields map
// one-to-one onto the forwarder's wake record.
type Message struct {
	MessageID     string
	ChatMid       string
	ChatType      string // USER | ROOM | GROUP (MIDType name)
	SenderMid     string
	ContentType   string // ContentType name, e.g. NONE, IMAGE
	CreatedTimeMs int64
	Test          bool
}

type Config struct {
	AccountID string // Cloudflare account id
	QueueID   string // Cloudflare Queue id (notify-line-personal)
	// FetchSecret returns the current producer token from Vault.
	FetchSecret func(ctx context.Context) (string, error)
}

type Sender struct {
	cfg   Config
	http  *http.Client
	mu    sync.Mutex
	token string
	at    time.Time
}

const tokenTTL = 600 * time.Second

func New(cfg Config) *Sender {
	return &Sender{cfg: cfg, http: &http.Client{Timeout: 30 * time.Second}}
}

func isoUTC(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.000Z")
}

// Envelope builds the notify/v2 envelope exactly as the
// forwarder's send_wake did (same id, same producer, same body).
func Envelope(m Message, now time.Time) map[string]any {
	iso := isoUTC(now)
	lines := []string{
		"notify_version: 2",
		"source: line-personal",
		"generated_at: " + iso,
		"count: 1",
	}
	if m.Test {
		lines = append(lines, "test: true")
	}
	lines = append(lines,
		"---",
		"message_index: 1",
		"message_id: "+m.MessageID,
		"chat_mid: "+m.ChatMid,
		"chat_type: "+m.ChatType,
		"sender_mid: "+m.SenderMid,
		"content_type: "+m.ContentType,
		fmt.Sprintf("created_time_ms: %d", m.CreatedTimeMs),
	)
	return map[string]any{
		"id":       "line-personal-" + m.MessageID,
		"ts":       now.UnixMilli(),
		"at":       iso,
		"subject":  "notify/v2 src=line-personal count=1",
		"body":     strings.Join(lines, "\n") + "\n",
		"producer": "linejs-forwarder",
	}
}

func (s *Sender) producerToken(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.token != "" && time.Since(s.at) < tokenTTL {
		return s.token, nil
	}
	tok, err := s.cfg.FetchSecret(ctx)
	if err != nil {
		if s.token != "" {
			// Stale-while-error, as in the forwarder.
			return s.token, nil
		}
		return "", fmt.Errorf("wake: fetch producer token: %w", err)
	}
	tok = strings.TrimSpace(tok)
	if tok == "" {
		if s.token != "" {
			return s.token, nil
		}
		return "", fmt.Errorf("wake: producer token is empty")
	}
	s.token, s.at = tok, time.Now()
	return tok, nil
}

// Send posts one envelope to the Cloudflare Queue via the
// producer API (single-message {"body": envelope} form; success
// is HTTP 200 with success=true), exactly as the forwarder did.
func (s *Sender) Send(ctx context.Context, m Message) error {
	token, err := s.producerToken(ctx)
	if err != nil {
		return err
	}
	env := Envelope(m, time.Now())
	payload, err := json.Marshal(map[string]any{"body": env})
	if err != nil {
		return err
	}
	url := fmt.Sprintf(
		"https://api.cloudflare.com/client/v4/accounts/%s/queues/%s/messages",
		s.cfg.AccountID, s.cfg.QueueID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url,
		bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.http.Do(req)
	if err != nil {
		return fmt.Errorf("wake: cf send: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	var data struct {
		Success bool `json:"success"`
		Errors  []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	_ = json.Unmarshal(raw, &data)
	if resp.StatusCode != http.StatusOK || !data.Success {
		msg := "unknown error"
		if len(data.Errors) > 0 && data.Errors[0].Message != "" {
			msg = data.Errors[0].Message
		}
		return fmt.Errorf("wake: cf send not confirmed status=%d error=%s",
			resp.StatusCode, msg)
	}
	return nil
}

// SendAsync sends in the background so wake never blocks or
// fails ingestion; done (may be nil) receives the outcome.
func (s *Sender) SendAsync(m Message, done func(error)) {
	go func() {
		ctx, cancel := context.WithTimeout(
			context.Background(), 45*time.Second)
		defer cancel()
		err := s.Send(ctx, m)
		if done != nil {
			done(err)
		}
	}()
}
