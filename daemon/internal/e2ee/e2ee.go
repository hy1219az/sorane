// Package e2ee ports linejs's Letter Sealing decryption (V1 AES-256-CBC
// and V2 AES-256-GCM with AAD), including the group shared-key unwrap and
// the clamped/unclamped X25519 secret variants.
package e2ee

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"strings"

	"golang.org/x/crypto/curve25519"
	"golang.org/x/crypto/hkdf"

	gen "linedaemon/gen/linedaemon/thrift/line"
	"linedaemon/internal/profile"
	"linedaemon/internal/talk"
)

// KeySource resolves E2EE keys: self keys from profile storage, peer and
// group keys via talk RPCs with profile-storage caching (linejs layout).
type KeySource struct {
	Prof *profile.Profile
	Talk *talk.Client
	SelfMid string
}

type selfKey struct {
	KeyID int32  `json:"keyId"`
	Priv  string `json:"privKey"`
	Pub   string `json:"pubKey"`
}

type groupKey struct {
	Priv  string `json:"privKey"`
	KeyID int32  `json:"keyId"`
}

func (ks *KeySource) selfKeyByID(keyID int32) (*selfKey, error) {
	raw, ok := ks.Prof.StorageString(fmt.Sprintf("e2eeKeys:%d", keyID))
	if !ok {
		return nil, nil
	}
	var k selfKey
	if err := json.Unmarshal([]byte(raw), &k); err != nil {
		return nil, err
	}
	if k.Priv == "" {
		return nil, nil
	}
	return &k, nil
}

func (ks *KeySource) selfKey() (*selfKey, error) {
	raw, ok := ks.Prof.StorageString("e2eeKeys:" + ks.SelfMid)
	if ok {
		var k selfKey
		if err := json.Unmarshal([]byte(raw), &k); err == nil && k.Priv != "" {
			if k.KeyID != 0 {
				if byID, _ := ks.selfKeyByID(k.KeyID); byID != nil {
					return byID, nil
				}
			}
			return &k, nil
		}
	}
	return nil, fmt.Errorf("e2ee: no self key in profile storage")
}

// peerPublicKey returns a user's E2EE public key (raw 32 bytes),
// consulting the profile cache first, then negotiate/getE2EEPublicKey.
func (ks *KeySource) peerPublicKey(ctx context.Context, mid string, keyID int32) ([]byte, error) {
	cacheKey := fmt.Sprintf("e2eePublicKeys:%s:%d", mid, keyID)
	if raw, ok := ks.Prof.StorageString(cacheKey); ok && raw != "" {
		return base64.StdEncoding.DecodeString(raw)
	}
	neg, err := ks.Talk.NegotiateE2EEPublicKey(ctx, mid)
	if err != nil {
		return nil, err
	}
	if neg == nil || neg.PublicKey == nil {
		return nil, fmt.Errorf("e2ee: negotiate returned no key for %s", mid)
	}
	if neg.SpecVersion == -1 {
		return nil, fmt.Errorf("e2ee: %s does not support E2EE", mid)
	}
	pk := neg.PublicKey
	if keyID != 0 && pk.KeyId != keyID {
		// The envelope pins a specific generation; fetch it directly.
		specific, err := ks.Talk.GetE2EEPublicKey(ctx, mid, 2, keyID)
		if err != nil {
			return nil, err
		}
		if specific == nil {
			return nil, fmt.Errorf("e2ee: key %d not found for %s", keyID, mid)
		}
		pk = specific
	}
	ks.Prof.SetStorageString(fmt.Sprintf("e2eePublicKeys:%s:%d", mid, pk.KeyId),
		base64.StdEncoding.EncodeToString(pk.KeyData))
	_ = ks.Prof.Save()
	return pk.KeyData, nil
}

// groupSharedKey resolves (and caches) a group's shared private key for
// one generation.
func (ks *KeySource) groupSharedKey(ctx context.Context, chatMid string, groupKeyID int32) (*groupKey, error) {
	for _, cacheKey := range []string{
		fmt.Sprintf("e2eeGroupKeys:%s:%d", chatMid, groupKeyID),
		fmt.Sprintf("e2eeGroupKeys:%s", chatMid),
	} {
		if raw, ok := ks.Prof.StorageString(cacheKey); ok && raw != "" {
			var gk groupKey
			if err := json.Unmarshal([]byte(raw), &gk); err == nil && gk.KeyID == groupKeyID && gk.Priv != "" {
				return &gk, nil
			}
		}
	}
	var shared *gen.Pb1U3
	var err error
	if groupKeyID != 0 {
		shared, err = ks.Talk.GetE2EEGroupSharedKey(ctx, 2, chatMid, groupKeyID)
		if err != nil {
			shared = nil // fall through to last key, like linejs on NOT_FOUND
		}
	}
	if shared == nil {
		shared, err = ks.Talk.GetLastE2EEGroupSharedKey(ctx, 2, chatMid)
		if err != nil {
			return nil, err
		}
	}
	if shared == nil {
		return nil, fmt.Errorf("e2ee: no group shared key for %s", chatMid)
	}
	return ks.unwrapGroupKey(ctx, chatMid, shared)
}

