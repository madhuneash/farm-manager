package agent

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"
)

// Asks the real model what plants are sold as: set FARM_LIVE_PRODUCE to their names, with commas, and the local model's settings.
func TestLiveProduce(t *testing.T) {
	name, url := os.Getenv("FARM_LIVE_PRODUCE"), os.Getenv("FARM_LOCAL_MODEL_URL")
	if name == "" || url == "" {
		t.Skip("set FARM_LIVE_PRODUCE and FARM_LOCAL_MODEL_URL to run")
	}
	c, err := NewChat(url, os.Getenv("FARM_LOCAL_MODEL_KEY"), os.Getenv("FARM_LOCAL_MODEL"), 45*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	out, err := c.Produce(context.Background(), ProduceRequest{Name: name, Country: "IN", Today: start.Format("2006-01-02")})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.MarshalIndent(out, "", " ")
	t.Logf("%s in %s\n%s", name, time.Since(start).Round(time.Second), b)
	if !out.Found || len(out.Items) < 2 {
		t.Error("found too little")
	}
}
