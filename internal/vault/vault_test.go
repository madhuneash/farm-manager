package vault

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newVault(t *testing.T) *Vault {
	t.Helper()
	v, err := New()
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestSeal(t *testing.T) {
	v := newVault(t)
	k, wrapped, err := v.NewKey("c1")
	if err != nil {
		t.Fatal(err)
	}
	a, _ := k.Seal("shop_customers|c1|phone", "98400 00001")
	b, _ := k.Seal("shop_customers|c1|phone", "98400 00001")
	if a == b || strings.Contains(a, "98400") {
		t.Error("the same text must never look the same twice, nor be readable")
	}
	if got, err := k.Open("shop_customers|c1|phone", a); err != nil || got != "98400 00001" {
		t.Errorf("%q %v", got, err)
	}
	if _, err := k.Open("shop_customers|c2|phone", a); !errors.Is(err, ErrDamaged) {
		t.Error("a value moved to another row was accepted")
	}
	if _, err := k.Open("shop_customers|c1|phone", a[:len(a)-2]+"AA"); !errors.Is(err, ErrDamaged) {
		t.Error("a changed value was accepted")
	}
	if _, err := k.Open("shop_customers|c1|phone", "98400 00001"); !errors.Is(err, ErrDamaged) {
		t.Error("plain text was accepted as encrypted")
	}
	if e, err := k.Seal("x", ""); e != "" || err != nil {
		t.Error("nothing should stay nothing")
	}
	back, err := v.Unwrap("c1", wrapped)
	if err != nil || back != k {
		t.Error("the data key didn't come back")
	}
	if _, err := v.Unwrap("c2", wrapped); err == nil {
		t.Error("one customer's key opened as another's")
	}
	if _, err := newVault(t).Unwrap("c1", wrapped); err == nil {
		t.Error("another master key opened it")
	}
}

func TestFind(t *testing.T) {
	v := newVault(t)
	if v.Find("f1", "Meena@Example.com") != v.Find("f1", "meena@example.com") {
		t.Error("capitals shouldn't matter")
	}
	if v.Find("f1", "a@example.com") == v.Find("f2", "a@example.com") || v.Find("f1", "a@example.com") == newVault(t).Find("f1", "a@example.com") {
		t.Error("the fingerprint must depend on the farm and the key")
	}
	if v.Find("f1", "") != "" {
		t.Error("no email, no fingerprint")
	}
}

func TestRecoveryKey(t *testing.T) {
	v := newVault(t)
	r := v.RecoveryKey()
	back, err := FromRecovery(" " + strings.ToLower(strings.ReplaceAll(r, "-", " ")) + "\n")
	if err != nil || back.ID() != v.ID() {
		t.Fatalf("not recovered: %v", err)
	}
	c := byte('A')
	if r[0] == 'A' {
		c = 'B'
	}
	for _, bad := range []string{"", "ABCD", r[:len(r)-1], string(c) + r[1:]} {
		if _, err := FromRecovery(bad); err == nil {
			t.Error("a wrong recovery key was accepted")
		}
	}
}

func TestKeyFile(t *testing.T) {
	v, path := newVault(t), filepath.Join(t.TempDir(), "shop-key.json")
	if _, err := Load(path); !errors.Is(err, ErrNoKey) {
		t.Fatalf("no file: %v", err)
	}
	if err := v.Save(path); err != nil {
		t.Fatal(err)
	}
	if back, err := Load(path); err != nil || back.ID() != v.ID() {
		t.Fatalf("not loaded: %v", err)
	}
	if err := newVault(t).Save(path); err == nil {
		t.Error("a key file was replaced")
	}
	raw, _ := os.ReadFile(path)
	if onWindows := protectsKeys(); onWindows && (bytes.Contains(raw, []byte(`"file"`)) || !bytes.Contains(raw, []byte(`"windows"`))) {
		t.Error("the key isn't locked to the Windows account")
	}
}

func protectsKeys() bool { b, _ := protect([]byte("x")); return b != nil }
