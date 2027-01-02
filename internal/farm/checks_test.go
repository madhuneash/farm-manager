package farm

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// asked runs the same save as the apps do: first without an answer, then saying yes to each question.
func asked(t *testing.T, save func(ctx context.Context) error) (question string, err error) {
	t.Helper()
	var sure []string
	for range 5 {
		err = save(WithQuestions(context.Background(), sure))
		var u *Unsure
		if !errors.As(err, &u) {
			return question, err
		}
		question += u.Question
		sure = append(sure, u.Code)
	}
	t.Fatal("kept asking")
	return
}

func TestUnlikelyEntriesAskAndImpossibleOnesAreRefused(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	today := s.today(f)
	str := func(v string) *string { return &v }
	cow, err := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "cow", Sex: "female", DOB: str(addDays(today, -1500))}})
	if err != nil {
		t.Fatal(err)
	}
	bull, _ := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "cow", Sex: "male", Nickname: "Raja"}})
	hens, err := s.CreateBatch(ctx, f, u, "INR", NewBatch{Batch: Batch{SpeciesID: "chicken", LiveCount: 100, Stage: "laying", StartDate: addDays(today, -30)}})
	if err != nil {
		t.Fatal(err)
	}
	ev := func(typ, subject, id, date string, data map[string]any) func(context.Context) error {
		return func(ctx context.Context) error {
			d := map[string]any{}
			for k, v := range data {
				d[k] = v
			}
			_, err := s.RecordEvent(ctx, f, u, "INR", Event{SubjectType: subject, SubjectID: id, Type: typ, Date: date, Data: d})
			return err
		}
	}
	animal := func(a Animal, price int64) func(context.Context) error {
		return func(ctx context.Context) error {
			_, err := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: a, PurchasePriceMinor: price, Date: today})
			return err
		}
	}
	cost := func(minor int64, date string) func(context.Context) error {
		return func(ctx context.Context) error {
			_, err := s.AddMoney(ctx, f, u, "INR", MoneyEntry{Kind: "running", Category: "labour", AmountMinor: minor, Date: date})
			return err
		}
	}
	for _, c := range []struct {
		name        string
		save        func(context.Context) error
		asks, fails string // what the question or the refusal says; both empty = saved without a word
	}{
		{"eggs", ev("production", "batch", hens.ID, today, map[string]any{"product": "eggs", "qty": 90.0}), "", ""},
		{"too many eggs", ev("production", "batch", hens.ID, today, map[string]any{"product": "eggs", "qty": 500.0}), "590 eggs", ""},
		{"absurd eggs", ev("production", "batch", hens.ID, today, map[string]any{"product": "eggs", "qty": 90000.0}), "", "not possible"},
		{"cow eggs", ev("production", "animal", cow.ID, today, map[string]any{"product": "eggs", "qty": 2.0}), "", "doesn't lay eggs"},
		{"milk", ev("production", "animal", cow.ID, today, map[string]any{"product": "milk", "qty": 7.0, "unit": "L"}), "", ""},
		{"milk twice", ev("production", "animal", cow.ID, today, map[string]any{"product": "milk", "qty": 7.0, "unit": "L"}), "already saved", ""},
		{"much milk", ev("production", "animal", cow.ID, addDays(today, -1), map[string]any{"product": "milk", "qty": 60.0, "unit": "L"}), "60 litres", ""},
		{"absurd milk", ev("production", "animal", cow.ID, addDays(today, -2), map[string]any{"product": "milk", "qty": 9000.0}), "", "not possible"},
		{"bull milk", ev("production", "animal", bull.ID, today, map[string]any{"product": "milk", "qty": 5.0}), "", "male"},
		{"before birth", ev("production", "animal", cow.ID, addDays(today, -2000), map[string]any{"product": "milk", "qty": 5.0}), "", "before it was born"},
		{"heavy", ev("weigh", "animal", cow.ID, today, map[string]any{"weight_kg": 90000.0}), "", "not possible"},
		{"no mating", ev("preg_check", "animal", cow.ID, addDays(today, -20), map[string]any{"result": "positive"}), "No mating", ""},
		{"birth", ev("birth", "animal", cow.ID, addDays(today, -10), map[string]any{"alive": 1.0}), "", ""},
		{"birth again", ev("birth", "animal", cow.ID, today, map[string]any{"alive": 1.0}), "already gave birth", ""},
		{"40 calves", ev("birth", "animal", cow.ID, today, map[string]any{"alive": 40.0}), "", "not possible"},
		{"early death", ev("death", "batch", hens.ID, addDays(today, -40), map[string]any{"count": 1.0}), "", "before this group"},
		{"death", ev("death", "batch", hens.ID, today, map[string]any{"count": 2.0}), "", ""},
		{"death twice", ev("death", "batch", hens.ID, today, map[string]any{"count": 2.0}), "already saved", ""},
		{"born next year", animal(Animal{SpeciesID: "goat", Sex: "female", DOB: str(addDays(today, 300))}, 0), "", "future"},
		{"born 1926", animal(Animal{SpeciesID: "goat", Sex: "female", DOB: str("1926-01-01")}, 0), "", "years old"},
		{"negative price", animal(Animal{SpeciesID: "goat", Sex: "female"}, -5), "", "below zero"},
		{"only the kind", animal(Animal{SpeciesID: "goat"}, 0), "Only the kind", ""},
		{"expense", cost(90000, today), "", ""},
		{"huge expense", cost(9_999_999_900, today), "much more than you usually", ""},
		{"expense in 2030", cost(90000, "2040-01-01"), "", "future"},
	} {
		q, err := asked(t, c.save)
		if c.fails != "" {
			if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), c.fails) {
				t.Errorf("%s: want a refusal with %q, got question %q, err %v", c.name, c.fails, q, err)
			}
			continue
		}
		if err != nil || (c.asks == "") != (q == "") || !strings.Contains(q, c.asks) {
			t.Errorf("%s: want question %q, got %q, err %v", c.name, c.asks, q, err)
		}
	}
	// Nobody to ask: saved without a question.
	if err := ev("death", "batch", hens.ID, today, map[string]any{"count": 2.0})(ctx); err != nil {
		t.Error(err)
	}
}

// TestNameAndDateGuards covers the limits added after the security review: over-long
// free text is refused, and a date with an impossible year is refused.
func TestNameAndDateGuards(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	today := s.today(f)
	long := strings.Repeat("க", 81)
	if _, err := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "cow", Sex: "female", Nickname: long}}); err == nil {
		t.Fatal("an 81-letter name should be refused")
	}
	ok := strings.Repeat("க", 80)
	if _, err := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "cow", Sex: "female", Nickname: ok}}); err != nil {
		t.Fatalf("an 80-letter name should be fine: %v", err)
	}
	note := strings.Repeat("n", 1001)
	if _, err := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "cow", Sex: "female", Notes: note}}); err == nil {
		t.Fatal("a 1001-letter note should be refused")
	}
	if _, err := ParseDate("0000-01-01"); err == nil {
		t.Fatal("year 0 should be refused")
	}
	if _, err := ParseDate("0202-01-01"); err == nil {
		t.Fatal("year 202 should be refused")
	}
	if _, err := ParseDate(today); err != nil {
		t.Fatalf("today should parse: %v", err)
	}
}
