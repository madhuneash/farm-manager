// Package vault encrypts what the shop knows about its customers.
//
// One master key, kept outside the database (keyfile.go), protects a separate data key for each customer. Their name,
// phone, email and addresses are encrypted with that data key, so destroying it makes every copy of them unreadable.
// Each value is AES-256-GCM with a random nonce, tied to the table, row and column it belongs to: it can't be read or
// changed unnoticed, nor moved to another place. Emails are found again by a keyed fingerprint (HMAC-SHA-256).
package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
)

// ErrDamaged means a value was changed, moved, or encrypted with another key.
var ErrDamaged = errors.New("these details could not be decrypted")

const prefix = "v1:" // says how a value is encrypted, so a later version can do it another way

// Key encrypts one customer's details.
type Key struct{ raw [32]byte }

// Vault holds the master key.
type Vault struct {
	master               [32]byte
	wrap, index, archive Key
}

// FromMaster makes a vault of a 32-byte master key.
func FromMaster(master []byte) (*Vault, error) {
	if len(master) != 32 {
		return nil, errors.New("the master key must be 32 bytes")
	}
	v := &Vault{}
	copy(v.master[:], master)
	for what, k := range map[string]*Key{"wrap data keys": &v.wrap, "find emails": &v.index, "archive": &v.archive} {
		b, err := hkdf.Key(sha256.New, master, nil, "farm-manager shop: "+what, 32)
		if err != nil {
			return nil, err
		}
		copy(k.raw[:], b)
	}
	return v, nil
}

// New makes a vault with a new random master key.
func New() (*Vault, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return nil, err
	}
	return FromMaster(b[:])
}

// ID tells master keys apart without giving anything away about them.
func (v *Vault) ID() string {
	m := hmac.New(sha256.New, v.master[:])
	m.Write([]byte("farm-manager shop: key id"))
	return hex.EncodeToString(m.Sum(nil)[:8])
}

func (k Key) aead() (cipher.AEAD, error) {
	b, err := aes.NewCipher(k.raw[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(b)
}

// Seal encrypts text for one place, such as "shop_orders|<id>|name". Nothing stays nothing.
func (k Key) Seal(place, text string) (string, error) {
	if text == "" {
		return "", nil
	}
	a, err := k.aead()
	if err != nil {
		return "", err
	}
	nonce := make([]byte, a.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return prefix + base64.RawStdEncoding.EncodeToString(a.Seal(nonce, nonce, []byte(text), []byte(place))), nil
}

// Open decrypts what Seal made for the same place.
func (k Key) Open(place, sealed string) (string, error) {
	if sealed == "" {
		return "", nil
	}
	raw, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(sealed, prefix))
	a, err2 := k.aead()
	if err != nil || err2 != nil || !strings.HasPrefix(sealed, prefix) || len(raw) < a.NonceSize() {
		return "", ErrDamaged
	}
	text, err := a.Open(nil, raw[:a.NonceSize()], raw[a.NonceSize():], []byte(place))
	if err != nil {
		return "", ErrDamaged
	}
	return string(text), nil
}

// NewKey makes a data key for an owner, and the wrapped form to store.
func (v *Vault) NewKey(owner string) (Key, string, error) {
	var k Key
	if _, err := rand.Read(k.raw[:]); err != nil {
		return k, "", err
	}
	w, err := v.wrap.Seal("data key|"+owner, string(k.raw[:]))
	return k, w, err
}

// Unwrap opens a stored data key.
func (v *Vault) Unwrap(owner, wrapped string) (Key, error) {
	var k Key
	raw, err := v.wrap.Open("data key|"+owner, wrapped)
	if err != nil || len(raw) != len(k.raw) {
		return k, ErrDamaged
	}
	copy(k.raw[:], raw)
	return k, nil
}

// Archive is the key of the archive files.
func (v *Vault) Archive() Key { return v.archive }

// Find is the fingerprint an email is looked up by within one farm. Without the master key it can't be made or guessed.
func (v *Vault) Find(farmID, email string) string {
	if email == "" {
		return ""
	}
	m := hmac.New(sha256.New, v.index.raw[:])
	m.Write([]byte(farmID + "|" + strings.ToLower(email)))
	return hex.EncodeToString(m.Sum(nil))
}

var b32 = base32.NewEncoding("ABCDEFGHJKLMNPQRSTUVWXYZ23456789").WithPadding(base32.NoPadding) // no I, O, 0 or 1 to mix up

func sum(b []byte) []byte { s := sha256.Sum256(append([]byte("recovery key"), b...)); return s[:3] }

// RecoveryKey writes the master key so that a person can keep it on paper: 14 groups of four.
func (v *Vault) RecoveryKey() string {
	s := b32.EncodeToString(append(append([]byte{}, v.master[:]...), sum(v.master[:])...))
	var g []string
	for ; len(s) > 4; s = s[4:] {
		g = append(g, s[:4])
	}
	return strings.Join(append(g, s), "-")
}

// FromRecovery reads a recovery key, however it was spaced. Its last letters catch a typing mistake.
func FromRecovery(text string) (*Vault, error) {
	wrong := errors.New("this isn't a complete recovery key: check every letter")
	raw, err := b32.DecodeString(strings.Map(func(r rune) rune {
		if r == '-' || r == ' ' || r == '\n' || r == '\r' || r == '\t' {
			return -1
		}
		return r
	}, strings.ToUpper(text)))
	if err != nil || len(raw) != 35 || !hmac.Equal(raw[32:], sum(raw[:32])) {
		return nil, wrong
	}
	return FromMaster(raw[:32])
}
