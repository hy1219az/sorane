// Package receive implements the ingest side of the daemon under the
// save-everything principle (design §5.3, 2026-12-18): every
// operation the client receives is stored raw and complete in the
// data area (Object Storage) at receive time — no selection, no
// projection, no summarisation at save time. Projections are derived
// by consumers (the index layer) from the raw records. Backfill is a
// safety net, never the primary path.
package receive

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	gen "linedaemon/gen/linedaemon/thrift/line"
	"linedaemon/internal/store"
	"linedaemon/internal/supervise"
	"linedaemon/internal/wake"
)

// RecordSink writes one JSONL batch object into the data area.
type RecordSink interface {
	Put(ctx context.Context, key string, body []byte, contentType string) error
	Head(ctx context.Context, key string) (bool, error)
}

// Marker marks a chat read (bot only; nil for personal).
type Marker interface {
	MarkRead(ctx context.Context, chatMid, messageID string) error
}

// Decryptor decrypts sealed messages (E2EE). DecryptMessage
// mutates the message in place; the handler always passes it a
// copy so the raw record stays byte-identical to what arrived.
type Decryptor interface {
	DecryptMessage(ctx context.Context, msg *gen.Message) error
}

// MediaFetcher downloads one message's media body (plaintext).
type MediaFetcher interface {
	Fetch(ctx context.Context, msg *gen.Message) ([]byte, string, error)
}

// Stats counts ingest outcomes so completeness is verifiable at
// receive time (design §5.3).
type Stats struct {
	OpsReceived    int64
	RecordsWritten int64
	BatchesWritten int64
	WriteFailures  int64
	WakeSent       int64
	WakeFailed     int64
	LastFlushAt    time.Time
}

// Waker receives each live message event for wake notification
// (design D5). Nil disables wake. Implementations must not block:
// the handler calls SendAsync on the receive path.
type Waker interface {
	SendAsync(m wake.Message, done func(error))
}

// Handler implements legy.Handler.
type Handler struct {
	Store   RecordSink
	Prefix  string // record prefix in the data area, e.g. "linejs/"
	Account string
	Waker   Waker // nil = wake disabled
	OwnMid  string
	Marker  Marker // nil = never mark read
	// MediaPrefix is the data-area prefix for media bodies,
	// e.g. "linejs-bot-media/". Empty disables media placement.
	MediaPrefix string
	Decryptor   Decryptor    // nil = no live decryption
	Media       MediaFetcher // nil = no media placement
	// StatsExtra, when set, is merged into the periodic ingest
	// statistics note (legy counters live there).
	StatsExtra func() map[string]any
	Rec        *supervise.Recorder

	mu        sync.Mutex
	buf       [][]byte
	stats     Stats
	lastOpAt  time.Time
	downFrom  time.Time
	downWhy   string
	recovered int
}

// Stats returns a snapshot of the ingest counters.
func (h *Handler) Stats() Stats {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.stats
}

func isoNow() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000Z07:00") }

// opRecord builds the save form for one received operation: the
// complete raw operation, unmodified. Nothing is selected or dropped.
func (h *Handler) opRecord(op *gen.Pb1C13154r6, ingestSrc string) map[string]any {
	raw, _ := json.Marshal(op)
	rec := map[string]any{
		"kind":          "operation",
		"op_type":       op.Type.String(),
		"raw_operation": json.RawMessage(raw),
		"account_mid":   h.OwnMid,
		"ingest_src":    ingestSrc,
		"ingested_at":   isoNow(),
	}
	if dm := h.decryptedCopy(op.Message); dm != nil {
		rec["decrypted_message"] = dm
	}
	return rec
}

