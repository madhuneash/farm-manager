package agent

import (
	"encoding/base64"
	"os"
	"testing"
	"time"
)

// FARM_LIVE_MODEL_URL (and _KEY) point at a real local model; FARM_LIVE_PHOTO is a JPEG to look at.
func TestLiveMarkets(t *testing.T) {
	base := os.Getenv("FARM_LIVE_MODEL_URL")
	if base == "" {
		t.Skip("set FARM_LIVE_MODEL_URL")
	}
	c, err := NewChat(base, os.Getenv("FARM_LIVE_MODEL_KEY"), "", 20*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if name := os.Getenv("FARM_LIVE_PRODUCT"); name != "" {
		got, err := c.MarketCheck(t.Context(), MarketCheckRequest{Name: name, Category: "produce", Country: "IN", Today: "2027-01-01"})
		t.Logf("%+v %v", got, err)
		if err != nil || !got.Found {
			t.Fail()
		}
	}
	if file := os.Getenv("FARM_LIVE_PHOTO"); file != "" {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		got, err := c.PhotoCheck(t.Context(), PhotoCheckRequest{Title: os.Getenv("FARM_LIVE_TITLE"), Category: "dairy", Unit: "500 g", Country: "IN", MediaType: "image/jpeg", Base64: base64.StdEncoding.EncodeToString(raw)})
		t.Logf("%+v %v", got, err)
		if err != nil {
			t.Fail()
		}
	}
}
