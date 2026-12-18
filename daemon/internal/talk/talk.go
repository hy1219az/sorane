// Package talk provides typed TalkService (and related service) RPCs
// over a session, with TalkException extraction and one refresh retry.
package talk

import (
	"context"
	"reflect"
	"sync"

	"github.com/apache/thrift/lib/go/thrift"

	gen "linedaemon/gen/linedaemon/thrift/line"
	"linedaemon/internal/session"
)

const TalkPath = "/S4"
const SyncPath = "/SYNC4"
const RelationPath = "/RE4"
const SettingsPath = "/US4"

// Client wraps a session with typed calls.
type Client struct {
	Sess *session.Session

	seqMu sync.Mutex

	// S6: per-method RPC counters (design §7.6 — the read-class
	// counts, sendChatChecked above all, are the mechanical
	// evidence for the personal account's no-read guard).
	rpcMu     sync.Mutex
	rpcCounts map[string]int64
}

// RPCCounts returns a snapshot of the per-method RPC counts.
func (c *Client) RPCCounts() map[string]int64 {
	c.rpcMu.Lock()
	defer c.rpcMu.Unlock()
	out := make(map[string]int64, len(c.rpcCounts))
	for k, v := range c.rpcCounts {
		out[k] = v
	}
	return out
}

func (c *Client) countRPC(method string) {
	c.rpcMu.Lock()
	defer c.rpcMu.Unlock()
	if c.rpcCounts == nil {
		c.rpcCounts = map[string]int64{}
	}
	c.rpcCounts[method]++
}

// NextReqSeq returns the current per-service request sequence and
// advances it in profile storage (linejs getReqseq semantics).
func (c *Client) NextReqSeq(name string) int32 {
	c.seqMu.Lock()
	defer c.seqMu.Unlock()
	prof := c.Sess.Profile()
	m := prof.ReqSeq()
	cur := m[name]
	m[name] = cur + 1
	prof.SetReqSeq(m)
	_ = prof.Save()
	return int32(cur)
}

func New(sess *session.Session) *Client { return &Client{Sess: sess} }

// extractTalkException finds a non-nil *TalkException field in a result.
func extractTalkException(result thrift.TStruct) *gen.TalkException {
	rv := reflect.ValueOf(result)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return nil
	}
	st := rv.Elem()
	for i := 0; i < st.NumField(); i++ {
		f := st.Field(i)
		if f.Type() == reflect.TypeOf(&gen.TalkException{}) && !f.IsNil() {
			return f.Interface().(*gen.TalkException)
		}
	}
	return nil
}

// Call runs one RPC and converts a TalkException into an error,
// refreshing the token once when the server demands it.
func (c *Client) Call(ctx context.Context, path, method string, args, result thrift.TStruct) error {
	c.countRPC(method)
	if err := c.Sess.Call(ctx, path, method, args, result); err != nil {
		return err
	}
	exc := extractTalkException(result)
	if exc == nil {
		return nil
	}
	refreshed, err := c.Sess.HandlePossibleRefresh(ctx, exc)
	if err != nil {
		return err
	}
	if refreshed {
		if err := c.Sess.Call(ctx, path, method, args, result); err != nil {
			return err
		}
		if exc2 := extractTalkException(result); exc2 != nil {
			return &session.ErrException{Code: exc2.Code.String(), Reason: exc2.Reason}
		}
		return nil
	}
	return &session.ErrException{Code: exc.Code.String(), Reason: exc.Reason}
}

// GetProfile returns the account's own profile.
func (c *Client) GetProfile(ctx context.Context) (*gen.Profile, error) {
	res := gen.NewGetProfileResult()
	if err := c.Call(ctx, TalkPath, "getProfile", gen.NewGetProfileArgs(), res); err != nil {
		return nil, err
	}
	return res.Success, nil
}

// Noop is the token-liveness probe the pusher uses.
func (c *Client) Noop(ctx context.Context) error {
	res := gen.NewNoopResult()
	return c.Call(ctx, TalkPath, "noop", gen.NewNoopArgs(), res)
}

// GetContactsV3 resolves contacts for the given mids.
func (c *Client) GetContactsV3(ctx context.Context, mids []string) (*gen.GetContactsV3Response, error) {
	args := gen.NewGetContactsV3Args()
	args.Request = gen.NewGetContactsV3Request()
	for _, m := range mids {
		t := gen.NewGetContactV3Target()
		t.TargetUserMid = m
		args.Request.TargetUsers = append(args.Request.TargetUsers, t)
	}
	res := gen.NewGetContactsV3Result()
	if err := c.Call(ctx, TalkPath, "getContactsV3", args, res); err != nil {
		return nil, err
	}
	if res.Te != nil {
		return nil, &session.ErrException{Code: res.Te.Code.String(), Reason: res.Te.Reason}
	}
	return res.Success, nil
}

