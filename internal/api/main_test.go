package api

import (
	"os"
	"testing"
	"time"

	"github.com/madhuneash/farm-manager/internal/geo"
)

// The test farms are in India, so the tests' own "today" must be India's too, wherever they run.
func TestMain(m *testing.M) {
	if l, ok := geo.Location("Asia/Kolkata"); ok {
		time.Local = l
	}
	os.Exit(m.Run())
}
