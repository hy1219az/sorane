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
	"encoding/json"
	"fmt"
	"sync"
	"time"

	gen "linedaemon/gen/linedaemon/thrift/line"
	"linedaemon/internal/store"
	"linedaemon/internal/supervise"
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

// Stats counts ingest outcomes so completeness is verifiable at
// receive time (design §5.3).
type Stats struct {
	OpsReceived    int64
	RecordsWritten int64
	BatchesWritten int64
	WriteFailures  int64
	LastFlushAt    time.Time
}

// Handler implements legy.Handler.
type Handler struct {
	Store   RecordSink
	Prefix  string // record prefix in the data area, e.g. "linejs/"
	Account string
	OwnMid  string
	Marker  Marker // nil = never mark read
	Rec     *supervise.Recorder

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
func opRecord(op *gen.Pb1C13154r6, ingestSrc string) map[string]any {
	raw, _ := json.Marshal(op)
	return map[string]any{
		"kind":          "operation",
		"op_type":       op.Type.String(),
		"raw_operation": json.RawMessage(raw),
		"ingest_src":    ingestSrc,
		"ingested_at":   isoNow(),
	}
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
	h.addRecord(opRecord(op, "listen"))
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
		h.addRecord(map[string]any{
			"kind":        "message_snapshot",
			"raw_message": json.RawMessage(raw),
			"ingest_src":  ingestSrc,
			"ingested_at": isoNow(),
		})
		n++
	}
	h.Flush()
	return n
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
	h.Rec.Emit(supervise.Event{Kind: "note", Account: h.Account,
		Detail: map[string]any{"at": "ingest_stats",
			"ops_received": st.OpsReceived, "records_written": st.RecordsWritten,
			"batches_written": st.BatchesWritten, "write_failures": st.WriteFailures}})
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