// GetChats fetches chat structures.
func (c *Client) GetChats(ctx context.Context, chatMids []string, withMembers, withInvitees bool) (*gen.GetChatsResponse, error) {
	args := gen.NewGetChatsArgs()
	args.Request = gen.NewGetChatsRequest()
	args.Request.ChatMids = chatMids
	args.Request.WithMembers = withMembers
	args.Request.WithInvitees = withInvitees
	res := gen.NewGetChatsResult()
	if err := c.Call(ctx, TalkPath, "getChats", args, res); err != nil {
		return nil, err
	}
	return res.Success, nil
}

// GetAllChatMids lists the account's chat mids.
func (c *Client) GetAllChatMids(ctx context.Context, member, invited bool) (*gen.GetAllChatMidsResponse, error) {
	args := gen.NewGetAllChatMidsArgs()
	args.Request = gen.NewGetAllChatMidsRequest()
	args.Request.WithMemberChats = member
	args.Request.WithInvitedChats = invited
	res := gen.NewGetAllChatMidsResult()
	if err := c.Call(ctx, TalkPath, "getAllChatMids", args, res); err != nil {
		return nil, err
	}
	return res.Success, nil
}

// GetMessageBoxes lists message boxes (chat list with last messages).
func (c *Client) GetMessageBoxes(ctx context.Context, req *gen.MessageBoxListRequest) (*gen.MessageBoxList, error) {
	args := gen.NewGetMessageBoxesArgs()
	args.MessageBoxListRequest = req
	res := gen.NewGetMessageBoxesResult()
	if err := c.Call(ctx, TalkPath, "getMessageBoxes", args, res); err != nil {
		return nil, err
	}
	return res.Success, nil
}

// GetRecentMessagesV2 fetches the newest messages of a message box.
func (c *Client) GetRecentMessagesV2(ctx context.Context, messageBoxID string, count int32) ([]*gen.Message, error) {
	args := gen.NewGetRecentMessagesV2Args()
	args.MessageBoxId = messageBoxID
	args.MessagesCount = count
	res := gen.NewGetRecentMessagesV2Result()
	if err := c.Call(ctx, TalkPath, "getRecentMessagesV2", args, res); err != nil {
		return nil, err
	}
	return res.Success, nil
}

// GetPreviousMessagesV2 fetches messages older than endMessageId.
func (c *Client) GetPreviousMessagesV2(ctx context.Context, req *gen.GetPreviousMessagesV2Request) ([]*gen.Message, error) {
	args := gen.NewGetPreviousMessagesV2WithRequestArgs()
	args.Request = req
	res := gen.NewGetPreviousMessagesV2WithRequestResult()
	if err := c.Call(ctx, TalkPath, "getPreviousMessagesV2WithRequest", args, res); err != nil {
		return nil, err
	}
	return res.Success, nil
}

// FetchOperations is the polling complement (revision-driven).
func (c *Client) FetchOperations(ctx context.Context, deviceID string, offsetFrom int64) (*gen.FetchOperationsResponse, error) {
	args := gen.NewFetchOperationsArgs()
	args.Request = gen.NewFetchOperationsRequest()
	args.Request.DeviceId = deviceID
	args.Request.OffsetFrom = offsetFrom
	res := gen.NewFetchOperationsResult()
	if err := c.Call(ctx, TalkPath, "fetchOperations", args, res); err != nil {
		return nil, err
	}
	return res.Success, nil
}

// Sync performs the sync RPC (same request the legy sign-on carries).
func (c *Client) Sync(ctx context.Context, req *gen.SyncRequest) (*gen.Pb1X7, error) {
	args := gen.NewSyncArgs()
	args.Request = req
	res := gen.NewSyncResult()
	path := SyncPath
	if err := c.Call(ctx, path, "sync", args, res); err != nil {
		return nil, err
	}
	return res.Success, nil
}

// GetE2EEPublicKey fetches a user's E2EE public key by key id.
func (c *Client) GetE2EEPublicKey(ctx context.Context, mid string, keyVersion, keyID int32) (*gen.Pb1C13097n4, error) {
	args := gen.NewGetE2EEPublicKeyArgs()
	args.Mid = mid
	args.KeyVersion = keyVersion
	args.KeyId = keyID
	res := gen.NewGetE2EEPublicKeyResult()
	if err := c.Call(ctx, TalkPath, "getE2EEPublicKey", args, res); err != nil {
		return nil, err
	}
	return res.Success, nil
}