// decryptedCopy returns the JSON of a decrypted copy of msg, or
// nil when the message is not sealed or decryption fails. The
// raw message is never modified: decryption works on a copy, and
// a failure leaves the record exactly as received (the failure
// surfaces as an S1 note).
func (h *Handler) decryptedCopy(msg *gen.Message) json.RawMessage {
	if msg == nil || len(msg.Chunks) == 0 || h.Decryptor == nil {
		return nil
	}
	raw, err := json.Marshal(msg)
	if err != nil {
		return nil
	}
	var cp gen.Message
	if err := json.Unmarshal(raw, &cp); err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := h.Decryptor.DecryptMessage(ctx, &cp); err != nil {
		if h.Rec != nil {
			h.Rec.Emit(supervise.Event{Kind: "note", Account: h.Account,
				Detail: map[string]any{"at": "live_decrypt",
					"message_id": msg.ID, "error": err.Error()}})
		}
		return nil
	}
	out, err := json.Marshal(&cp)
	if err != nil {
		return nil
	}
	return json.RawMessage(out)
}

// OnOperation stores one sync operation, raw and complete.
func (h *Handler) OnOperation(op *gen.Pb1C13154r6) {
	h.mu.Lock()
	h.stats.OpsReceived++
	h.lastOpAt = time.Now()
	if !h.downFrom.IsZero() {
		h.recovered++
	}
	h.mu.Unlock()
	h.addRecord(h.opRecord(op, "listen"))
	h.placeMedia(op.Message)
	// Wake (design D5): every live talk event, including the
	// owner's own sends — parity with the forwarder's wake filter
	// (the DP5 own-send exclusion was dropped by user decision;
	// triage happens in the lane worker). Backfill ingest does
	// not pass through here and never wakes, as before. Sending
	// is asynchronous and its outcome only lands in the stats
	// and, on failure, an S1 note: wake never blocks ingestion.
	if h.Waker != nil && op.Message != nil && op.Message.ID != "" &&
		(op.Type == gen.OpType_RECEIVE_MESSAGE ||
			op.Type == gen.OpType_SEND_MESSAGE) {
		msg := op.Message
		wm := wake.Message{
			MessageID:     msg.ID,
			ChatMid:       chatMidOf(msg, h.OwnMid),
			ChatType:      msg.ToType.String(),
			SenderMid:     msg.From,
			ContentType:   msg.ContentType.String(),
			CreatedTimeMs: msg.CreatedTime,
		}
		h.Waker.SendAsync(wm, func(err error) {
			h.mu.Lock()
			if err != nil {
				h.stats.WakeFailed++
			} else {
				h.stats.WakeSent++
			}
			h.mu.Unlock()
			if err != nil && h.Rec != nil {
				h.Rec.Emit(supervise.Event{Kind: "note",
					Account: h.Account,
					Detail: map[string]any{"at": "wake_failed",
						"message_id": wm.MessageID,
						"error":      err.Error()}})
			}
		})
	}
	// Bot read-marking on receive (behavior parity with the current
	// bot listener; an action, not part of saving).
	if h.Marker != nil && op.Message != nil &&
		(op.Type == gen.OpType_RECEIVE_MESSAGE || op.Type == gen.OpType_SEND_MESSAGE) {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		_ = h.Marker.MarkRead(ctx, op.Message.To, op.Message.ID)
		cancel()
	}
}

// IngestMessages stores already-fetched messages (the D3 backfill
// safety net), each raw and complete.
func (h *Handler) IngestMessages(ctx context.Context, msgs []*gen.Message, ingestSrc string) int {
	n := 0
	for _, msg := range msgs {
		if msg == nil {
			continue
		}
		raw, _ := json.Marshal(msg)
		rec := map[string]any{
			"kind":        "message_snapshot",
			"raw_message": json.RawMessage(raw),
			"account_mid": h.OwnMid,
			"ingest_src":  ingestSrc,
			"ingested_at": isoNow(),
		}
		if dm := h.decryptedCopy(msg); dm != nil {
			rec["decrypted_message"] = dm
		}
		h.addRecord(rec)
		h.placeMedia(msg)
		n++
	}
	h.Flush()
	return n
}

