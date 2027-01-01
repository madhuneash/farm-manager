package recognise

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// A full computer is told apart from a real failure, so the farmer knows what to do.
func TestCutterSaysWhenMemoryIsShort(t *testing.T) {
	python := os.Getenv("FARM_TEST_PYTHON")
	if python == "" {
		t.Skip("set FARM_TEST_PYTHON to run it")
	}
	dir := t.TempDir()
	run := func(code string) error {
		script := filepath.Join(dir, "fake.py")
		if err := os.WriteFile(script, []byte(code), 0o600); err != nil {
			t.Fatal(err)
		}
		c, err := NewCutter(python, script, script)
		if err != nil {
			t.Fatal(err)
		}
		_, err = c.Outline(context.Background(), []byte("photo"))
		return err
	}
	if err := run("import sys; sys.exit('NO MEMORY')"); !errors.Is(err, ErrMemory) {
		t.Fatalf("short of memory: %v", err)
	}
	if err := run("raise ValueError('x')"); err == nil || errors.Is(err, ErrMemory) {
		t.Fatalf("a real failure: %v", err)
	}
}