// NegotiateE2EEPublicKey negotiates a user's current E2EE public key.
func (c *Client) NegotiateE2EEPublicKey(ctx context.Context, mid string) (*gen.E2EENegotiationResult, error) {
	args := gen.NewNegotiateE2EEPublicKeyArgs()
	args.Mid = mid
	res := gen.NewNegotiateE2EEPublicKeyResult()
	if err := c.Call(ctx, TalkPath, "negotiateE2EEPublicKey", args, res); err != nil {
		return nil, err
	}
	return res.Success, nil
}

// GetE2EEGroupSharedKey fetches one generation of a group's shared key.
func (c *Client) GetE2EEGroupSharedKey(ctx context.Context, keyVersion int32, chatMid string, groupKeyID int32) (*gen.Pb1U3, error) {
	args := gen.NewGetE2EEGroupSharedKeyArgs()
	args.KeyVersion = keyVersion
	args.ChatMid = chatMid
	args.GroupKeyId = groupKeyID
	res := gen.NewGetE2EEGroupSharedKeyResult()
	if err := c.Call(ctx, TalkPath, "getE2EEGroupSharedKey", args, res); err != nil {
		return nil, err
	}
	return res.Success, nil
}

// GetLastE2EEGroupSharedKey fetches the current group shared key.
func (c *Client) GetLastE2EEGroupSharedKey(ctx context.Context, keyVersion int32, chatMid string) (*gen.Pb1U3, error) {
	args := gen.NewGetLastE2EEGroupSharedKeyArgs()
	args.KeyVersion = keyVersion
	args.ChatMid = chatMid
	res := gen.NewGetLastE2EEGroupSharedKeyResult()
	if err := c.Call(ctx, TalkPath, "getLastE2EEGroupSharedKey", args, res); err != nil {
		return nil, err
	}
	return res.Success, nil
}

// GetLastE2EEPublicKeys fetches every member's current key in a chat.
func (c *Client) GetLastE2EEPublicKeys(ctx context.Context, chatMid string) (map[string]*gen.Pb1C13097n4, error) {
	args := gen.NewGetLastE2EEPublicKeysArgs()
	args.ChatMid = chatMid
	res := gen.NewGetLastE2EEPublicKeysResult()
	if err := c.Call(ctx, TalkPath, "getLastE2EEPublicKeys", args, res); err != nil {
		return nil, err
	}
	return res.Success, nil
}

// SendChatChecked marks a chat as read up to a message. Guard-gated:
// never exposed for the personal account.
func (c *Client) SendChatChecked(ctx context.Context, seq int32, chatMid, lastMessageID string) error {
	args := gen.NewSendChatCheckedArgs()
	args.Seq = seq
	args.ChatMid = chatMid
	args.LastMessageId = lastMessageID
	res := gen.NewSendChatCheckedResult()
	return c.Call(ctx, TalkPath, "sendChatChecked", args, res)
}

// SendMessage sends a message (guard-gated at the MCP layer).
func (c *Client) SendMessage(ctx context.Context, seq int32, msg *gen.Message) (*gen.Message, error) {
	args := gen.NewSendMessageArgs()
	args.Seq = seq
	args.Message = msg
	res := gen.NewSendMessageResult()
	if err := c.Call(ctx, TalkPath, "sendMessage", args, res); err != nil {
		return nil, err
	}
	return res.Success, nil
}

// FindAndAddContactsByUserid is the W10 candidate for contacts add by id.
func (c *Client) FindAndAddContactsByUserid(ctx context.Context, reqSeq int32, searchID, reference string) (map[string]*gen.Contact, error) {
	args := gen.NewFindAndAddContactsByUseridArgs()
	args.ReqSeq = reqSeq
	args.SearchId = searchID
	args.Reference = reference
	res := gen.NewFindAndAddContactsByUseridResult()
	if err := c.Call(ctx, TalkPath, "findAndAddContactsByUserid", args, res); err != nil {
		return nil, err
	}
	return res.Success, nil
}

// FindAndAddContactsByPhone is the W10 candidate for contacts add by phone.
func (c *Client) FindAndAddContactsByPhone(ctx context.Context, reqSeq int32, phones []string, reference string) (map[string]*gen.Contact, error) {
	args := gen.NewFindAndAddContactsByPhoneArgs()
	args.ReqSeq = reqSeq
	args.Phones = phones
	args.Reference = reference
	res := gen.NewFindAndAddContactsByPhoneResult()
	if err := c.Call(ctx, TalkPath, "findAndAddContactsByPhone", args, res); err != nil {
		return nil, err
	}
	return res.Success, nil
}
