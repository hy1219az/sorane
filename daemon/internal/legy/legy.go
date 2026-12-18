// Package legy implements the LINE push connection: an HTTP/2 streaming
// POST to legy.line-apps.com/PUSH/1/subs carrying the framed sign-on
// protocol (Talk sync), server pings, and push frames. It is a Go port
// of linejs base/push + base/polling, Talk service only, with S1
// lifecycle recording wired in from the start.
package legy

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/net/http2"

	gen "linedaemon/gen/linedaemon/thrift/line"
	"linedaemon/internal/session"
	"linedaemon/internal/supervise"
	"linedaemon/internal/talk"
	"linedaemon/internal/tmc"
	"linedaemon/internal/wire"
)

// SyncState is the Talk sync cursor.
type SyncState struct {
	Revision      int64
	GlobalRev     int64
	IndividualRev int64
}

// Handler receives decoded operations and push frames.
type Handler interface {
	OnOperation(op *gen.Pb1C13154r6)
	OnPushFrame(serviceType int, payload []byte)
}

// Client is the push connection manager.
type Client struct {
	Sess           *session.Session
	Talk           *talk.Client
	Rec            *supervise.Recorder
	Account        string
	Handler        Handler
	ReconnectDelay time.Duration
	// Optional lifecycle callbacks (gap accounting lives in the
	// receive handler; supervision events are emitted regardless).
	OnConnOpen  func()
	OnConnClose func(reason string)

	State SyncState

	connSeq  int64
	mu       sync.Mutex // write mutex for the active connection
	noopBusy atomic.Bool

	// S2/S3/S5 supervision state (design §7.2/7.3/7.5).
	lastFrameNano  atomic.Int64 // last frame received (any type)
	signOnNano     atomic.Int64 // last sign-on sent
	signOnRespNano atomic.Int64 // last sign-on response received
	connOpenNano   atomic.Int64 // when the current connection established
	reconnects     atomic.Int64 // completed runOne cycles
	consecFails    atomic.Int64 // consecutive short-lived/failed cycles
	lastCloseWhy   atomic.Value // string: reason of the last close
	lastCloseAge   atomic.Int64 // seconds the last connection lived
	parked         atomic.Bool  // S2 auth budget exhausted: stay down
	authMu         sync.Mutex
	authFails      []time.Time // auth failure timestamps (windowed)
	initMu         sync.Mutex
	initFails      map[string]int64 // init failures by stage

	// Observability counters (read via LegStats).
	FramesIn      atomic.Int64
	SignOnSent    atomic.Int64
	SyncResponses atomic.Int64
	SyncOps       atomic.Int64
	PushFrames    atomic.Int64
}

// LegStats returns the connection/sync counters for the ingest
// statistics note, so a silent sync loop is visible from outside.
func (c *Client) LegStats() map[string]any {
	return map[string]any{
		"legy_frames_in":      c.FramesIn.Load(),
		"legy_signons":        c.SignOnSent.Load(),
		"legy_sync_responses": c.SyncResponses.Load(),
		"legy_sync_ops":       c.SyncOps.Load(),
		"legy_push_frames":    c.PushFrames.Load(),
		"legy_revision":       c.State.Revision,
	}
}

const talkServiceType = 8

