// Package session is the LINE RPC client: standard headers, access-token
// rotation via x-line-next-access, MUST_REFRESH_V3_TOKEN handling, and
// the plain / legy-encrypted transport choice, mirroring linejs
// base/request.
package session

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/apache/thrift/lib/go/thrift"

	gen "linedaemon/gen/linedaemon/thrift/line"
	"linedaemon/internal/profile"
	"linedaemon/internal/wire"
)

// EncryptedMode selects the transport for talk-path calls.
type EncryptedMode int

const (
	EncryptedAuto EncryptedMode = iota // linejs default: JWT-like token + talk path
	EncryptedOff
	EncryptedOn
)

// Config carries the platform-specific session settings.
type Config struct {
	EndpointHost string // default legy.line-apps.com
	Encrypted    EncryptedMode
	Timeout      time.Duration
	// OnTokenRotated is called after the profile has been saved with a
	// new access token (supervision hook).
	OnTokenRotated func(oldTok, newTok string)
}

type Session struct {
	prof       *profile.Profile
	cfg        Config
	http       *http.Client
	systemType string
	userAgent  string
	legy       *legyTransport
}

var deviceSystems = map[string][2]string{
	"DESKTOPWIN":       {"WINDOWS", "10.0.0-NT-x64"},
	"DESKTOPMAC":       {"MAC", "13.0.0"},
	"ANDROID":          {"Android OS", "16"},
	"ANDROIDSECONDARY": {"Android OS", "16"},
	"IOS":              {"iOS", "18.0"},
	"IOSIPAD":          {"iOS", "18.0"},
	"WATCHOS":          {"Watch OS", "11.0"},
	"WEAROS":           {"Wear OS", "3.0"},
}

// New builds a session from a profile.
func New(prof *profile.Profile, cfg Config) (*Session, error) {
	sys, ok := deviceSystems[prof.Device]
	if !ok {
		return nil, fmt.Errorf("unknown device %q", prof.Device)
	}
	if cfg.EndpointHost == "" {
		cfg.EndpointHost = "legy.line-apps.com"
		if prof.Endpoint != "" {
			cfg.EndpointHost = strings.TrimPrefix(strings.TrimPrefix(prof.Endpoint, "https://"), "http://")
		}
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 30 * time.Second
	}
	s := &Session{
		prof:       prof,
		cfg:        cfg,
		http:       &http.Client{Timeout: cfg.Timeout},
		systemType: fmt.Sprintf("%s\t%s\t%s\t%s", prof.Device, prof.AppVersion, sys[0], sys[1]),
		userAgent:  "Line/" + prof.AppVersion,
	}
	s.legy = newLegyTransport("https://gf.line.naver.jp/enc")
	return s, nil
}

// Token returns the profile's current access token.
func (s *Session) Token() string { return s.prof.Token() }

// Profile returns the underlying profile.
func (s *Session) Profile() *profile.Profile { return s.prof }

// SystemType is the x-line-application header value.
func (s *Session) SystemType() string { return s.systemType }

// UserAgent is the user-agent header value.
func (s *Session) UserAgent() string { return s.userAgent }

// EndpointHost is the API host.
func (s *Session) EndpointHost() string { return s.cfg.EndpointHost }

// Headers returns the standard request headers (linejs getHeader).
func (s *Session) Headers(method string) http.Header {
	h := http.Header{}
	h.Set("Accept", "application/x-thrift")
	h.Set("User-Agent", s.userAgent)
	h.Set("X-Line-Application", s.systemType)
	h.Set("Content-Type", "application/x-thrift")
	h.Set("X-Lal", "ja_JP")
	h.Set("X-Lpv", "1")
	h.Set("X-Lhm", method)
	h.Set("Accept-Encoding", "gzip")
	if tok := s.prof.Token(); tok != "" {
		h.Set("X-Line-Access", tok)
	}
	return h
}

// ErrException is returned when the service replies with an exception
// struct in field 1.
type ErrException struct {
	Code   string
	Reason string
	Raw    string
}

func (e *ErrException) Error() string {
	return fmt.Sprintf("line exception %s: %s", e.Code, e.Reason)
}

// Call performs one RPC: args -> result. The result struct must be a
// generated *_result type; its field 1, when a *TalkException-like
// struct, is surfaced as ErrException by the typed wrappers.
func (s *Session) Call(ctx context.Context, path, method string, args, result thrift.TStruct) error {
	return s.call(ctx, path, method, args, result, false)
}

