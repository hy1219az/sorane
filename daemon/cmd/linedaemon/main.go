// linedaemon: the Go LINE daemon (design §9.4). One process per
// account. Subcommands: serve (listen + MCP), rpc (one-shot calls for
// verification), store-selftest.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	gen "linedaemon/gen/linedaemon/thrift/line"
	"linedaemon/internal/e2ee"
	"linedaemon/internal/guard"
	"linedaemon/internal/legy"
	"linedaemon/internal/mcpserver"
	"linedaemon/internal/media"
	"linedaemon/internal/profile"
	"linedaemon/internal/receive"
	"linedaemon/internal/session"
	"linedaemon/internal/store"
	"linedaemon/internal/supervise"
	"linedaemon/internal/talk"
	"linedaemon/internal/wake"
)

type Config struct {
	Account       string `json:"account"` // "bot" | "personal"
	ProfilePath   string `json:"profile_path"`
	ExpectedMid   string `json:"expected_mid"`
	Encrypted     string `json:"encrypted"` // off|auto|on (default off = production listen form)
	MCPAddr       string `json:"mcp_addr"`  // e.g. 127.0.0.1:8899
	Listen        bool   `json:"listen"`
	MarkRead      bool   `json:"mark_read"` // bot only; forced off for personal
	Store         struct {
		OCIConfig     string `json:"oci_config"`
		OCIProfile    string `json:"oci_profile"`
		Mode          string `json:"mode"` // "" (api key) | "instance_file"
		InstanceDir   string `json:"instance_dir"`
		Region        string `json:"region"`
		Namespace     string `json:"namespace"`
		Bucket        string `json:"bucket"`
		RecordPrefix  string `json:"record_prefix"`   // data-area prefix for chat records
		MediaPrefix   string `json:"media_prefix"`    // data-area prefix for media bodies
		LifePrefix    string `json:"lifecycle_prefix"` // data-area prefix for S1 lifecycle events
	} `json:"store"`
	// Wake (design D5) sends the notify/v2 envelope to the
	// Cloudflare Queue on each live talk event. Personal only;
	// the producer token is read from Vault (CFSecretID) through
	// the store identity and held in memory only.
	Wake struct {
		Enabled     bool   `json:"enabled"`
		CFAccountID string `json:"cf_account_id"`
		CFQueueID   string `json:"cf_queue_id"`
		CFSecretID  string `json:"cf_secret_id"`
	} `json:"wake"`
}

func storeConfig(cfg *Config) store.Config {
	return store.Config{
		OCIConfigPath: cfg.Store.OCIConfig,
		OCIProfile:    cfg.Store.OCIProfile,
		Mode:          cfg.Store.Mode,
		InstanceDir:   cfg.Store.InstanceDir,
		Region:        cfg.Store.Region,
		Namespace:     cfg.Store.Namespace,
		Bucket:        cfg.Store.Bucket,
	}
}

func loadConfig(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cfg Config
	if err := json.Unmarshal(b, &cfg); err != nil {
		return nil, err
	}
	if cfg.Account == "" {
		cfg.Account = "personal"
	}
	if cfg.Encrypted == "" {
		cfg.Encrypted = "off"
	}
	return &cfg, nil
}

func encMode(s string) session.EncryptedMode {
	switch s {
	case "auto":
		return session.EncryptedAuto
	case "on":
		return session.EncryptedOn
	}
	return session.EncryptedOff
}

type botMarker struct{ tc *talk.Client }

func (m botMarker) MarkRead(ctx context.Context, chatMid, messageID string) error {
	return m.tc.SendChatChecked(ctx, m.tc.NextReqSeq("talk"), chatMid, messageID)
}

func buildStack(cfg *Config) (*profile.Profile, *talk.Client, *e2ee.KeySource, error) {
	prof, err := profile.Load(cfg.ProfilePath)
	if err != nil {
		return nil, nil, nil, err
	}
	sess, err := session.New(prof, session.Config{Encrypted: encMode(cfg.Encrypted)})
	if err != nil {
		return nil, nil, nil, err
	}
	tc := talk.New(sess)
	keys := &e2ee.KeySource{Prof: prof, Talk: tc}
	return prof, tc, keys, nil
}