func (ks *KeySource) unwrapGroupKey(ctx context.Context, chatMid string, shared *gen.Pb1U3) (*groupKey, error) {
	self, err := ks.selfKeyByID(shared.ReceiverKeyId)
	if err != nil || self == nil {
		return nil, fmt.Errorf("e2ee: self key %d for group unwrap not found", shared.ReceiverKeyId)
	}
	selfPriv, err := base64.StdEncoding.DecodeString(self.Priv)
	if err != nil {
		return nil, err
	}
	creatorPub, err := ks.peerPublicKey(ctx, shared.Creator, shared.CreatorKeyId)
	if err != nil {
		return nil, err
	}
	secret := sharedSecret(selfPriv, creatorPub)
	aesKey := sha256Sum(secret, []byte("Key"))
	aesIV := xorHalves(sha256Sum(secret, []byte("IV")))
	enc := []byte(shared.EncryptedSharedKey)
	block, err := aes.NewCipher(aesKey)
	if err != nil {
		return nil, err
	}
	if len(enc) == 0 || len(enc)%aes.BlockSize != 0 {
		return nil, fmt.Errorf("e2ee: bad encrypted shared key length")
	}
	plain := make([]byte, len(enc))
	cipher.NewCBCDecrypter(block, aesIV).CryptBlocks(plain, enc)
	plain, err = pkcs7Unpad(plain)
	if err != nil {
		return nil, err
	}
	gk := &groupKey{Priv: base64.StdEncoding.EncodeToString(plain), KeyID: shared.GroupKeyId}
	blob, _ := json.Marshal(gk)
	ks.Prof.SetStorageString(fmt.Sprintf("e2eeGroupKeys:%s:%d", chatMid, shared.GroupKeyId), string(blob))
	ks.Prof.SetStorageString(fmt.Sprintf("e2eeGroupKeys:%s", chatMid), string(blob))
	_ = ks.Prof.Save()
	return gk, nil
}

// DecryptMessage decrypts a text (NONE) or location message in place,
// mirroring linejs decryptE2EEMessage. Messages without chunks are
// returned unchanged.
func (ks *KeySource) DecryptMessage(ctx context.Context, msg *gen.Message) error {
	if len(msg.Chunks) == 0 {
		return nil
	}
	switch msg.ContentType {
	case gen.ContentType_NONE:
		text, meta, err := ks.decryptText(ctx, msg)
		if err != nil {
			return err
		}
		msg.Text = text
		if msg.ContentMetadata == nil {
			msg.ContentMetadata = map[string]string{}
		}
		for k, v := range meta {
			msg.ContentMetadata[k] = v
		}
	case gen.ContentType_LOCATION:
		loc, err := ks.decryptLocation(ctx, msg)
		if err != nil {
			return err
		}
		msg.Location = loc
	}
	return nil
}

func byte2int(b []byte) int32 {
	var e int32
	for _, c := range b {
		e = 256*e + int32(c)
	}
	return e
}

func (ks *KeySource) keyMaterial(ctx context.Context, msg *gen.Message) (priv, pub []byte, isGroup bool, err error) {
	senderKeyID := byte2int(msg.Chunks[3])
	receiverKeyID := byte2int(msg.Chunks[4])
	isSelf := msg.From == ks.SelfMid
	if msg.ToType == gen.MIDType_USER {
		selfKeyID := receiverKeyID
		if isSelf {
			selfKeyID = senderKeyID
		}
		sk, err := ks.selfKeyByID(selfKeyID)
		if err != nil || sk == nil {
			sk, err = ks.selfKey()
			if err != nil {
				return nil, nil, false, err
			}
		}
		priv, err = base64.StdEncoding.DecodeString(sk.Priv)
		if err != nil {
			return nil, nil, false, err
		}
		peer := msg.From
		peerKeyID := senderKeyID
		if isSelf {
			peer = msg.To
			peerKeyID = receiverKeyID
		}
		pub, err = ks.peerPublicKey(ctx, peer, peerKeyID)
		return priv, pub, false, err
	}
	// group / room
	gk, err := ks.groupSharedKey(ctx, msg.To, receiverKeyID)
	if err != nil {
		return nil, nil, true, err
	}
	priv, err = base64.StdEncoding.DecodeString(gk.Priv)
	if err != nil {
		return nil, nil, true, err
	}
	sk, err := ks.selfKey()
	if err != nil {
		return nil, nil, true, err
	}
	pub, err = base64.StdEncoding.DecodeString(sk.Pub)
	if err != nil {
		return nil, nil, true, err
	}
	if msg.From != ks.SelfMid {
		pub, err = ks.peerPublicKey(ctx, msg.From, senderKeyID)
		if err != nil {
			return nil, nil, true, err
		}
	}
	return priv, pub, true, nil
}

