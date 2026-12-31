package assistant

import (
	"strings"
	"testing"

	"github.com/madhuneash/farm-manager/internal/shop"
)

func TestOrdersAndLabels(t *testing.T) {
	s, _ := setup(t)
	for _, n := range []string{"orders_to_send", "print_labels"} {
		if _, msg := call(t, s, n, map[string]any{"order": "all"}); !strings.Contains(msg, "unknown tool") {
			t.Errorf("%s without a shop: %q", n, msg)
		}
	}
	s.Shop = shop.New(s.Farms)
	out, msg := call(t, s, "orders_to_send", nil)
	if out == nil || len(out["orders"].([]any)) != 0 {
		t.Fatal(out, msg)
	}
	if out, msg := call(t, s, "print_labels", map[string]any{"order": "all"}); out != nil || !strings.Contains(msg, "no orders are waiting") {
		t.Fatal(out, msg)
	}
	if out, _ := call(t, s, "print_labels", nil); out != nil {
		t.Fatal("it must be told which")
	}
}
