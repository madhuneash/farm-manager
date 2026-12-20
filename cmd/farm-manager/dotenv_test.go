package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDotEnv(t *testing.T) {
	p := filepath.Join(t.TempDir(), ".env")
	os.WriteFile(p, []byte("\ufeff# keys\nFARM_T_A=abc\nexport FARM_T_B = \"x y\" \nFARM_T_C=\nFARM_T_D=kept # note\nFARM_T_E=from-file\nnot a line\n"), 0o600)
	t.Setenv("FARM_T_E", "from-env")
	for _, k := range []string{"FARM_T_A", "FARM_T_B", "FARM_T_C", "FARM_T_D"} {
		os.Unsetenv(k)
		defer os.Unsetenv(k)
	}
	n, err := loadDotEnv(p)
	if err != nil || n != 3 {
		t.Fatalf("loaded %d, %v", n, err)
	}
	if os.Getenv("FARM_T_A") != "abc" || os.Getenv("FARM_T_B") != "x y" || os.Getenv("FARM_T_D") != "kept" {
		t.Errorf("values %q %q %q", os.Getenv("FARM_T_A"), os.Getenv("FARM_T_B"), os.Getenv("FARM_T_D"))
	}
	if _, set := os.LookupEnv("FARM_T_C"); set {
		t.Error("an empty value must leave the setting off")
	}
	if os.Getenv("FARM_T_E") != "from-env" {
		t.Error("the environment wins over the file")
	}
	if n, err := loadDotEnv(filepath.Join(t.TempDir(), "none")); n != 0 || err != nil {
		t.Errorf("missing file: %d %v", n, err)
	}
}
