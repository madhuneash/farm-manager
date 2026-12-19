package farm

import (
	"context"
	"testing"
)

func TestBuyerContacts(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	cow, err := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "cow", Sex: "female"}})
	if err != nil {
		t.Fatal(err)
	}
	bad := []map[string]any{
		{"buyer": "Ravi", "buyer_phone": "call me"},
		{"buyer": "Ravi", "buyer_phone": "123"},
		{"buyer": "Ravi", "buyer_email": "ravi@"},
		{"buyer_phone": "+91 98765 43210"},
	}
	for _, d := range bad {
		if _, err := s.RecordEvent(ctx, f, u, "INR", Event{SubjectType: "animal", SubjectID: cow.ID, Type: "sale", Data: d}); err == nil {
			t.Fatalf("accepted %v", d)
		}
	}
	d := map[string]any{"buyer": " Ravi Kumar ", "buyer_phone": "+91 98765 43210", "buyer_email": "ravi@example.com", "price_minor": float64(4500000)}
	if _, err := s.RecordEvent(ctx, f, u, "INR", Event{SubjectType: "animal", SubjectID: cow.ID, Type: "sale", Data: d}); err != nil {
		t.Fatal(err)
	}
	list, err := s.Buyers(ctx, f, "98765")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Name != "Ravi Kumar" || list[0].Phone != "+91 98765 43210" || list[0].Email != "ravi@example.com" ||
		list[0].TotalMinor != 4500000 || list[0].Bought[0].Subject != cow.Tag {
		t.Fatalf("buyers: %+v", list)
	}
	if list, _ := s.Buyers(ctx, f, "nobody"); len(list) != 0 {
		t.Fatalf("query matched %v", list)
	}
}
