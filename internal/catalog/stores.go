package catalog

import (
	_ "embed"
	"encoding/json"
)

//go:embed stores.json
var storesJSON []byte

// StoreKind is a kind of compost heap or fodder store, with its planning figures.
type StoreKind struct {
	ID             string   `json:"id"`
	Group          string   `json:"group"`            // compost | fodder
	Fodder         string   `json:"fodder,omitempty"` // green | dry, for fodder
	Name           string   `json:"name"`
	Icon           string   `json:"icon"`
	ReadyDays      int      `json:"ready_days"`                 // from the start until it can be used; 0 = at once
	WaterEveryDays int      `json:"water_every_days,omitempty"` // check the moisture this often
	TurnEveryDays  int      `json:"turn_every_days,omitempty"`  // turn the heap this often
	Note           string   `json:"note"`
	Sources        []string `json:"sources"`
	Verified       bool     `json:"verified"`
}

// FodderNeed is roughly what one adult animal of a species eats in a day.
type FodderNeed struct {
	Species string  `json:"species"`
	GreenKg float64 `json:"green_kg"`
	DryKg   float64 `json:"dry_kg"`
}

// StoreBook is the compost and fodder catalog.
type StoreBook struct {
	Kinds        []StoreKind  `json:"kinds"`
	NeedsNote    string       `json:"needs_note"`
	Needs        []FodderNeed `json:"needs"`
	NeedsSources []string     `json:"needs_sources"`
}

var storeBook StoreBook

func init() {
	if err := json.Unmarshal(storesJSON, &storeBook); err != nil {
		panic("catalog: stores.json: " + err.Error())
	}
}

// Stores returns the compost and fodder catalog.
func Stores() StoreBook { return storeBook }

// GetStoreKind returns one kind of heap or store.
func GetStoreKind(id string) (StoreKind, bool) {
	for _, k := range storeBook.Kinds {
		if k.ID == id {
			return k, true
		}
	}
	return StoreKind{}, false
}

// FodderNeedOf returns a species' daily fodder, if it eats fodder.
func FodderNeedOf(species string) (FodderNeed, bool) {
	for _, n := range storeBook.Needs {
		if n.Species == species {
			return n, true
		}
	}
	return FodderNeed{}, false
}
