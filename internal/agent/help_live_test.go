package agent

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"testing"
	"time"
)

// TestLiveHelp asks your own local model an invented question: LIVE=1 with FARM_LOCAL_MODEL_URL set,
// and LIVE_PHOTO=picture.jpg to send a picture along.
func TestLiveHelp(t *testing.T) {
	if os.Getenv("LIVE") == "" || os.Getenv("FARM_LOCAL_MODEL_URL") == "" {
		t.Skip("set LIVE=1 and FARM_LOCAL_MODEL_URL to ask the local model")
	}
	c, err := NewChat(os.Getenv("FARM_LOCAL_MODEL_URL"), os.Getenv("FARM_LOCAL_MODEL_KEY"), os.Getenv("FARM_LOCAL_MODEL"), 9*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	req := HelpRequest{Question: "She is thin, has loose dung and pale gums. What could it be and how do I treat it?", Language: "English", Today: "2026-12-23", Country: "IN", Region: "Tamil Nadu",
		Subject: HelpSubject{Kind: "one animal", Name: "Goat", Sex: "female", AgeDays: 300}}
	if p := os.Getenv("LIVE_PHOTO"); p != "" {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		req.Question, req.Subject = "What is wrong with this leaf?", HelpSubject{Kind: "a crop plot", Name: "Tomato"}
		req.Images = []HelpImage{{"image/jpeg", base64.StdEncoding.EncodeToString(raw)}}
	}
	start := time.Now()
	res, err := c.Help(context.Background(), req)
	b, _ := json.MarshalIndent(res, "", " ")
	t.Logf("after %s: %v\n%s", time.Since(start).Round(time.Second), err, b)
	if err != nil {
		t.Fail()
	}
}
