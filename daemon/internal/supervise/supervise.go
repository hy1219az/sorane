// Package supervise implements connection supervision S1 (design §7.1):
// structured lifecycle records for every connection (established /
// closed with a classified reason, frame-interval measurements), kept
// in the data area (Object Storage) via the store layer. Local state is
// in-flight buffering only and carries no authority.
package supervise

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"linedaemon/internal/store"
)

// Reason classes for connection termination (design §7.1).
const (
	ReasonClean       = "clean"        // orderly shutdown / context done
	ReasonReadError   = "read_error"   // stream read failed (kind in detail)
	ReasonInitFailure = "init_failure" // connection setup failed (stage in detail)
	ReasonSupervisor  = "supervisor"   // intentional close by supervision (e.g. token rotation)
	ReasonWatchdog    = "watchdog"     // S3: silence beyond threshold (kind in detail)
	ReasonAuthFailure = "auth_failure" // S2: 401/403 at establishment; budget in detail
)

// Event is one S1 lifecycle record.
type Event struct {
	TS        string         `json:"ts"`
	Kind      string         `json:"kind"` // daemon_start, daemon_exit, conn_open, conn_close, token_rotated, gap, note
	Account   string         `json:"account,omitempty"`
	ConnID    int64          `json:"conn_id,omitempty"`
	Reason    string         `json:"reason,omitempty"`
	Detail    map[string]any `json:"detail,omitempty"`
	IngestSrc string         `json:"ingest_src,omitempty"`
}

// Sink persists one JSONL batch of events into the data area.
type Sink interface {
	Put(ctx context.Context, key string, body []byte, contentType string) error
}

// Recorder buffers events and flushes them as JSONL objects into the
// data area under the lifecycle prefix.
type Recorder struct {
	sink   Sink
	prefix string // e.g. "line-daemon-lifecycle/bot/"
	mu     sync.Mutex
	buf    [][]byte
	stop   chan struct{}
	done   chan struct{}
}

func NewRecorder(sink Sink, prefix string) *Recorder {
	return &Recorder{sink: sink, prefix: prefix, stop: make(chan struct{}), done: make(chan struct{})}
}

// Start runs the periodic flusher (5s or 20 events).
func (r *Recorder) Start(ctx context.Context) {
	go func() {
		defer close(r.done)
		t := time.NewTicker(5 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-r.stop:
				r.flush(ctx)
				return
			case <-ctx.Done():
				r.flush(context.Background())
				return
			case <-t.C:
				r.flush(ctx)
			}
		}
	}()
}

// Stop flushes and waits for the flusher to finish.
func (r *Recorder) Stop() {
	close(r.stop)
	<-r.done
}

// Emit queues one event.
func (r *Recorder) Emit(ev Event) {
	if ev.TS == "" {
		ev.TS = time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	}
	b, err := json.Marshal(ev)
	if err != nil {
		return
	}
	r.mu.Lock()
	r.buf = append(r.buf, b)
	needFlush := len(r.buf) >= 20
	r.mu.Unlock()
	if needFlush {
		go r.flush(context.Background())
	}
}

func (r *Recorder) flush(ctx context.Context) {
	r.mu.Lock()
	if len(r.buf) == 0 {
		r.mu.Unlock()
		return
	}
	batch := r.buf
	r.buf = nil
	r.mu.Unlock()
	var body []byte
	for _, line := range batch {
		body = append(body, line...)
		body = append(body, '\n')
	}
	now := time.Now().UTC()
	key := fmt.Sprintf("%s%s/%s.jsonl", r.prefix, now.Format("2006-01-02"), store.NewUUID())
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := r.sink.Put(cctx, key, body, "application/x-ndjson"); err != nil {
		// Keep the batch for the next flush attempt (bounded: drop the
		// oldest half past 1000 queued events to protect memory).
		r.mu.Lock()
		r.buf = append(batch, r.buf...)
		if len(r.buf) > 1000 {
			r.buf = r.buf[len(r.buf)-1000:]
		}
		r.mu.Unlock()
	}
}

// FrameStats accumulates per-connection frame timing for S1.
type FrameStats struct {
	Frames    int64
	FirstAt   time.Time
	LastAt    time.Time
	MaxGap    time.Duration
	TotalGap  time.Duration
	gapCount  int64
	startedAt time.Time
}

func NewFrameStats(start time.Time) *FrameStats {
	return &FrameStats{startedAt: start, FirstAt: start}
}

// Frame records one received frame.
func (s *FrameStats) Frame(at time.Time) {
	if s.Frames > 0 {
		gap := at.Sub(s.LastAt)
		s.TotalGap += gap
		s.gapCount++
		if gap > s.MaxGap {
			s.MaxGap = gap
		}
	} else {
		s.FirstAt = at
	}
	s.Frames++
	s.LastAt = at
}

// Summary renders the stats for a conn_close event.
func (s *FrameStats) Summary() map[string]any {
	out := map[string]any{
		"frames":        s.Frames,
		"max_gap_ms":    s.MaxGap.Milliseconds(),
		"last_frame_at": s.LastAt.UTC().Format("2006-01-02T15:04:05.000Z"),
	}
	if s.gapCount > 0 {
		out["mean_gap_ms"] = s.TotalGap.Milliseconds() / s.gapCount
	}
	return out
}

// RingBuffer keeps the last N log lines; saved on exit only (§7.1).
type RingBuffer struct {
	mu    sync.Mutex
	lines []string
	max   int
}

func NewRingBuffer(max int) *RingBuffer { return &RingBuffer{max: max} }

func (r *RingBuffer) Add(line string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lines = append(r.lines, line)
	if len(r.lines) > r.max {
		r.lines = r.lines[len(r.lines)-r.max:]
	}
}

func (r *RingBuffer) Lines() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.lines...)
}