func cmdServe(cfgPath string) error {
	cfg, err := loadConfig(cfgPath)
	if err != nil {
		return err
	}
	prof, tc, keys, err := buildStack(cfg)
	if err != nil {
		return err
	}
	_ = prof
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Identity verification at startup (fail-closed for writes; the
	// daemon still serves reads for diagnosis, per §6.1).
	ownProfile, err := tc.GetProfile(ctx)
	if err != nil {
		return fmt.Errorf("startup getProfile: %w", err)
	}
	ownMid := ownProfile.Mid
	keys.SelfMid = ownMid
	if cfg.ExpectedMid != "" && ownMid != cfg.ExpectedMid {
		return fmt.Errorf("identity mismatch at startup: profile mid is not expected_mid")
	}
	fmt.Printf("linedaemon %s: identity ok mid=%s display=%q\n", cfg.Account, ownMid, ownProfile.DisplayName)

	st, err := store.New(storeConfig(cfg))
	if err != nil {
		return err
	}
	rec := supervise.NewRecorder(st, cfg.Store.LifePrefix)
	rec.Start(ctx)
	rec.Emit(supervise.Event{Kind: "daemon_start", Account: cfg.Account,
		Detail: map[string]any{"mid": ownMid, "encrypted": cfg.Encrypted}})

	verified := &atomic.Bool{}
	verified.Store(true)
	gd := guard.New(cfg.Account, ownMid, func() (string, error) {
		p, err := tc.GetProfile(context.Background())
		if err != nil {
			return "", err
		}
		return p.Mid, nil
	})

	var marker receive.Marker
	if cfg.Account == "bot" && cfg.MarkRead {
		marker = botMarker{tc}
	}
	handler := &receive.Handler{
		Store: st, Prefix: cfg.Store.RecordPrefix, Account: cfg.Account,
		OwnMid: ownMid, Marker: marker, Rec: rec,
		MediaPrefix: cfg.Store.MediaPrefix,
		Decryptor:   keys,
		Media:       &media.Fetcher{Sess: tc.Sess, Keys: keys},
	}
	if cfg.Wake.Enabled {
		if cfg.Account != "personal" {
			return fmt.Errorf("wake is defined for the personal account only")
		}
		secretID := cfg.Wake.CFSecretID
		handler.Waker = wake.New(wake.Config{
			AccountID: cfg.Wake.CFAccountID,
			QueueID:   cfg.Wake.CFQueueID,
			FetchSecret: func(ctx context.Context) (string, error) {
				return st.SecretValue(ctx, secretID)
			},
		})
		fmt.Printf("linedaemon %s: wake enabled (queue %s)\n",
			cfg.Account, cfg.Wake.CFQueueID)
	}
	handler.StartFlusher(ctx)

	// D2: periodic session verification (240s, as in unified-listen).
	go func() {
		t := time.NewTicker(240 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				p, err := tc.GetProfile(ctx)
				ok := err == nil && p != nil && p.Mid == ownMid
				verified.Store(ok)
				if !ok {
					gd.InvalidateIdentity()
					rec.Emit(supervise.Event{Kind: "note", Account: cfg.Account,
						Detail: map[string]any{"at": "d2_verify", "ok": false}})
				}
			}
		}
	}()

	// Chat snapshot: once at startup, then every 6 hours, so the
	// chats index stays complete without polling per message.
	go func() {
		snap := func() {
			r, err := tc.GetAllChatMids(ctx, true, true)
			if err != nil {
				return
			}
			var mids []string
			mids = append(mids, r.MemberChatMids...)
			mids = append(mids, r.InvitedChatMids...)
			var raws []json.RawMessage
			for i := 0; i < len(mids); i += 50 {
				end := i + 50
				if end > len(mids) {
					end = len(mids)
				}
				cr, err := tc.GetChats(ctx, mids[i:end], true, false)
				if err != nil || cr == nil {
					continue
				}
				for _, ch := range cr.Chats {
					b, err := json.Marshal(ch)
					if err == nil {
						raws = append(raws, json.RawMessage(b))
					}
				}
			}
			if n := handler.IngestChats(raws, "snapshot"); n > 0 {
				rec.Emit(supervise.Event{Kind: "note", Account: cfg.Account,
					Detail: map[string]any{"at": "chats_snapshot", "chats": n}})
			}
		}
		snap()
		t := time.NewTicker(6 * time.Hour)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				snap()
			}
		}
	}()

	var lc *legy.Client
	if cfg.Listen {
	lc = &legy.Client{
		Sess: tc.Sess, Talk: tc, Handler: handler, Rec: rec, Account: cfg.Account,
		OnConnClose: handler.OnConnDown, OnConnOpen: handler.OnConnUp,
		}
		handler.StatsExtra = lc.LegStats
		go lc.Run(ctx)
	}

	var httpSrv *http.Server
	if cfg.MCPAddr != "" {
		deps := &mcpserver.Deps{
			Talk: tc, Keys: keys, Guard: gd, Account: cfg.Account,
			OwnMid: ownMid, Verified: verified.Load,
			Health: func() map[string]any {
				h := map[string]any{
					"account":          cfg.Account,
					"own_mid":          ownMid,
					"session_verified": verified.Load(),
					"rpc_counts":       tc.RPCCounts(),
				}
				if lc != nil {
					h["connection"] = lc.Health()
				}
				return h
			},
		}
		httpSrv = &http.Server{Addr: cfg.MCPAddr, Handler: mcpserver.Handler(deps)}
		go func() {
			fmt.Printf("mcp listening on %s\n", cfg.MCPAddr)
			_ = httpSrv.ListenAndServe()
		}()
	}

	sig := make(chan os.Signal, 2)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig
	rec.Emit(supervise.Event{Kind: "daemon_stop", Account: cfg.Account,
		Detail: map[string]any{"reason": "signal"}})
	handler.Flush()
	rec.Stop()
	if httpSrv != nil {
		_ = httpSrv.Close()
	}
	return nil
}

