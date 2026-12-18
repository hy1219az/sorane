// Package mcpserver exposes the daemon's MCP tool surface. Every call
// passes through the guard (§6) at this single dispatch point. The
// read-mark tool is not registered at all on personal instances.
package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	gen "linedaemon/gen/linedaemon/thrift/line"
	"linedaemon/internal/e2ee"
	"linedaemon/internal/guard"
	"linedaemon/internal/talk"
)

// Deps wires the server to the daemon's moving parts.
type Deps struct {
	Talk     *talk.Client
	Keys     *e2ee.KeySource
	Guard    *guard.Guard
	Account  string
	OwnMid   string
	Verified func() bool // D2 session verification state
	Health   func() map[string]any
}

type out map[string]any

func textResult(v any) (*mcp.CallToolResult, out, error) {
	b, _ := json.Marshal(v)
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}, nil, nil
}

func errResult(err error) (*mcp.CallToolResult, out, error) {
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}},
		IsError: true,
	}, nil, nil
}

type emptyIn struct{}

type chatsListIn struct {
	WithMembers bool `json:"with_members,omitempty"`
}

type messagesRecentIn struct {
	ChatMid string `json:"chat_mid"`
	Count   int32  `json:"count,omitempty"`
}

type contactsGetIn struct {
	Mids []string `json:"mids"`
}

type markReadIn struct {
	ChatMid   string `json:"chat_mid"`
	MessageID string `json:"message_id"`
}

type sendIn struct {
	To              string `json:"to"`
	Text            string `json:"text"`
	GateToken       string `json:"gate_token,omitempty"`
	ApprovalContext string `json:"approval_context,omitempty"`
}

type prepareIn struct {
	Tool string          `json:"tool"`
	Args json.RawMessage `json:"args"`
}

type apiCallIn struct {
	Method          string          `json:"method"`
	Args            json.RawMessage `json:"args,omitempty"`
	GateToken       string          `json:"gate_token,omitempty"`
	ApprovalContext string          `json:"approval_context,omitempty"`
}

func messageSummary(m *gen.Message) map[string]any {
	var meta any
	if len(m.ContentMetadata) > 0 {
		mm := map[string]string{}
		for k, v := range m.ContentMetadata {
			mm[k] = v
		}
		meta = mm
	}
	var text any
	if m.Text != "" {
		text = m.Text
	}
	var related any
	if m.RelatedMessageId != "" {
		related = m.RelatedMessageId
	}
	return map[string]any{
		"id": m.ID, "chatMid": m.To, "from": m.From, "to": m.To,
		"toType": m.ToType.String(), "contentType": m.ContentType.String(),
		"contentMetadata": meta, "text": text,
		"createdTime": m.CreatedTime, "deliveredTime": m.DeliveredTime,
		"relatedMessageId": related,
	}
}

