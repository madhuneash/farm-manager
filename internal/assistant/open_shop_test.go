package assistant

import (
	"context"
	"testing"

	"github.com/madhuneash/farm-manager/internal/farm"
	"github.com/madhuneash/farm-manager/internal/shop"
	"github.com/madhuneash/farm-manager/internal/vault"
)

// openShop is a shop with a key of its own.
func openShop(t *testing.T, farms *farm.Store) *shop.Service {
	t.Helper()
	s := shop.New(farms)
	v, err := vault.New()
	if err == nil {
		err = s.UseVault(context.Background(), v)
	}
	if err != nil {
		t.Fatal(err)
	}
	return s
}