// IngestChats stores a snapshot of chat objects (raw, complete)
// so the index layer can maintain the chats table.
func (h *Handler) IngestChats(chats []json.RawMessage, ingestSrc string) int {
	if len(chats) == 0 {
		return 0
	}
	h.addRecord(map[string]any{
		"kind":        "chats_snapshot",
		"chats":       chats,
		"account_mid": h.OwnMid,
		"ingest_src":  ingestSrc,
		"ingested_at": isoNow(),
	})
	h.Flush()
	return len(chats)
}

var mediaContentTypes = map[gen.ContentType]string{
	gen.ContentType_IMAGE: "IMAGE",
	gen.ContentType_VIDEO: "VIDEO",
	gen.ContentType_AUDIO: "AUDIO",
	gen.ContentType_FILE:  "FILE",
}

func chatMidOf(msg *gen.Message, ownMid string) string {
	if msg.ToType == gen.MIDType_USER {
		if msg.From == ownMid {
			return msg.To
		}
		return msg.From
	}
	return msg.To
}

// placeMedia downloads a media message's body into the data area
// and records the outcome as a media record (the forwarder
// dialect), so the index layer can project it. Failures are
// recorded, never silent: the record carries status="failed" and
// the attempt count.
func (h *Handler) placeMedia(msg *gen.Message) {
	if h.Media == nil || h.MediaPrefix == "" || msg == nil {
		return
	}
	ctName, ok := mediaContentTypes[msg.ContentType]
	if !ok {
		return
	}
	rec := map[string]any{
		"kind":        "media",
		"message_id":  msg.ID,
		"chat_mid":    chatMidOf(msg, h.OwnMid),
		"content_type": ctName,
		"account_mid": h.OwnMid,
		"ingested_at": isoNow(),
	}
	var body []byte
	var ext string
	var err error
	attempts := 0
	for attempts = 1; attempts <= 3; attempts++ {
		ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
		body, ext, err = h.Media.Fetch(ctx, msg)
		cancel()
		if err == nil {
			break
		}
	}
	rec["attempts"] = attempts
	if err != nil {
		rec["status"] = "failed"
		rec["error"] = err.Error()
		if h.Rec != nil {
			h.Rec.Emit(supervise.Event{Kind: "note", Account: h.Account,
				Detail: map[string]any{"at": "media_fetch",
					"message_id": msg.ID, "error": err.Error()}})
		}
		h.addRecord(rec)
		return
	}
	day := timeFromMs(msg.CreatedTime).Format("2006-01-02")
	key := fmt.Sprintf("%s%s/%s/body.%s", h.MediaPrefix, day, msg.ID, ext)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if perr := h.Store.Put(ctx, key, body, "application/octet-stream"); perr != nil {
		rec["status"] = "failed"
		rec["error"] = "store put: " + perr.Error()
		h.addRecord(rec)
		return
	}
	sum := sha256.Sum256(body)
	rec["object_key"] = key
	rec["size_bytes"] = len(body)
	rec["sha256"] = hex.EncodeToString(sum[:])
	rec["status"] = "stored"
	h.addRecord(rec)
}

func timeFromMs(ms int64) time.Time {
	if ms <= 0 {
		return time.Now().UTC()
	}
	return time.UnixMilli(ms).UTC()
}

func (h *Handler) gapRecord(from, to time.Time, cause string, chats []string, recovered int, note string) {
	if chats == nil {
		chats = []string{}
	}
	rec := map[string]any{
		"kind":            "gap",
		"account_mid":     h.OwnMid,
		"started_at":      from.Format("2006-01-02T15:04:05.000Z07:00"),
		"ended_at":        to.Format("2006-01-02T15:04:05.000Z07:00"),
		"cause":           cause,
		"backfill_chats":  chats,
		"recovered_count": recovered,
		"note":            note,
		"recorded_at":     isoNow(),
	}
	h.addRecord(rec)
}

// OnConnDown records the start of a receive gap.
func (h *Handler) OnConnDown(reason string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.downFrom = time.Now().UTC()
	h.downWhy = reason
	h.recovered = 0
}