// Handler returns the streamable-HTTP MCP handler (stateless, JSON).
func Handler(d *Deps) http.Handler {
	srv := mcp.NewServer(&mcp.Implementation{Name: "linedaemon", Version: "0.1.0"}, nil)
	g := d.Guard

	mcp.AddTool(srv, &mcp.Tool{Name: "server_health", Description: "S6 health snapshot: connection state and age, last close reason, reconnect totals, init failures by stage, and per-method RPC counts."},
		func(ctx context.Context, req *mcp.CallToolRequest, in emptyIn) (*mcp.CallToolResult, out, error) {
			if d.Health == nil {
				return textResult(map[string]any{"available": false})
			}
			return textResult(d.Health())
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "auth_status", Description: "Identity and session state of this daemon instance."},
		func(ctx context.Context, req *mcp.CallToolRequest, in emptyIn) (*mcp.CallToolResult, out, error) {
			if err := g.Check(guard.ClassRead, nil, "", ""); err != nil {
				return errResult(err)
			}
			prof, err := d.Talk.GetProfile(ctx)
			if err != nil {
				return errResult(err)
			}
			return textResult(map[string]any{
				"mid": prof.Mid, "display_name": prof.DisplayName,
				"account_kind": d.Account, "expected_mid": d.OwnMid,
				"identity_matches": prof.Mid == d.OwnMid,
				"session_verified": d.Verified != nil && d.Verified(),
			})
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "profile_get", Description: "The account's own profile."},
		func(ctx context.Context, req *mcp.CallToolRequest, in emptyIn) (*mcp.CallToolResult, out, error) {
			prof, err := d.Talk.GetProfile(ctx)
			if err != nil {
				return errResult(err)
			}
			return textResult(map[string]any{
				"mid": prof.Mid, "userid": prof.Userid, "display_name": prof.DisplayName,
				"status_message": prof.StatusMessage, "picture_status": prof.PictureStatus,
				"region_code": prof.RegionCode,
			})
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "chats_list", Description: "All chat mids with chat summaries."},
		func(ctx context.Context, req *mcp.CallToolRequest, in chatsListIn) (*mcp.CallToolResult, out, error) {
			all, err := d.Talk.GetAllChatMids(ctx, true, true)
			if err != nil {
				return errResult(err)
			}
			var mids []string
			if all != nil {
				mids = append(mids, all.MemberChatMids...)
				mids = append(mids, all.InvitedChatMids...)
			}
			chats := []map[string]any{}
			if len(mids) > 0 {
				resp, err := d.Talk.GetChats(ctx, mids, in.WithMembers, false)
				if err != nil {
					return errResult(err)
				}
				if resp != nil {
					for _, ch := range resp.Chats {
						name := ""
						if ch.ChatName != "" {
							name = ch.ChatName
						}
						chats = append(chats, map[string]any{
							"chat_mid": ch.ChatMid, "type": ch.Type.String(), "name": name,
						})
					}
				}
			}
			return textResult(map[string]any{"chats": chats, "count": len(chats)})
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "messages_recent", Description: "Recent messages of a chat (decrypted when E2EE applies)."},
		func(ctx context.Context, req *mcp.CallToolRequest, in messagesRecentIn) (*mcp.CallToolResult, out, error) {
			count := in.Count
			if count <= 0 {
				count = 20
			}
			msgs, err := d.Talk.GetRecentMessagesV2(ctx, in.ChatMid, count)
			if err != nil {
				return errResult(err)
			}
			out := []map[string]any{}
			for _, m := range msgs {
				if m == nil {
					continue
				}
				if len(m.Chunks) > 0 && d.Keys != nil {
					_ = d.Keys.DecryptMessage(ctx, m)
				}
				out = append(out, messageSummary(m))
			}
			return textResult(map[string]any{"messages": out, "count": len(out)})
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "contacts_get", Description: "Contact details for mids."},
		func(ctx context.Context, req *mcp.CallToolRequest, in contactsGetIn) (*mcp.CallToolResult, out, error) {
			resp, err := d.Talk.GetContactsV3(ctx, in.Mids)
			if err != nil {
				return errResult(err)
			}
			contacts := []map[string]any{}
			if resp != nil {
				for _, r := range resp.Responses {
					if r == nil {
						continue
					}
					contacts = append(contacts, map[string]any{
						"mid": r.TargetUserMid, "user_type": r.UserType.String(),
						"profile": r.TargetProfileDetail,
					})
				}
			}
			return textResult(map[string]any{"contacts": contacts})
		})

	if !g.Personal() {
		mcp.AddTool(srv, &mcp.Tool{Name: "chat_mark_read", Description: "Mark a chat as read up to a message (bot only)."},
			func(ctx context.Context, req *mcp.CallToolRequest, in markReadIn) (*mcp.CallToolResult, out, error) {
				if err := g.Check(guard.ClassReadMark, nil, "", ""); err != nil {
					return errResult(err)
				}
				seq := d.Talk.NextReqSeq("talk")
				if err := d.Talk.SendChatChecked(ctx, seq, in.ChatMid, in.MessageID); err != nil {
					return errResult(err)
				}
				return textResult(map[string]any{"ok": true})
			})
	}

	// Personal is read-only (2026-12-19 decision): the write tools
	// (message_send, line_api_call) are registered for the bot account
	// only, and the send-gate tool (guard_prepare) is gone with them.
	// The personal surface is reads only: server_health, auth_status,
	// profile_get, chats_list, messages_recent, contacts_get.
	if !g.Personal() {
	mcp.AddTool(srv, &mcp.Tool{Name: "message_send", Description: "Send a text message (bot only; the personal account is read-only)."},
		func(ctx context.Context, req *mcp.CallToolRequest, in sendIn) (*mcp.CallToolResult, out, error) {
			canon := canonicalOf(map[string]any{"to": in.To, "text": in.Text})
			if err := g.Check(guard.ClassSend, canon, in.GateToken, in.ApprovalContext); err != nil {
				return errResult(err)
			}
			msg := gen.NewMessage()
			msg.To = in.To
			msg.Text = in.Text
			msg.ContentType = gen.ContentType_NONE
			msg.ToType = midTypeOf(in.To)
			seq := d.Talk.NextReqSeq("talk")
			sent, err := d.Talk.SendMessage(ctx, seq, msg)
			if err != nil {
				return errResult(err)
			}
			g.InvalidateIdentity()
			if sent == nil {
				return textResult(map[string]any{"ok": true})
			}
			return textResult(map[string]any{"ok": true, "message_id": sent.ID})
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "line_api_call", Description: "Generic settings API call (getSettingsAttributes2 / updateSettingsAttributes2), guard-classified by method."},
		func(ctx context.Context, req *mcp.CallToolRequest, in apiCallIn) (*mcp.CallToolResult, out, error) {
			if err := g.CheckMethod(in.Method, in.Args, in.GateToken, in.ApprovalContext); err != nil {
				return errResult(err)
			}
			switch in.Method {
			case "getSettingsAttributes2":
				var a struct {
					AttributesToRetrieve []int32 `json:"attributes_to_retrieve"`
				}
				if len(in.Args) > 0 {
					_ = json.Unmarshal(in.Args, &a)
				}
				args := gen.NewGetSettingsAttributes2Args()
				for _, v := range a.AttributesToRetrieve {
					args.AttributesToRetrieve = append(args.AttributesToRetrieve, gen.SettingsAttributeEx(v))
				}
				res := gen.NewGetSettingsAttributes2Result()
				if err := d.Talk.Call(ctx, talk.SettingsPath, "getSettingsAttributes2", args, res); err != nil {
					return errResult(err)
				}
				return textResult(map[string]any{"settings": res.Success})
			case "updateSettingsAttributes2":
				var a struct {
					Settings           json.RawMessage `json:"settings"`
					AttributesToUpdate []int32         `json:"attributes_to_update"`
				}
				if err := json.Unmarshal(in.Args, &a); err != nil {
					return errResult(fmt.Errorf("bad args: %w", err))
				}
				settings := gen.NewSettings()
				if len(a.Settings) > 0 {
					if err := json.Unmarshal(a.Settings, settings); err != nil {
						return errResult(fmt.Errorf("bad settings: %w", err))
					}
				}
				args := gen.NewUpdateSettingsAttributes2Args()
				args.ReqSeq = d.Talk.NextReqSeq("talk")
				args.Settings = settings
				for _, v := range a.AttributesToUpdate {
					args.AttributesToUpdate = append(args.AttributesToUpdate, gen.SettingsAttributeEx(v))
				}
				res := gen.NewUpdateSettingsAttributes2Result()
				if err := d.Talk.Call(ctx, talk.SettingsPath, "updateSettingsAttributes2", args, res); err != nil {
					return errResult(err)
				}
				return textResult(map[string]any{"ok": true})
			}
			return errResult(fmt.Errorf("method %s is classified but not wired in this build", in.Method))
		})
	}

	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv },
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
}

func canonicalOf(v map[string]any) []byte {
	b, _ := json.Marshal(v)
	return b
}

// canonicalSendArgs rebuilds the canonical argument bytes for a send
// tool from the prepare request, so the gate binds to the same bytes
// the send call will present.
func canonicalSendArgs(tool string, raw json.RawMessage) ([]byte, error) {
	switch tool {
	case "message_send":
		var a struct {
			To   string `json:"to"`
			Text string `json:"text"`
		}
		if err := json.Unmarshal(raw, &a); err != nil {
			return nil, err
		}
		return canonicalOf(map[string]any{"to": a.To, "text": a.Text}), nil
	}
	return nil, fmt.Errorf("guard_prepare: unsupported tool %s", tool)
}

func midTypeOf(mid string) gen.MIDType {
	if mid == "" {
		return gen.MIDType_USER
	}
	switch mid[0] {
	case 'u':
		return gen.MIDType_USER
	case 'c':
		return gen.MIDType_GROUP
	case 'r':
		return gen.MIDType_ROOM
	}
	return gen.MIDType_USER
}