// Run connects and reconnects until ctx is cancelled.
//
// S5 (design §7.5): the base reconnect delay is 1s; only
// consecutive failures grow it (doubling, capped at 60s, with
// jitter), so a server outage is not hammered. A connection that
// lived at least a minute resets the failure count. S2: when the
// auth-failure budget is exhausted the client parks — it stays
// down (and visible through Health) instead of exit-looping.
func (c *Client) Run(ctx context.Context) {
	for {
		if ctx.Err() != nil {
			return
		}
		if c.parked.Load() {
			// Auth budget exhausted: remain down until the
			// process is restarted by an operator.
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Minute):
			}
			continue
		}
		started := time.Now()
		c.runOne(ctx)
		c.reconnects.Add(1)
		if ctx.Err() != nil {
			return
		}
		if time.Since(started) >= time.Minute {
			c.consecFails.Store(0)
		} else {
			c.consecFails.Add(1)
		}
		delay := c.ReconnectDelay
		if delay == 0 {
			delay = time.Second
		}
		if n := c.consecFails.Load(); n > 1 {
			shift := n - 1
			if shift > 6 {
				shift = 6
			}
			delay = delay << uint(shift)
			if delay > 60*time.Second {
				delay = 60 * time.Second
			}
			// jitter ±20%
			j := int64(delay) / 5
			delay += time.Duration((time.Now().UnixNano() % (2 * j)) - j)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

type conn struct {
	id        int64
	pipeW     *io.PipeWriter
	resp      *http.Response
	tokenAt   string
	stats     *supervise.FrameStats
	closeOnce sync.Once
	reason    atomic.Value // string
	detail    atomic.Value // map[string]any

	established atomic.Bool // S2: first frame received
	httpStatus  int
}

func (cn *conn) closeWith(reason string, detail map[string]any) {
	cn.reason.Store(reason)
	if detail != nil {
		cn.detail.Store(detail)
	}
	cn.closeOnce.Do(func() {
		if cn.pipeW != nil {
			_ = cn.pipeW.Close()
		}
		if cn.resp != nil {
			_ = cn.resp.Body.Close()
		}
	})
}

func (c *Client) runOne(ctx context.Context) {
	cn := &conn{id: atomic.AddInt64(&c.connSeq, 1), tokenAt: c.SessProfileToken()}
	started := time.Now()
	cn.stats = supervise.NewFrameStats(started)

	pr, pw := io.Pipe()
	cn.pipeW = pw
	tr := &http2.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}}
	// The subscription mask must match the reference client
	// exactly: linejs signs on to services [3, 8] only, so
	// m = (1<<2)|(1<<7) = 132. A wider mask (932, services
	// 3/6/8/9/10) makes the server answer every Talk sync
	// sign-on with a fullSyncResponse and never deliver
	// operations (measured 2026-12-18 against linejs, which
	// receives operations on the same account/session).
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://"+c.Sess.EndpointHost()+"/PUSH/1/subs?m=132", pr)
	if err != nil {
		c.emitClose(cn, supervise.ReasonInitFailure, map[string]any{"stage": "request_build", "error": err.Error()}, started)
		return
	}
	hdr := c.Sess.Headers(http.MethodPost)
	hdr.Set("Content-Type", "application/octet-stream")
	hdr.Set("Accept", "application/octet-stream")
	req.Header = hdr

	resp, err := tr.RoundTrip(req)
	if err != nil {
		c.countInitFail("roundtrip")
		c.emitClose(cn, supervise.ReasonInitFailure, map[string]any{"stage": "roundtrip", "error": err.Error()}, started)
		return
	}
	cn.resp = resp
	cn.httpStatus = resp.StatusCode
	c.Sess.ApplyNextAccess(resp.Header)
	if resp.StatusCode != http.StatusOK {
		// S2: establishment requires a success status. Auth
		// failures are budgeted separately and can park the
		// client (see noteAuthFailure).
		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusUnauthorized ||
			resp.StatusCode == http.StatusForbidden {
			c.noteAuthFailure()
			c.emitClose(cn, supervise.ReasonAuthFailure,
				map[string]any{"stage": "status", "http_status": resp.StatusCode,
					"parked": c.parked.Load()}, started)
			return
		}
		c.countInitFail("status")
		c.emitClose(cn, supervise.ReasonInitFailure,
			map[string]any{"stage": "status", "http_status": resp.StatusCode}, started)
		return
	}

	// status frame: [0, FLAG=0, pingInterval=30], frame type 0
	c.writeFrame(cn, 0, []byte{0, 0, 30})
	// first sync sign-on
	c.sendSignOn(cn, 1)

	wctx, wcancel := context.WithCancel(ctx)
	go c.watchdog(wctx, cn)
	readErr := c.readLoop(ctx, cn)
	wcancel()
	if ctx.Err() != nil {
		c.emitClose(cn, supervise.ReasonClean, map[string]any{"frames_summary": cn.stats.Summary()}, started)
		return
	}
	reason := supervise.ReasonReadError
	detail := map[string]any{"frames_summary": cn.stats.Summary()}
	if !cn.established.Load() {
		// S2: no frame ever arrived — an initialization
		// failure, not a read error.
		reason = supervise.ReasonInitFailure
		detail["stage"] = "first_frame"
		c.countInitFail("first_frame")
	}
	if r, ok := cn.reason.Load().(string); ok && r != "" {
		reason = r
		if d, ok := cn.detail.Load().(map[string]any); ok {
			for k, v := range d {
				detail[k] = v
			}
		}
	}
	if readErr != nil {
		detail["error"] = readErr.Error()
	}
	c.emitClose(cn, reason, detail, started)
	cn.closeWith(reason, nil)
}

