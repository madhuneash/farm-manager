package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/madhuneash/farm-manager/internal/markets"
)

// The app's own facts for a country, each compared by a real model with pages it opens. It decides nothing: what
// "differs" is for a person to read. LIVE_FACTS=GB go test -run TestLiveFacts -v
func TestLiveFacts(t *testing.T) {
	country := os.Getenv("LIVE_FACTS")
	if country == "" {
		t.Skip("set LIVE_FACTS to a country")
	}
	c := liveModel(t, os.Getenv("LIVE_SEARCH"))
	raw, err := os.ReadFile("../catalog/vaccines.json")
	if err != nil {
		t.Fatal(err)
	}
	var book struct {
		Regions []struct {
			Country  string
			Vaccines []struct {
				ID, Name, Note string
				Species        []string
				First          int `json:"first_age_days"`
				Booster        int `json:"booster_after_days"`
				Repeat         int `json:"repeat_days"`
			}
		}
	}
	if err := json.Unmarshal(raw, &book); err != nil {
		t.Fatal(err)
	}
	type fact struct{ name, claim string }
	var facts []fact
	for _, r := range book.Regions {
		if r.Country != country {
			continue
		}
		for _, v := range r.Vaccines {
			claim := fmt.Sprintf("%s for %s: first dose from about %d days old", v.Name, strings.Join(v.Species, ", "), v.First)
			if v.Booster > 0 {
				claim += fmt.Sprintf(", second dose about %d days later", v.Booster)
			}
			if v.Repeat > 0 {
				claim += fmt.Sprintf(", then repeated every %d days", v.Repeat)
			}
			facts = append(facts, fact{v.ID, claim + ". " + v.Note})
		}
	}
	if country == "GB" {
		facts = append(facts, fact{"holding number", "A county parish holding (CPH) number is needed before cattle, sheep, goats or pigs arrive, then a herd or flock mark from APHA."},
			fact{"bird register", "Every kept bird must be registered, even one hen."},
			fact{"food registration", "A food business must register with the local council at least 28 days before it starts, and it is free."},
			fact{"eggs", "Hen eggs for eating may be sold up to 28 days after laying as their best-before date."})
	}
	for _, kind := range []string{"plant", "animal_packed"} {
		for _, v := range markets.Judge(kind, 365, country) {
			facts = append(facts, fact{"market " + kind + " " + v.Market, fmt.Sprintf("Selling %s on %s: %s. %s", strings.ReplaceAll(kind, "_", " "), v.Market, v.Answer, v.Why)})
		}
	}
	for _, f := range facts {
		if only := os.Getenv("LIVE_ONLY"); only != "" && !strings.Contains(f.name, only) {
			continue
		}
		text, _, err := c.chat.complete(context.Background(), localTools+`

You check a farming app's facts. Search, and open official or maker's pages for the country: government, veterinary bodies, the product's own data sheet. Compare the claim with what they say. Small differences between brands are fine when the claim says the product or vet decides.
Answer with ONLY one JSON object: {"verdict": "agrees|differs|not found", "why": "what the page says, with its numbers, in one or two sentences", "url": "the page"}`, "Country: "+country+". Claim: "+f.claim)
		t.Logf("== %s | %v\nCLAIM %s\nFOUND %.900s", f.name, err, f.claim, answerOf(text))
	}
}
