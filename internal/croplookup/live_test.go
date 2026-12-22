package croplookup

import (
	"context"
	"os"
	"testing"
	"time"
)

// TestLive asks the real services; run it with LIVE=1.
func TestLive(t *testing.T) {
	if os.Getenv("LIVE") == "" {
		t.Skip("set LIVE=1 to ask Wikipedia, Wikidata and GBIF")
	}
	for _, n := range []string{"red sanders", "tractor"} {
		time.Sleep(3 * time.Second) // the services refuse a burst
		l, err := New().Find(context.Background(), n)
		if err != nil {
			t.Error(n, err)
		}
		for _, c := range l {
			t.Logf("%s: %s | %s | %s | %.80s", n, c.Name, c.Scientific, c.Family, c.About)
		}
		if len(l) == 0 {
			t.Logf("%s: nothing", n)
		}
	}
}
