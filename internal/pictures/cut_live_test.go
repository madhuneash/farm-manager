package pictures_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/madhuneash/farm-manager/internal/pictures"
	"github.com/madhuneash/farm-manager/internal/recognise"
)

// Cuts real photos out with the real model and keeps each result beside its photo, to be looked at.
// FARM_LIVE_CUT is a folder of .jpg files; FARM_RECOGNISER_PYTHON and FARM_LIVE_CUT_MODEL say what to run.
func TestLiveCutOut(t *testing.T) {
	dir := os.Getenv("FARM_LIVE_CUT")
	if dir == "" {
		t.Skip("set FARM_LIVE_CUT to run it")
	}
	cutter, err := recognise.NewCutter(os.Getenv("FARM_RECOGNISER_PYTHON"), "../../recogniser/cutout.py", os.Getenv("FARM_LIVE_CUT_MODEL"))
	if err != nil {
		t.Fatal(err)
	}
	photos, _ := filepath.Glob(filepath.Join(dir, "*.jpg"))
	for _, p := range photos {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		from := time.Now()
		line, err := cutter.Outline(context.Background(), raw)
		if err != nil {
			t.Errorf("%s: %v", filepath.Base(p), err)
			continue
		}
		out, off, err := pictures.Cut(raw, line, pictures.Edit{Square: true, White: true})
		t.Logf("%s: %.0f s, runs off the edge: %v, %v", filepath.Base(p), time.Since(from).Seconds(), off, err)
		if err == nil && !bytes.Equal(out, raw) {
			if err := os.WriteFile(strings.TrimSuffix(p, ".jpg")+".out", out, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
}
