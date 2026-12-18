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
}

const talkServiceType = 8

// Run connects and reconnects until ctx is cancelled.
func (c *Client) Run(ctx context.Context) {
	if c.ReconnectDelay == 0 {
		c.ReconnectDelay = time.Second
	}
	for {
		if ctx.Err() != nil {
			return
		}
		c.runOne(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(c.ReconnectDelay):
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
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://"+c.Sess.EndpointHost()+"/PUSH/1/subs?m=128", pr)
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
		c.emitClose(cn, supervise.ReasonInitFailure, map[string]any{"stage": "roundtrip", "error": err.Error()}, started)
		return
	}
	cn.resp = resp
	c.Sess.ApplyNextAccess(resp.Header)
	if c.Rec != nil {
		c.Rec.Emit(supervise.Event{Kind: "conn_open", Account: c.Account, ConnID: cn.id,
			Detail: map[string]any{"http_status": resp.StatusCode, "proto": resp.Proto}})
	}
	if c.OnConnOpen != nil {
		c.OnConnOpen()
	}

	// status frame: [0, FLAG=0, pingInterval=30], frame type 0
	c.writeFrame(cn, 0, []byte{0, 0, 30})
	// first sync sign-on
	c.sendSignOn(cn, 1)

	readErr := c.readLoop(ctx, cn)
	if ctx.Err() != nil {
		c.emitClose(cn, supervise.ReasonClean, map[string]any{"frames_summary": cn.stats.Summary()}, started)
		return
	}
	reason := supervise.ReasonReadError
	detail := map[string]any{"frames_summary": cn.stats.Summary()}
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
	if c.Rec == nil {
		return
	}
	if detail == nil {
		detail = map[string]any{}
	}
	detail["duration_ms"] = time.Since(started).Milliseconds()
	c.Rec.Emit(supervise.Event{Kind: "conn_close", Account: c.Account, ConnID: cn.id, Reason: reason, Detail: detail})
	if c.OnConnClose != nil {
		c.OnConnClose(reason)
	}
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
