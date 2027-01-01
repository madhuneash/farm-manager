package password

import (
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestHashAndCheck(t *testing.T) {
	a, err := Hash("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Hash("correct horse")
	if a == b {
		t.Error("the same password gave the same hash twice: the salt isn't random")
	}
	if !strings.HasPrefix(a, "$argon2id$v=19$m=65536,t=3,p=4$") {
		t.Errorf("unexpected form: %s", a[:32])
	}
	if ok, old := Check(a, "correct horse"); !ok || old {
		t.Errorf("right password: ok %v old %v", ok, old)
	}
	if ok, _ := Check(a, "correct horsE"); ok {
		t.Error("a wrong password passed")
	}
	old, _ := bcrypt.GenerateFromPassword([]byte("from before"), bcrypt.MinCost)
	if ok, replace := Check(string(old), "from before"); !ok || !replace {
		t.Errorf("bcrypt: ok %v replace %v", ok, replace)
	}
	if ok, replace := Check(string(old), "wrong"); ok || replace {
		t.Error("a wrong password passed for bcrypt")
	}
	for _, bad := range []string{"", "!", "x", "$argon2id$", "$argon2id$v=19$m=0,t=0,p=0$AAAA$AAAA", "$argon2id$v=19$m=65536,t=3,p=4$$", "$argon2id$v=19$m=99999999,t=3,p=4$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAA"} {
		if ok, _ := Check(bad, ""); ok {
			t.Errorf("%q passed", bad)
		}
	}
}
