package account

import (
	"context"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/madhuneash/farm-manager/internal/db"
)

// A password from before Argon2id still works, and is replaced the first time it is used.
func TestOldPasswordsMoveOver(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	s, ctx := New(conn), context.Background()
	if _, err := s.Register(ctx, "o@example.com", "Owner", "longpassword"); err != nil {
		t.Fatal(err)
	}
	stored := func() (h string) {
		if err := conn.QueryRow(`SELECT password_hash FROM users`).Scan(&h); err != nil {
			t.Fatal(err)
		}
		return h
	}
	if !strings.HasPrefix(stored(), "$argon2id$v=19$m=65536,t=3,p=4$") {
		t.Fatal(stored())
	}
	old, err := bcrypt.GenerateFromPassword([]byte("longpassword"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`UPDATE users SET password_hash=?`, string(old)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Login(ctx, "o@example.com", "wrong-password"); err != ErrBadLogin || stored() != string(old) {
		t.Fatal("a wrong password changes nothing:", err)
	}
	for range 2 {
		if _, _, err := s.Login(ctx, "o@example.com", "longpassword"); err != nil || !strings.HasPrefix(stored(), "$argon2id$") {
			t.Fatal(err, stored())
		}
	}
}

func TestEasyPasswordsAreRefused(t *testing.T) {
	for _, pw := range []string{"12345678", "87654321", "aaaaaaaa", "password", "Password123", "qwerty123", "abcdefgh", "ravikumar1", "ravi2024", "farmmanager"} {
		if !easyPassword(pw, "ravi@example.test", "Ravi Kumar") {
			t.Errorf("%q was taken", pw)
		}
	}
	for _, pw := range []string{"correct horse battery", "mango-tractor-well", "Xk29!pq7", "phone password 1"} {
		if easyPassword(pw, "ravi@example.test", "Ravi Kumar") {
			t.Errorf("%q was refused", pw)
		}
	}
}