func (s *Session) call(ctx context.Context, path, method string, args, result thrift.TStruct, isRetry bool) error {
	body, err := wire.MarshalStruct(args)
	if err != nil {
		return fmt.Errorf("marshal %s: %w", method, err)
	}
	reqBytes, err := wire.EncodeRequest(method, body)
	if err != nil {
		return err
	}
	respBody, err := s.do(ctx, path, reqBytes)
	if err != nil {
		return err
	}
	msg, err := wire.DecodeResponse(respBody)
	if err != nil {
		return fmt.Errorf("decode %s response: %w", method, err)
	}
	if msg.Type == 3 { // EXCEPTION: body is a TApplicationException-like struct; surface raw
		return &ErrException{Code: "THRIFT_EXCEPTION", Raw: fmt.Sprintf("msg=%s bodyLen=%d", msg.Name, len(msg.Body))}
	}
	if err := wire.UnmarshalStruct(msg.Body, result); err != nil {
		return fmt.Errorf("unmarshal %s result: %w", method, err)
	}
	return nil
}

// do sends one request body and returns the (decrypted) response body,
// applying token rotation and one refresh retry.
func (s *Session) do(ctx context.Context, path string, reqBytes []byte) ([]byte, error) {
	respBody, status, err := s.doOnce(ctx, path, reqBytes)
	if err != nil {
		return nil, err
	}
	_ = status
	// Exception detection happens on the parsed result in typed
	// wrappers; refresh handling needs the parsed form, so it lives in
	// CallTyped. do() itself is transport only.
	return respBody, nil
}

func (s *Session) doOnce(ctx context.Context, path string, reqBytes []byte) ([]byte, int, error) {
	useEncrypted := false
	switch s.cfg.Encrypted {
	case EncryptedOn:
		useEncrypted = true
	case EncryptedAuto:
		useEncrypted = isLegyTalkPath(path) && shouldUseLegyEncryptedAccess(s.prof.Token())
	case EncryptedOff:
	}
	if useEncrypted {
		return s.legy.fetch(ctx, s, path, reqBytes)
	}
	url := "https://" + s.cfg.EndpointHost + path
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(reqBytes))
	if err != nil {
		return nil, 0, err
	}
	req.Header = s.Headers(http.MethodPost)
	resp, err := s.http.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	s.applyNextAccess(resp.Header)
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, err
	}
	return body, resp.StatusCode, nil
}

// applyNextAccess persists a rotated access token from a response.
func (s *Session) applyNextAccess(h http.Header) {
	next := h.Get("x-line-next-access")
	if next == "" || next == s.prof.Token() {
		return
	}
	old := s.prof.Token()
	s.prof.SetToken(next)
	_ = s.prof.Save()
	if s.cfg.OnTokenRotated != nil {
		s.cfg.OnTokenRotated(old, next)
	}
}

// ApplyNextAccess exposes rotation handling for streaming callers (legy).
func (s *Session) ApplyNextAccess(h http.Header) { s.applyNextAccess(h) }

// Refresh performs the AccessTokenRefreshService refresh flow and
// persists the new credential set. Requires a stored refreshToken.
func (s *Session) Refresh(ctx context.Context) error {
	rt, ok := s.prof.StorageString("refreshToken")
	if !ok || rt == "" {
		return errors.New("no refreshToken in profile storage")
	}
	args := gen.NewRefreshArgs()
	args.Request = gen.NewRefreshAccessTokenRequest()
	args.Request.RefreshToken = rt
	res := gen.NewRefreshResult()
	if err := s.call(ctx, "/EXT/auth/tokenrefresh/v1", "refresh", args, res, true); err != nil {
		return err
	}
	if res.AccessTokenRefreshException != nil {
		return &ErrException{Code: "REFRESH_FAILED", Raw: fmt.Sprintf("%+v", res.AccessTokenRefreshException)}
	}
	r := res.Success
	if r == nil {
		return errors.New("refresh: empty response")
	}
	s.prof.SetToken(r.AccessToken)
	if r.RefreshToken != "" {
		s.prof.SetStorageString("refreshToken", r.RefreshToken)
	}
	if r.TokenIssueTimeEpochSec > 0 && r.DurationUntilRefreshInSec > 0 {
		expireMs := (r.TokenIssueTimeEpochSec + r.DurationUntilRefreshInSec) * 1000
		s.prof.SetStorage("expire", []byte(fmt.Sprintf("%d", expireMs)))
	}
	return s.prof.Save()
}

// HandlePossibleRefresh inspects a result exception; when it is
// MUST_REFRESH_V3_TOKEN and a refresh token exists, refresh once.
// Returns true when a refresh happened (caller should retry the call).
func (s *Session) HandlePossibleRefresh(ctx context.Context, exc *gen.TalkException) (bool, error) {
	if exc == nil || exc.Code.String() != "MUST_REFRESH_V3_TOKEN" {
		return false, nil
	}
	if _, ok := s.prof.StorageString("refreshToken"); !ok {
		return false, nil
	}
	if err := s.Refresh(ctx); err != nil {
		return false, err
	}
	return true, nil
}

func isLegyTalkPath(path string) bool {
	switch path {
	case "/S3", "/S4", "/V4", "/SYNC3", "/SYNC4", "/P4", "/P5", "/NP4", "/NP5", "/C5", "/CA5", "/ECA5":
		return true
	}
	return false
}