func (ks *KeySource) decryptText(ctx context.Context, msg *gen.Message) (string, map[string]string, error) {
	priv, pub, isGroup, err := ks.keyMaterial(ctx, msg)
	if err != nil {
		return "", nil, err
	}
	version := "2"
	if msg.ContentMetadata != nil {
		if v := msg.ContentMetadata["e2eeVersion"]; v != "" {
			version = v
		}
	}
	var plain map[string]any
	if version == "2" {
		plain, err = decryptV2(msg.To, msg.From, msg.Chunks, priv, pub, 2, int32(gen.ContentType_NONE), isGroup)
	} else {
		plain, err = decryptV1(msg.Chunks, priv, pub, isGroup)
	}
	if err != nil {
		return "", nil, err
	}
	text, _ := plain["text"].(string)
	meta := map[string]string{}
	for k, v := range plain {
		if k == "text" {
			continue
		}
		if s, ok := v.(string); ok {
			meta[k] = s
		} else {
			b, _ := json.Marshal(v)
			meta[k] = string(b)
		}
	}
	return text, meta, nil
}

func (ks *KeySource) decryptLocation(ctx context.Context, msg *gen.Message) (*gen.Location, error) {
	priv, pub, isGroup, err := ks.keyMaterial(ctx, msg)
	if err != nil {
		return nil, err
	}
	version := "2"
	if msg.ContentMetadata != nil {
		if v := msg.ContentMetadata["e2eeVersion"]; v != "" {
			version = v
		}
	}
	var plain map[string]any
	if version == "2" {
		plain, err = decryptV2(msg.To, msg.From, msg.Chunks, priv, pub, 2, int32(gen.ContentType_LOCATION), isGroup)
	} else {
		plain, err = decryptV1(msg.Chunks, priv, pub, isGroup)
	}
	if err != nil {
		return nil, err
	}
	locRaw, ok := plain["location"].(map[string]any)
	if !ok {
		return nil, nil
	}
	loc := gen.NewLocation()
	if s, ok := locRaw["title"].(string); ok {
		loc.Title = s
	}
	if s, ok := locRaw["address"].(string); ok {
		loc.Address = s
	}
	if f, ok := locRaw["latitude"].(float64); ok {
		loc.Latitude = f
	}
	if f, ok := locRaw["longitude"].(float64); ok {
		loc.Longitude = f
	}
	return loc, nil
}

// DecryptDataMessage decrypts an E2EE media (data) message and
// returns the full plaintext map, which for media messages carries
// keyMaterial (base64) and fileName. It mirrors linejs
// decryptE2EEDataMessage: the same key selection as text messages,
// with the message's own content type fed to the V2 derivation.
func (ks *KeySource) DecryptDataMessage(ctx context.Context, msg *gen.Message) (map[string]any, error) {
	if len(msg.Chunks) == 0 {
		return nil, fmt.Errorf("no chunks")
	}
	priv, pub, isGroup, err := ks.keyMaterial(ctx, msg)
	if err != nil {
		return nil, err
	}
	version := "2"
	if msg.ContentMetadata != nil {
		if v := msg.ContentMetadata["e2eeVersion"]; v != "" {
			version = v
		}
	}
	if version == "2" {
		return decryptV2(msg.To, msg.From, msg.Chunks, priv, pub, 2,
			int32(msg.ContentType), isGroup)
	}
	return decryptV1(msg.Chunks, priv, pub, isGroup)
}

