// Package guard implements the account guard of design §6 at the MCP
// dispatch point: operation classification held as data, fail-closed
// identity checks, the personal account's unconditional read-mark
// refusal, and the one-time send gate.
package guard

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"
)

// Class is the effective-operation classification (§6.0).
type Class int

const (
	ClassRead Class = iota
	ClassStateChange
	ClassProfile
	ClassSend
	ClassReadMark
)

func (c Class) String() string {
	switch c {
	case ClassRead:
		return "read"
	case ClassStateChange:
		return "state_change"
	case ClassProfile:
		return "profile"
	case ClassSend:
		return "send"
	case ClassReadMark:
		return "read_mark"
	}
	return "unknown"
}

// MethodClass classifies line_api_call methods by effective operation.
// Adding an operation is a one-line table addition (§6.0).
var MethodClass = map[string]Class{
	// reads
	"getProfile": ClassRead, "noop": ClassRead,
	"getContactsV3": ClassRead, "getChats": ClassRead,
	"getAllChatMids": ClassRead, "getMessageBoxes": ClassRead,
	"getRecentMessagesV2": ClassRead, "getPreviousMessagesV2WithRequest": ClassRead,
	"fetchOperations": ClassRead, "sync": ClassRead,
	"getE2EEPublicKey": ClassRead, "negotiateE2EEPublicKey": ClassRead,
	"getE2EEGroupSharedKey": ClassRead, "getLastE2EEGroupSharedKey": ClassRead,
	"getLastE2EEPublicKeys": ClassRead, "getFriendRequests": ClassRead,
	"getRecentFriendRequests": ClassRead, "getBlockedContactIds": ClassRead,
	"getUserFriendIds": ClassRead, "getContactCalendarEvents": ClassRead,
	"getChatRoomBGMs": ClassRead, "getSettingsAttributes2": ClassRead,
	// state changes
	"updateSettingsAttributes2": ClassStateChange,
	"acceptChatInvitation":      ClassStateChange,
	"acceptChatInvitationByTicket": ClassStateChange,
	"rejectChatInvitation":         ClassStateChange,
	"deleteSelfFromChat":           ClassStateChange,
	"blockContact":                 ClassStateChange,
	"unblockContact":               ClassStateChange,
	"addFriendByMid":               ClassStateChange,
	"findAndAddContactsByUserid":   ClassStateChange,
	"findAndAddContactsByPhone":    ClassStateChange,
	"createChatRoomAnnouncement":   ClassStateChange,
	"react":                        ClassStateChange,
	"cancelReaction":               ClassStateChange,
	// profile
	"updateProfileAttributes": ClassProfile,
	// send
	"sendMessage": ClassSend,
	// read-mark
	"sendChatChecked": ClassReadMark,
}

// ToolClass classifies the daemon's own MCP tools.
var ToolClass = map[string]Class{
	"auth_status":          ClassRead,
	"profile_get":          ClassRead,
	"chats_list":           ClassRead,
	"chat_get":             ClassRead,
	"messages_recent":      ClassRead,
	"messages_previous":    ClassRead,
	"contacts_get":         ClassRead,
	"friend_requests_list": ClassRead,
	"settings_get":         ClassRead,
	"settings_update":      ClassStateChange,
	"profile_update":       ClassProfile,
	"message_send":         ClassSend,
	"message_reply":        ClassSend,
	"chat_mark_read":       ClassReadMark,
	"chat_accept_invitation": ClassStateChange,
	"chat_leave":             ClassStateChange,
	"contacts_add_by_id":     ClassStateChange,
	"contacts_add_by_phone":  ClassStateChange,
	"contacts_block":         ClassStateChange,
	"contacts_unblock":       ClassStateChange,
	"message_react":          ClassStateChange,
	"message_unreact":        ClassStateChange,
	"guard_prepare":          ClassRead,
	"line_api_call":          ClassStateChange, // refined per-method at dispatch
}

// IdentityResolver resolves the live account mid (cached by Guard).
type IdentityResolver func() (string, error)

// Guard enforces §6 at dispatch.
type Guard struct {
	Kind        string // "bot" | "personal" (absent = personal)
	ExpectedMid string
	Resolve     IdentityResolver

	mu       sync.Mutex
	cachedMid string
	cachedAt  time.Time
	gates     map[string]gateEntry
}

type gateEntry struct {
	argsHash string
	expires  time.Time
}

// New builds a guard. Empty kind means personal (the stricter side).
func New(kind, expectedMid string, resolve IdentityResolver) *Guard {
	if kind == "" {
		kind = "personal"
	}
	return &Guard{Kind: kind, ExpectedMid: expectedMid, Resolve: resolve, gates: map[string]gateEntry{}}
}