// OnConnUp closes a receive gap with a gap record.
func (h *Handler) OnConnUp() {
	h.mu.Lock()
	if h.downFrom.IsZero() {
		h.mu.Unlock()
		return
	}
	from, why, recovered := h.downFrom, h.downWhy, h.recovered
	h.downFrom = time.Time{}
	h.mu.Unlock()
	h.gapRecord(from, time.Now().UTC(), "conn_down:"+why, nil, recovered, "")
}

func (h *Handler) addRecord(rec map[string]any) {
	b, err := json.Marshal(rec)
	if err != nil {
		return
	}
	h.mu.Lock()
	h.buf = append(h.buf, b)
	need := len(h.buf) >= 50
	h.mu.Unlock()
	if need {
		h.Flush()
	}
}

// Flush writes buffered records as one JSONL object into the data
// area and verifies the write landed (Head), so a record either
// exists in the data area or the loss is itself recorded as a gap.
func (h *Handler) Flush() {
	h.mu.Lock()
	if len(h.buf) == 0 {
		h.mu.Unlock()
		return
	}
	batch := h.buf
	h.buf = nil
	h.mu.Unlock()
	var body []byte
	for _, line := range batch {
		body = append(body, line...)
		body = append(body, '\n')
	}
	now := time.Now().UTC()
	key := fmt.Sprintf("%s%s/%s.jsonl", h.Prefix, now.Format("2006-01-02"), store.NewUUID())
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	putErr := h.Store.Put(ctx, key, body, "application/x-ndjson")
	if putErr == nil {
		ok, herr := h.Store.Head(ctx, key)
		if herr != nil || !ok {
			putErr = fmt.Errorf("write verification failed for %s", key)
		}
	}
	h.mu.Lock()
	if putErr == nil {
		h.stats.RecordsWritten += int64(len(batch))
		h.stats.BatchesWritten++
	} else {
		h.stats.WriteFailures++
	}
	h.stats.LastFlushAt = time.Now()
	h.mu.Unlock()
	if putErr != nil {
		if h.Rec != nil {
			h.Rec.Emit(supervise.Event{Kind: "note", Account: h.Account,
				Detail: map[string]any{"at": "record_put", "error": putErr.Error(), "records": len(batch)}})
		}
		h.gapRecord(now, now, "record_put_failed", nil, 0, fmt.Sprintf("lost %d records: %v", len(batch), putErr))
	}
}

// StartFlusher flushes records every 2 seconds and emits ingest
// statistics every 5 minutes so receive-time completeness is
// observable (design §5.3, §7.1).
func (h *Handler) StartFlusher(ctx context.Context) {
	go func() {
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		stats := time.NewTicker(5 * time.Minute)
		defer stats.Stop()
		for {
			select {
			case <-ctx.Done():
				h.Flush()
				h.emitStats()
				return
			case <-t.C:
				h.Flush()
			case <-stats.C:
				h.emitStats()
			}
		}
	}()
}

func (h *Handler) emitStats() {
	if h.Rec == nil {
		return
	}
	st := h.Stats()
	detail := map[string]any{"at": "ingest_stats",
		"ops_received": st.OpsReceived, "records_written": st.RecordsWritten,
		"batches_written": st.BatchesWritten, "write_failures": st.WriteFailures,
		"wake_sent": st.WakeSent, "wake_failed": st.WakeFailed}
	if h.StatsExtra != nil {
		for k, v := range h.StatsExtra() {
			detail[k] = v
		}
	}
	h.Rec.Emit(supervise.Event{Kind: "note", Account: h.Account,
		Detail: detail})
}

// OnPushFrame stores non-Talk push payloads raw as well (nothing the
// client receives is selected out at save time).
func (h *Handler) OnPushFrame(serviceType int, payload []byte) {
	h.addRecord(map[string]any{
		"kind":         "push_frame",
		"service_type": serviceType,
		"payload_b64":  payload,
		"ingest_src":   "listen",
		"ingested_at":  isoNow(),
	})
}