// DecryptMediaData decrypts an E2EE media body with the key
// material from DecryptDataMessage (linejs decryptByKeyMaterial):
// HKDF-SHA256 (info "FileEncryption", 76 bytes) splits into an
// AES-256-CTR key, an HMAC key, and the CTR nonce; the last 32
// bytes of the body are the HMAC tag, checked over the whole
// ciphertext and over the per-128KiB chunk digests (video form).
func DecryptMediaData(raw []byte, keyMaterialB64 string) ([]byte, error) {
	km, err := base64.StdEncoding.DecodeString(keyMaterialB64)
	if err != nil {
		return nil, fmt.Errorf("key material: %w", err)
	}
	derived := make([]byte, 76)
	rd := hkdf.New(sha256.New, km, nil, []byte("FileEncryption"))
	if _, err := io.ReadFull(rd, derived); err != nil {
		return nil, err
	}
	encKey, macKey := derived[:32], derived[32:64]
	nonce := append(append([]byte{}, derived[64:76]...), 0, 0, 0, 0)
	if len(raw) < 32 {
		return nil, fmt.Errorf("media body too short: %d", len(raw))
	}
	encData, sign := raw[:len(raw)-32], raw[len(raw)-32:]
	mac := hmac.New(sha256.New, macKey)
	mac.Write(encData)
	if !hmac.Equal(sign, mac.Sum(nil)) {
		mac2 := hmac.New(sha256.New, macKey)
		for at := 0; at < len(encData); at += 128 * 1024 {
			end := at + 128*1024
			if end > len(encData) {
				end = len(encData)
			}
			d := sha256.Sum256(encData[at:end])
			mac2.Write(d[:])
		}
		if !hmac.Equal(sign, mac2.Sum(nil)) {
			return nil, fmt.Errorf("media HMAC verification failed")
		}
	}
	block, err := aes.NewCipher(encKey)
	if err != nil {
		return nil, err
	}
	out := make([]byte, len(encData))
	cipher.NewCTR(block, nonce).XORKeyStream(out, encData)
	return out, nil
}

// --- crypto primitives (ports of linejs base/e2ee) ---

func sha256Sum(parts ...[]byte) []byte {
	h := sha256.New()
	for _, p := range parts {
		h.Write(p)
	}
	return h.Sum(nil)
}

func xorHalves(buf []byte) []byte {
	half := len(buf) / 2
	out := make([]byte, half)
	for i := 0; i < half; i++ {
		out[i] = buf[i] ^ buf[half+i]
	}
	return out
}

func sharedSecret(priv, pub []byte) []byte {
	out, err := curve25519.X25519(priv, pub)
	if err != nil {
		return nil
	}
	return out
}

func isClamped(k []byte) bool {
	return len(k) == 32 && (k[0]&7) == 0 && (k[31]&192) == 64
}

// decryptionSecrets mirrors linejs #decryptionSecrets: for group keys
// created unclamped, the unclamped secret is tried first and the clamped
// one second.
func decryptionSecrets(priv, pub []byte, isGroup bool) [][]byte {
	if !isGroup {
		return [][]byte{sharedSecret(priv, pub)}
	}
	secret := groupSharedSecret(priv, pub)
	if len(priv) == 32 && !isClamped(priv) {
		return [][]byte{secret, sharedSecret(priv, pub)}
	}
	return [][]byte{secret}
}

func groupSharedSecret(priv, pub []byte) []byte {
	if len(priv) == 32 && !isClamped(priv) {
		return x25519Unclamped(priv, pub)
	}
	return sharedSecret(priv, pub)
}

