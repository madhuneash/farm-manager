// Package password hashes passwords so that they can be checked but never read back.
//
// New ones use Argon2id, which needs a lot of memory for every guess. Ones made by older versions used bcrypt:
// they still work, and are replaced the next time their owner signs in.
package password

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/bcrypt"
)

// The second recommended set of RFC 9106: 64 MiB, three passes, four lanes.
const (
	memory  = 64 * 1024 // KiB
	passes  = 3
	lanes   = 4
	saltLen = 16
	tagLen  = 32
)

// Each hash takes 64 MiB, so only two run at once: many people signing in together can't use up the memory.
var turn = make(chan struct{}, 2)

var b64 = base64.RawStdEncoding

func tag(pw string, salt []byte, t, m uint32, p uint8, n uint32) []byte {
	turn <- struct{}{}
	defer func() { <-turn }()
	return argon2.IDKey([]byte(pw), salt, t, m, p, n)
}

// Hash returns what to store for a password.
func Hash(pw string) (string, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, memory, passes, lanes, b64.EncodeToString(salt), b64.EncodeToString(tag(pw, salt, passes, memory, lanes, tagLen))), nil
}

// Check says whether pw is the password stored. old means the stored hash should be replaced by a new one.
func Check(stored, pw string) (ok, old bool) {
	if strings.HasPrefix(stored, "$2") {
		ok = bcrypt.CompareHashAndPassword([]byte(stored), []byte(pw)) == nil
		return ok, ok
	}
	f := strings.Split(stored, "$")
	if len(f) != 6 || f[1] != "argon2id" || f[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return false, false
	}
	var m, t uint32
	var p uint8
	if _, err := fmt.Sscanf(f[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil || m == 0 || m > 1<<20 || t == 0 || t > 100 || p == 0 {
		return false, false
	}
	salt, err1 := b64.DecodeString(f[4])
	want, err2 := b64.DecodeString(f[5])
	if err1 != nil || err2 != nil || len(salt) < 8 || len(want) < 16 || len(want) > 64 {
		return false, false
	}
	ok = subtle.ConstantTimeCompare(tag(pw, salt, t, m, p, uint32(len(want))), want) == 1
	return ok, ok && (m != memory || t != passes || p != lanes || len(want) != tagLen)
}

// Pretend takes as long as a real check, so the time of an answer doesn't tell which emails have an account.
func Pretend(pw string) { tag(pw, make([]byte, saltLen), passes, memory, lanes, tagLen) }
