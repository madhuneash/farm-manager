package assistant

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/madhuneash/farm-manager/internal/agent"
	"github.com/madhuneash/farm-manager/internal/farm"
)

// Whatever the model says about a poisonous plant, the guide's own line is there, and the model gets the record to go by.
func TestThePlantGuideWarnsByItself(t *testing.T) {
	s, _ := setup(t)
	ctx := context.Background()
	farms, err := s.Accounts.Farms(ctx, "u1")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"monstera", "peace_lily", "spider_plant"} {
		if _, err := s.Farms.CreateHousePlant(ctx, "f1", "u1", farm.HousePlant{PlantID: id, Room: "Mudroom"}); err != nil {
			t.Fatal(err)
		}
	}
	ask := func(q string) (Answer, string) {
		t.Helper()
		b, got := talker(t, `{"role":"assistant","content":"Good news: neither plant is a real risk."}`)
		a, err := s.Ask(ctx, b, farms[0], []agent.Turn{{Role: "user", Text: q}})
		if err != nil {
			t.Fatal(err)
		}
		return a, *got
	}
	a, sent := ask("Are my Peace Lily and Monstera a risk for the dogs and goats?")
	if !strings.Contains(a.Text, "Peace lily: Toxic to cats and dogs") || !strings.Contains(a.Text, "Monstera (Swiss cheese plant): Toxic") || strings.Contains(a.Text, "Spider") {
		t.Errorf("no warning: %s", a.Text)
	}
	if !strings.Contains(sent, "water_every_days") || !strings.Contains(sent, "HP-01") {
		t.Error("the plants' records weren't sent along")
	}
	if a, _ = ask("Can I move the Monstera near the cats?"); !strings.Contains(a.Text, "From the plant guide") {
		t.Errorf("no warning: %s", a.Text)
	}
	for _, q := range []string{"When do I water the Monstera?", "One of my sheep is limping and my Monstera has yellowing lower leaves"} {
		if a, _ = ask(q); strings.Contains(a.Text, "From the plant guide") {
			t.Errorf("a warning nobody asked for: %s", a.Text)
		}
	}
}

func TestTheComingDaysAreNamed(t *testing.T) {
	if got := nextDays(time.Date(2027, 1, 2, 9, 0, 0, 0, time.UTC)); !strings.Contains(got, "Tue 5 Jan") || !strings.HasPrefix(got, "Mon 4 Jan") {
		t.Error(got)
	}
}