func (c *Client) emitClose(cn *conn, reason string, detail map[string]any, started time.Time) {
	age := time.Since(started)
	c.lastCloseWhy.Store(reason)
	c.lastCloseAge.Store(int64(age.Seconds()))
	if c.Rec == nil {
		return
	}
	if detail == nil {
		detail = map[string]any{}
	}
	detail["duration_ms"] = age.Milliseconds()
	// S5: separate the exit types — repeated exits within
	// seconds of start are the build/config-defect type; exits
	// after a working run are the connection/path type.
	detail["age_sec"] = int64(age.Seconds())
	detail["early_exit"] = age < 10*time.Second
	c.Rec.Emit(supervise.Event{Kind: "conn_close", Account: c.Account, ConnID: cn.id, Reason: reason, Detail: detail})
	if c.OnConnClose != nil {
		c.OnConnClose(reason)
	}
}

func (c *Client) countInitFail(stage string) {
	c.initMu.Lock()
	defer c.initMu.Unlock()
	if c.initFails == nil {
		c.initFails = map[string]int64{}
	}
	c.initFails[stage]++
}

// noteAuthFailure records one 401/403 establishment failure and
// parks the client when the budget (3 within 10 minutes) is
// exhausted (design §7.2: escalate to a visible, supervised
// stop instead of an exit loop).
func (c *Client) noteAuthFailure() {
	now := time.Now()
	c.authMu.Lock()
	defer c.authMu.Unlock()
	cutoff := now.Add(-10 * time.Minute)
	kept := c.authFails[:0]
	for _, t := range c.authFails {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	c.authFails = append(kept, now)
	if len(c.authFails) >= 3 && !c.parked.Load() {
		c.parked.Store(true)
		if c.Rec != nil {
			c.Rec.Emit(supervise.Event{Kind: "note", Account: c.Account,
				Detail: map[string]any{"at": "auth_budget_exhausted",
					"failures_in_window": len(c.authFails)}})
		}
	}
}

// watchdog implements S3 (design §7.3): two silences close the
// connection — no frame at all (pings included) for over the
// threshold, and a sign-on left unanswered for over the
// threshold. The threshold is the provisional 3x the 30s ping
// interval plus margin (120s); S1 frame measurements are the
// basis for replacing it.
func (c *Client) watchdog(ctx context.Context, cn *conn) {
	const threshold = 120 * time.Second
	t := time.NewTicker(10 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		now := time.Now()
		if cn.established.Load() {
			last := c.lastFrameNano.Load()
			if open := c.connOpenNano.Load(); open > last {
				last = open
			}
			if last > 0 && now.Sub(time.Unix(0, last)) > threshold {
				cn.closeWith(supervise.ReasonWatchdog,
					map[string]any{"kind": "frame_silence",
						"silence_sec": int64(now.Sub(time.Unix(0, last)).Seconds())})
				return
			}
		}
		if s, r := c.signOnNano.Load(), c.signOnRespNano.Load(); s > r && s > 0 &&
			now.Sub(time.Unix(0, s)) > threshold {
			cn.closeWith(supervise.ReasonWatchdog,
				map[string]any{"kind": "signon_silence",
					"silence_sec": int64(now.Sub(time.Unix(0, s)).Seconds())})
			return
		}
	}
}

// Health is the S6 snapshot for this connection manager:
// state, current connection age, last close reason, reconnect
// totals, and init-failure counts by stage.
func (c *Client) Health() map[string]any {
	out := map[string]any{
		"parked_auth_budget": c.parked.Load(),
		"reconnects":         c.reconnects.Load(),
		"consecutive_failures": c.consecFails.Load(),
		"revision":             c.State.Revision,
		"global_revision":      c.State.GlobalRev,
		"individual_revision":  c.State.IndividualRev,
	}
	if v := c.lastCloseWhy.Load(); v != nil {
		out["last_close_reason"] = v.(string)
		out["last_close_age_sec"] = c.lastCloseAge.Load()
	}
	if open := c.connOpenNano.Load(); open > 0 {
		out["connected"] = c.lastFrameNano.Load() >= open
		out["conn_age_sec"] = int64(time.Since(time.Unix(0, open)).Seconds())
		if lf := c.lastFrameNano.Load(); lf > 0 {
			out["last_frame_age_sec"] = int64(time.Since(time.Unix(0, lf)).Seconds())
		}
	} else {
		out["connected"] = false
	}
	c.initMu.Lock()
	if len(c.initFails) > 0 {
		m := map[string]any{}
		for k, v := range c.initFails {
			m[k] = v
		}
		out["init_failures_by_stage"] = m
	}
	c.initMu.Unlock()
	c.authMu.Lock()
	out["auth_failures_in_window"] = len(c.authFails)
	c.authMu.Unlock()
	return out
}

func (c *Client) writeFrame(cn *conn, frameType byte, payload []byte) {
	frame := make([]byte, 3+len(payload))
	frame[0] = byte(len(payload) >> 8)
	frame[1] = byte(len(payload))
	frame[2] = frameType
	copy(frame[3:], payload)
	c.mu.Lock()
	defer c.mu.Unlock()
	_, _ = cn.pipeW.Write(frame)
}

var signOnSeq atomic.Int64

func (c *Client) sendSignOn(cn *conn, id int) {
	args := gen.NewSyncArgs()
	args.Request = gen.NewSyncRequest()
	args.Request.LastRevision = c.State.Revision
	args.Request.Count = 100
	args.Request.LastGlobalRevision = c.State.GlobalRev
	args.Request.LastIndividualRevision = c.State.IndividualRev
	body, err := wire.MarshalStruct(args)
	if err != nil {
		return
	}
	reqBytes, err := wire.EncodeRequest("sync", body)
	if err != nil {
		return
	}
	payload := make([]byte, 0, 6+len(reqBytes))
	payload = append(payload, byte(id>>8), byte(id))
	payload = append(payload, talkServiceType, 0)
	payload = append(payload, byte(len(reqBytes)>>8), byte(len(reqBytes)))
	payload = append(payload, reqBytes...)
	c.SignOnSent.Add(1)
	c.signOnNano.Store(time.Now().UnixNano())
	c.writeFrame(cn, 2, payload)
}

func (c *Client) readLoop(ctx context.Context, cn *conn) error {
	r := cn.resp.Body
	pending := map[int][]byte{}
	signOnID := 1
	header := make([]byte, 3)
	for {
		if _, err := io.ReadFull(r, header); err != nil {
			return err
		}
		length := int(header[0])<<8 | int(header[1])
		frameType := header[2]
		payload := make([]byte, length)
		if _, err := io.ReadFull(r, payload); err != nil {
			return err
		}
		cn.stats.Frame(time.Now())
		c.FramesIn.Add(1)
		c.lastFrameNano.Store(time.Now().UnixNano())
		if cn.established.CompareAndSwap(false, true) {
			// S2: the connection counts as established only
			// once the first frame (the server's status
			// frame) has actually arrived.
			c.connOpenNano.Store(time.Now().UnixNano())
			if c.Rec != nil {
				c.Rec.Emit(supervise.Event{Kind: "conn_open", Account: c.Account, ConnID: cn.id,
					Detail: map[string]any{"http_status": cn.httpStatus}})
			}
			if c.OnConnOpen != nil {
				c.OnConnOpen()
			}
		}
		switch frameType {
		case 0: // status
		case 1: // ping
			if len(payload) < 3 {
				continue
			}
			pingType := payload[0]
			pingID := int(payload[1])<<8 | int(payload[2])
			if pingType == 2 { // ACK_REQUIRED
				c.writeFrame(cn, 1, []byte{1, payload[1], payload[2]})
				if pingID%3 == 0 {
					c.tokenCheck(ctx, cn)
				}
			}
		case 3: // sign-on response
			if len(payload) < 2 {
				continue
			}
			reqID := int(payload[0])<<8 | int(payload[1])
			isFin := reqID&0x8000 != 0
			reqID &= 0x7fff
			data := payload[2:]
			if !isFin {
				pending[reqID] = append(pending[reqID], data...)
				continue
			}
			if prev, ok := pending[reqID]; ok {
				data = append(prev, data...)
				delete(pending, reqID)
			}
			if reqID == signOnID {
				c.handleSyncResponse(cn, data)
				signOnID++
				c.sendSignOn(cn, signOnID)
			}
		case 4: // push
			c.PushFrames.Add(1)
			if len(payload) < 6 {
				continue
			}
			pushType := payload[0]
			serviceType := int(payload[1])
			pushID := payload[2:6]
			if pushType == 2 { // ACK_REQUIRED
				ack := append([]byte{1, payload[1]}, pushID...)
				c.writeFrame(cn, 4, ack)
			}
			if c.Handler != nil {
				c.Handler.OnPushFrame(serviceType, payload[6:])
			}
		}
	}
}

// tokenCheck mirrors linejs's ping callback: every third ping, probe
// with noop; if the access token rotated, rebuild the connection.
func (c *Client) tokenCheck(ctx context.Context, cn *conn) {
	if !c.noopBusy.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer c.noopBusy.Store(false)
		nctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		if err := c.Talk.Noop(nctx); err != nil {
			return
		}
		if now := c.SessProfileToken(); now != "" && now != cn.tokenAt {
			cn.closeWith(supervise.ReasonSupervisor, map[string]any{"cause": "token_rotated"})
			if c.Rec != nil {
				c.Rec.Emit(supervise.Event{Kind: "token_rotated", Account: c.Account, ConnID: cn.id})
			}
		}
	}()
}