func decryptV1(chunks [][]byte, priv, pub []byte, isGroup bool) (map[string]any, error) {
	salt, message := chunks[0], chunks[1]
	secrets := decryptionSecrets(priv, pub, isGroup)
	var lastErr error
	for _, secret := range secrets {
		out, err := decryptV1WithSecret(salt, message, secret)
		if err == nil {
			return out, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

func decryptV1WithSecret(salt, message, secret []byte) (map[string]any, error) {
	aesKey := sha256Sum(secret, salt, []byte("Key"))
	aesIV := xorHalves(sha256Sum(secret, salt, []byte("IV")))
	block, err := aes.NewCipher(aesKey)
	if err != nil {
		return nil, err
	}
	if len(message) == 0 || len(message)%aes.BlockSize != 0 {
		return nil, fmt.Errorf("e2ee v1: bad ciphertext length")
	}
	plain := make([]byte, len(message))
	cipher.NewCBCDecrypter(block, aesIV).CryptBlocks(plain, message)
	plain, err = pkcs7Unpad(plain)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(plain, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func decryptV2(to, from string, chunks [][]byte, priv, pub []byte, specVersion, contentType int32, isGroup bool) (map[string]any, error) {
	salt, message, sign := chunks[0], chunks[1], chunks[2]
	senderKeyID := byte2int(chunks[3])
	receiverKeyID := byte2int(chunks[4])
	aad := generateAAD(to, from, senderKeyID, receiverKeyID, specVersion, contentType)
	secrets := decryptionSecrets(priv, pub, isGroup)
	var lastErr error
	for _, secret := range secrets {
		out, err := decryptV2WithSecret(salt, message, sign, aad, secret)
		if err == nil {
			return out, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

func decryptV2WithSecret(salt, message, sign, aad, secret []byte) (map[string]any, error) {
	if len(message) <= 16 {
		return nil, fmt.Errorf("e2ee v2: short ciphertext")
	}
	ciphertext := message[:len(message)-16]
	tag := message[len(message)-16:]
	gcmKey := sha256Sum(secret, salt, []byte("Key"))
	block, err := aes.NewCipher(gcmKey)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCMWithNonceSize(block, len(sign))
	if err != nil {
		return nil, err
	}
	sealed := append(append([]byte{}, ciphertext...), tag...)
	plain, err := gcm.Open(nil, sign, sealed, aad)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(plain, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func generateAAD(a, b string, c, d, e, f int32) []byte {
	var out []byte
	out = append(out, a...)
	out = append(out, b...)
	for _, v := range []int32{c, d, e, f} {
		var buf [4]byte
		binary.BigEndian.PutUint32(buf[:], uint32(v))
		out = append(out, buf[:]...)
	}
	return out
}

func pkcs7Unpad(b []byte) ([]byte, error) {
	if len(b) == 0 {
		return nil, fmt.Errorf("pkcs7: empty")
	}
	n := int(b[len(b)-1])
	if n == 0 || n > aes.BlockSize || n > len(b) {
		return nil, fmt.Errorf("pkcs7: bad padding")
	}
	for i := len(b) - n; i < len(b); i++ {
		if int(b[i]) != n {
			return nil, fmt.Errorf("pkcs7: bad padding bytes")
		}
	}
	return b[:len(b)-n], nil
}

// x25519Unclamped ports linejs's big-int Montgomery ladder (no clamping).
func x25519Unclamped(priv, pub []byte) []byte {
	p := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 255), big.NewInt(19))
	mod := func(n *big.Int) *big.Int {
		r := new(big.Int).Mod(n, p)
		if r.Sign() < 0 {
			r.Add(r, p)
		}
		return r
	}
	leToBig := func(b []byte) *big.Int {
		n := big.NewInt(0)
		for i := len(b) - 1; i >= 0; i-- {
			n.Lsh(n, 8)
			n.Or(n, big.NewInt(int64(b[i])))
		}
		return n
	}
	k := leToBig(priv)
	u := leToBig(pub)
	mask255 := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 255), big.NewInt(1))
	u.And(u, mask255)
	x1 := mod(new(big.Int).Set(u))
	x2 := big.NewInt(1)
	z2 := big.NewInt(0)
	x3 := new(big.Int).Set(x1)
	z3 := big.NewInt(1)
	swap := big.NewInt(0)
	mul := func(a, b *big.Int) *big.Int { return mod(new(big.Int).Mul(a, b)) }
	add := func(a, b *big.Int) *big.Int { return mod(new(big.Int).Add(a, b)) }
	sub := func(a, b *big.Int) *big.Int { return mod(new(big.Int).Sub(a, b)) }
	sq := func(a *big.Int) *big.Int { return mul(a, a) }
	for t := 255; t >= 0; t-- {
		bit := new(big.Int).Rsh(k, uint(t))
		bit.And(bit, big.NewInt(1))
		swap.Xor(swap, bit)
		if swap.Sign() != 0 {
			x2, x3 = x3, x2
			z2, z3 = z3, z2
		}
		swap.Set(bit)
		a := add(x2, z2)
		aa := sq(a)
		b := sub(x2, z2)
		bb := sq(b)
		e := sub(aa, bb)
		c := add(x3, z3)
		d := sub(x3, z3)
		da := mul(d, a)
		cb := mul(c, b)
		x3 = sq(add(da, cb))
		z3 = mul(x1, sq(sub(da, cb)))
		x2 = mul(aa, bb)
		z2 = mul(e, add(aa, mul(big.NewInt(121665), e)))
	}
	if swap.Sign() != 0 {
		x2, x3 = x3, x2
		z2, z3 = z3, z2
	}
	exp := new(big.Int).Sub(p, big.NewInt(2))
	inv := new(big.Int).Exp(z2, exp, p)
	x := mul(x2, inv)
	out := make([]byte, 32)
	tmp := new(big.Int).Set(x)
	for i := 0; i < 32; i++ {
		out[i] = byte(new(big.Int).And(tmp, big.NewInt(0xff)).Int64())
		tmp.Rsh(tmp, 8)
	}
	return out
}

var _ = strings.TrimSpace