func cmdRPC(cfgPath string, args []string) error {
	cfg, err := loadConfig(cfgPath)
	if err != nil {
		return err
	}
	// Personal is read-only (2026-12-19 decision): the find-and-add
	// verification methods are write operations. Refuse them before
	// the profile is opened.
	if cfg.Account != "bot" && len(args) > 0 &&
		(args[0] == "findAddById" || args[0] == "findAddByPhone") {
		return fmt.Errorf("rpc %s refused: personal account is read-only", args[0])
	}
	_, tc, keys, err := buildStack(cfg)
	if err != nil {
		return err
	}
	ctx := context.Background()
	out := func(v any) error {
		b, _ := json.MarshalIndent(v, "", " ")
		fmt.Println(string(b))
		return nil
	}
	if len(args) == 0 {
		return fmt.Errorf("usage: rpc <method> [args...]")
	}
	switch args[0] {
	case "getProfile":
		p, err := tc.GetProfile(ctx)
		if err != nil {
			return err
		}
		return out(map[string]any{"mid": p.Mid, "display_name": p.DisplayName, "userid": p.Userid})
	case "noop":
		return out(map[string]any{"ok": tc.Noop(ctx) == nil})
	case "getAllChatMids":
		r, err := tc.GetAllChatMids(ctx, true, true)
		if err != nil {
			return err
		}
		return out(r)
	case "getChats":
		r, err := tc.GetChats(ctx, args[1:], true, false)
		if err != nil {
			return err
		}
		return out(r)
	case "recent":
		msgs, err := tc.GetRecentMessagesV2(ctx, args[1], 5)
		if err != nil {
			return err
		}
		var summaries []map[string]any
		for _, m := range msgs {
			if len(m.Chunks) > 0 {
				_ = keys.DecryptMessage(ctx, m)
			}
			summaries = append(summaries, map[string]any{
				"id": m.ID, "from": m.From, "to": m.To, "contentType": m.ContentType.String(),
				"text": m.Text, "createdTime": m.CreatedTime, "contentMetadata": m.ContentMetadata,
			})
		}
		return out(summaries)
	case "backfill":
		// D3 path: fetch history and record it into the data area.
		prof2, err := tc.GetProfile(ctx)
		if err != nil {
			return err
		}
		keys.SelfMid = prof2.Mid
		st, err := store.New(storeConfig(cfg))
		if err != nil {
			return err
		}
		h := &receive.Handler{Store: st, Prefix: cfg.Store.RecordPrefix, Account: cfg.Account, OwnMid: prof2.Mid}
		msgs, err := tc.GetRecentMessagesV2(ctx, args[1], 20)
		if err != nil {
			return err
		}
		n := h.IngestMessages(ctx, msgs, "backfill")
		return out(map[string]any{"recorded": n, "chat": args[1]})
	case "findAddById":
		// W10 verification: findAndAddContactsByUserid.
		res, err := tc.FindAndAddContactsByUserid(ctx, tc.NextReqSeq("talk"), args[1], "")
		if err != nil {
			return err
		}
		return out(res)
	case "findAddByPhone":
		// W10 verification: findAndAddContactsByPhone.
		res, err := tc.FindAndAddContactsByPhone(ctx, tc.NextReqSeq("talk"), args[1:], "")
		if err != nil {
			return err
		}
		return out(res)
	case "relationProbe":
		// Relation path probe: call getFriendRequests on the given path.
		path := args[1]
		res := gen.NewGetFriendRequestsResult()
		rargs := gen.NewGetFriendRequestsArgs()
		if err := tc.Call(ctx, path, "getFriendRequests", rargs, res); err != nil {
			return err
		}
		n := 0
		if res.Success != nil {
			n = len(res.Success)
		}
		return out(map[string]any{"path": path, "friend_requests": n})
	}
	return fmt.Errorf("unknown rpc method %s", args[0])
}