// Personal reports whether this is the personal (strict) instance.
func (g *Guard) Personal() bool { return g.Kind != "bot" }

// InvalidateIdentity drops the cached mid (§6.1 invalidation triggers).
func (g *Guard) InvalidateIdentity() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.cachedMid = ""
	g.cachedAt = time.Time{}
}

func (g *Guard) identity() (string, error) {
	g.mu.Lock()
	if g.cachedMid != "" && time.Since(g.cachedAt) < 300*time.Second {
		mid := g.cachedMid
		g.mu.Unlock()
		return mid, nil
	}
	g.mu.Unlock()
	if g.Resolve == nil {
		return "", errors.New("identity resolver not configured")
	}
	mid, err := g.Resolve()
	if err != nil {
		return "", err
	}
	g.mu.Lock()
	g.cachedMid = mid
	g.cachedAt = time.Now()
	g.mu.Unlock()
	return mid, nil
}

func (g *Guard) checkIdentity() error {
	if g.ExpectedMid == "" {
		return errors.New("guard: expected_mid is not configured")
	}
	mid, err := g.identity()
	if err != nil {
		return fmt.Errorf("guard: identity resolution failed: %w", err)
	}
	if mid != g.ExpectedMid {
		return fmt.Errorf("guard: identity mismatch (live account is not the expected one)")
	}
	return nil
}

// Prepare issues a one-time gate token bound to the hash of the exact
// send arguments (personal send gate, §6.2). 180s TTL, in-memory only.
func (g *Guard) Prepare(argsCanonical []byte) (string, error) {
	var raw [24]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	tok := hex.EncodeToString(raw[:])
	sum := sha256.Sum256(argsCanonical)
	g.mu.Lock()
	defer g.mu.Unlock()
	g.gates[tok] = gateEntry{argsHash: hex.EncodeToString(sum[:]), expires: time.Now().Add(180 * time.Second)}
	return tok, nil
}

func (g *Guard) consumeGate(tok string, argsCanonical []byte) error {
	sum := sha256.Sum256(argsCanonical)
	g.mu.Lock()
	defer g.mu.Unlock()
	entry, ok := g.gates[tok]
	if !ok {
		return errors.New("guard: gate token not found (prepare first)")
	}
	delete(g.gates, tok) // one-time: consumed either way
	if time.Now().After(entry.expires) {
		return errors.New("guard: gate token expired")
	}
	if entry.argsHash != hex.EncodeToString(sum[:]) {
		return errors.New("guard: gate token does not match the send arguments")
	}
	return nil
}

// Check applies the guard for one dispatch.
//   - argsCanonical: canonical bytes of the effective arguments (gate hash)
//   - gateToken / approvalContext: send-gate inputs (personal sends)
func (g *Guard) Check(class Class, argsCanonical []byte, gateToken, approvalContext string) error {
	// Read-mark: refused unconditionally for personal before anything
	// else (§6.0/§6.2). For bot it executes normally.
	if class == ClassReadMark {
		if g.Personal() {
			return errors.New("guard: read-marking is refused for the personal account")
		}
		return nil
	}
	if class == ClassRead {
		return nil
	}
	// Personal is read-only (2026-12-19 decision): every write class
	// (state-change / profile / send) is refused outright, before the
	// identity check, so no dispatch path can reach a write for the
	// personal account.
	if g.Personal() {
		return errors.New("guard: personal account is read-only; write operations are refused")
	}
	// State-change / profile / send: identity check (fail-closed).
	if err := g.checkIdentity(); err != nil {
		return err
	}
	if class == ClassSend && g.Personal() {
		if approvalContext == "" {
			return errors.New("guard: approval_context is required for sends")
		}
		if gateToken == "" {
			return errors.New("guard: gate token is required for sends (call guard_prepare)")
		}
		if err := g.consumeGate(gateToken, argsCanonical); err != nil {
			return err
		}
	}
	return nil
}

// CheckMethod classifies a line_api_call method and checks it (§6.0:
// unregistered methods are refused for personal, treated as
// state-change for bot).
func (g *Guard) CheckMethod(method string, argsCanonical []byte, gateToken, approvalContext string) error {
	class, ok := MethodClass[method]
	if !ok {
		if g.Personal() {
			return fmt.Errorf("guard: method %s is not registered in the classification table", method)
		}
		class = ClassStateChange
	}
	return g.Check(class, argsCanonical, gateToken, approvalContext)
}