func (c *Client) handleSyncResponse(cn *conn, data []byte) {
	c.signOnRespNano.Store(time.Now().UnixNano())
	n := c.SyncResponses.Add(1)
	if n <= 3 || n%500 == 0 {
		if c.Rec != nil {
			end := len(data)
			if end > 48 {
				end = 48
			}
			c.Rec.Emit(supervise.Event{Kind: "note", Account: c.Account, ConnID: cn.id,
				Detail: map[string]any{"at": "sync_response_probe",
					"n": n, "len": len(data),
					"head_hex": fmt.Sprintf("%x", data[:end])}})
		}
	}
	tree, err := tmc.Decode(data)
	if err != nil {
		if c.Rec != nil {
			c.Rec.Emit(supervise.Event{Kind: "note", Account: c.Account, ConnID: cn.id,
				Detail: map[string]any{"at": "tmc_decode", "error": err.Error()}})
		}
		return
	}
	res := gen.NewSyncResult()
	if err := tmc.Fill(tree, res); err != nil {
		if c.Rec != nil {
			c.Rec.Emit(supervise.Event{Kind: "note", Account: c.Account, ConnID: cn.id,
				Detail: map[string]any{"at": "tmc_fill", "error": err.Error()}})
		}
		return
	}
	if res.E != nil {
		if c.Rec != nil {
			c.Rec.Emit(supervise.Event{Kind: "note", Account: c.Account, ConnID: cn.id,
				Detail: map[string]any{"at": "sync_exception", "code": res.E.Code.String(), "reason": res.E.Reason}})
		}
		return
	}
	sr := res.Success
	if sr == nil {
		return
	}
	if sr.FullSyncResponse != nil && sr.FullSyncResponse.NextRevision != 0 {
		c.State.Revision = sr.FullSyncResponse.NextRevision
	}
	or := sr.OperationResponse
	if or == nil {
		return
	}
	if or.GlobalEvents != nil && or.GlobalEvents.LastRevision != 0 {
		c.State.GlobalRev = or.GlobalEvents.LastRevision
	}
	if or.IndividualEvents != nil && or.IndividualEvents.LastRevision != 0 {
		c.State.IndividualRev = or.IndividualEvents.LastRevision
	}
	for _, op := range or.Operations {
		if op == nil {
			continue
		}
		c.SyncOps.Add(1)
		c.State.Revision = op.Revision
		if c.Handler != nil {
			c.Handler.OnOperation(op)
		}
	}
}

// SessProfileToken reads the session's current token via the talk
// client's session (kept small to avoid a profile import cycle here).
func (c *Client) SessProfileToken() string {
	return c.Sess.Token()
}

var _ = fmt.Sprintf