func cmdStoreSelftest(cfgPath string) error {
	cfg, err := loadConfig(cfgPath)
	if err != nil {
		return err
	}
	st, err := store.New(storeConfig(cfg))
	if err != nil {
		return err
	}
	ctx := context.Background()
	key := cfg.Store.RecordPrefix + "selftest-" + store.NewUUID() + ".txt"
	if err := st.Put(ctx, key, []byte("linedaemon store selftest"), "text/plain"); err != nil {
		return err
	}
	body, err := st.Get(ctx, key)
	if err != nil {
		return err
	}
	fmt.Printf("store selftest ok: %s -> %q\n", key, string(body))
	return nil
}

func cmdStoreList(cfgPath string, args []string) error {
	cfg, err := loadConfig(cfgPath)
	if err != nil {
		return err
	}
	st, err := store.New(storeConfig(cfg))
	if err != nil {
		return err
	}
	ctx := context.Background()
	prefix := cfg.Store.RecordPrefix
	if len(args) > 0 {
		prefix = args[0]
	}
	objs, err := st.List(ctx, prefix)
	if err != nil {
		return err
	}
	for _, o := range objs {
		fmt.Printf("%s %d\n", o.Name, o.Size)
	}
	if len(args) > 1 && args[1] == "show" {
		for _, o := range objs {
			body, err := st.Get(ctx, o.Name)
			if err != nil {
				return err
			}
			fmt.Printf("--- %s\n%s\n", o.Name, string(body))
		}
	}
	return nil
}

// cmdWakeSelftest sends one test-marked envelope through the
// production wake path (the forwarder's --test-wake equivalent)
// and reports whether the Queue confirmed it. It does not touch
// the LINE profile or the session.
func cmdWakeSelftest(cfgPath string) error {
	cfg, err := loadConfig(cfgPath)
	if err != nil {
		return err
	}
	if !cfg.Wake.Enabled {
		return fmt.Errorf("wake is not enabled in this config")
	}
	st, err := store.New(storeConfig(cfg))
	if err != nil {
		return err
	}
	secretID := cfg.Wake.CFSecretID
	sender := wake.New(wake.Config{
		AccountID: cfg.Wake.CFAccountID,
		QueueID:   cfg.Wake.CFQueueID,
		FetchSecret: func(ctx context.Context) (string, error) {
			return st.SecretValue(ctx, secretID)
		},
	})
	m := wake.Message{
		MessageID:     "test-" + store.NewUUID(),
		ChatMid:       "test",
		ChatType:      "USER",
		SenderMid:     "test",
		ContentType:   "NONE",
		CreatedTimeMs: time.Now().UnixMilli(),
		Test:          true,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := sender.Send(ctx, m); err != nil {
		fmt.Printf("test wake unconfirmed id=line-personal-%s: %v\n",
			m.MessageID, err)
		return err
	}
	fmt.Printf("test wake confirmed id=line-personal-%s\n", m.MessageID)
	return nil
}

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: linedaemon <serve|rpc|store-selftest|wake-selftest> <config.json> [args...]")
		os.Exit(2)
	}
	cmd, cfgPath := os.Args[1], os.Args[2]
	// Keep runtime files next to the config.
	_ = filepath.Dir(cfgPath)
	var err error
	switch {
	case cmd == "serve":
		err = cmdServe(cfgPath)
	case cmd == "rpc":
		err = cmdRPC(cfgPath, os.Args[3:])
	case cmd == "store-selftest":
		err = cmdStoreSelftest(cfgPath)
	case cmd == "wake-selftest":
		err = cmdWakeSelftest(cfgPath)
	case cmd == "store-list":
		err = cmdStoreList(cfgPath, os.Args[3:])
	case strings.HasPrefix(cmd, "store"):
		err = cmdStoreSelftest(cfgPath)
	default:
		err = fmt.Errorf("unknown command %s", cmd)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
