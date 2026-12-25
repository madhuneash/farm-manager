package assistant

import (
	"encoding/json"
	"testing"
)

// Every topic answers, and amounts come out in the farm's currency, never in minor units.
func TestInCurrency(t *testing.T) {
	var v any
	_ = json.Unmarshal([]byte(`{"items":[{"net":-12345,"head":3,"own":{"price_minor":700,"price_on":"2026-01-02"}}],"numbers":[{"key":"eggs","value":84,"before":70},{"key":"income","money":true,"value":5000,"before":2500}]}`), &v)
	got, _ := json.Marshal(inCurrency(v, money{2}))
	want := `{"items":[{"head":3,"net":-123.45,"own":{"price":7,"price_on":"2026-01-02"}}],"numbers":[{"before":70,"key":"eggs","value":84},{"before":25,"key":"income","money":true,"value":50}]}`
	if string(got) != want {
		t.Fatalf("got %s", got)
	}
}
