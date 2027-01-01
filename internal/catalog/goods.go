package catalog

import "strings"

// Good is one thing an animal, a beehive or a house plant can be sold as.
type Good struct {
	Name     string `json:"name"`
	Category string `json:"category"` // the shop's
	From     string `json:"from"`     // where its stock comes from: live | eggs | milk | honey | houseplant, or "" when the farmer counts it
	Label    string `json:"label"`    // the usual unit, for what the farmer counts
	Unit     string `json:"unit"`     // piece | g | ml
	Qty      int64  `json:"qty"`      // how much of it is in one
	Made     bool   `json:"made"`
	Needs    string `json:"needs,omitempty"`
}

const slaughter = "a licensed place to slaughter"

func kilo(name, category string, grams int64, label string) Good {
	return Good{Name: name, Category: category, Label: label, Unit: "g", Qty: grams}
}

func each(name, category, label string) Good {
	return Good{Name: name, Category: category, Label: label, Unit: "piece", Qty: 1}
}

func (g Good) made(needs string) Good { g.Made, g.Needs = true, needs; return g }

func (g Good) needing(what string) Good { g.Needs = what; return g }

// AnimalGoods lists what a kind of animal is commonly sold as, the live animal first.
func AnimalGoods(sp Species) []Good {
	low := strings.ToLower(sp.Name)
	out := []Good{{Name: "Live " + low, Category: "livestock", From: "live"}}
	manure := kilo(sp.Name+" manure, dried", "compost", 5000, "5 kg")
	milk := func() {
		out = append(out, Good{Name: sp.Name + " milk", Category: "dairy", From: "milk", Label: "1 litre", Unit: "ml", Qty: 1000})
	}
	eggs := func() {
		out = append(out, Good{Name: sp.Name + " eggs", Category: "eggs", From: "eggs", Label: "6 eggs", Unit: "piece", Qty: 6},
			Good{Name: sp.Name + " eggs for hatching", Category: "eggs", Label: "12 eggs", Unit: "piece", Qty: 12})
	}
	meat := func(name string) { out = append(out, kilo(name, "meat", 1000, "1 kg").needing(slaughter)) }
	switch {
	case sp.ID == "dog":
		return []Good{{Name: "Puppies", Category: "puppies", From: "live"}}
	case sp.ID == "cow" || sp.ID == "buffalo":
		milk()
		out = append(out, Good{Name: sp.Name + " curd", Category: "dairy", Label: "500 g", Unit: "g", Qty: 500, Made: true},
			kilo(sp.Name+" ghee", "dairy", 500, "500 g").made(""), kilo(sp.Name+" milk paneer", "dairy", 200, "200 g").made(""), kilo(sp.Name+" butter", "dairy", 500, "500 g").made(""),
			each("Dried "+low+" dung cakes", "other", "each").made(""), manure)
	case sp.ID == "goat":
		milk()
		meat("Goat meat (mutton)")
		out = append(out, manure)
	case sp.ID == "sheep":
		meat("Sheep meat (mutton)")
		out = append(out, kilo("Sheep wool", "other", 1000, "1 kg"), manure)
	case sp.ID == "pig":
		meat("Pork")
		out = append(out, manure)
	case sp.ID == "rabbit":
		meat("Rabbit meat")
		out = append(out, manure)
	case sp.Category == "poultry":
		out[0].Category = "poultry"
		eggs()
		young := "Day-old " + strings.TrimPrefix(low+" ", "chicken ") + "chicks"
		if sp.ID == "duck" {
			young = "Day-old ducklings"
		}
		out = append(out, each(young, "poultry", "each").needing("an incubator or a broody hen"))
		meat("Dressed " + low)
		out = append(out, manure)
	case strings.Contains(sp.Category, "ornamental") || strings.Contains(sp.Category, "aquarium"):
		out[0].Category = "ornamental"
		out = append(out, each(sp.Name+", young ones", "ornamental", "each"), each(sp.Name+", breeding pair", "ornamental", "pair"))
	case strings.HasPrefix(sp.Category, "fish"):
		out[0] = Good{Name: "Fresh " + low, Category: "fish", From: "live"}
		if strings.Contains(low, "prawn") || strings.Contains(low, "shrimp") {
			out = append(out, kilo(sp.Name+", cleaned", "fish", 500, "500 g").made(""), kilo("Dried "+low, "fish", 250, "250 g").made(""), each(sp.Name+" seed for stocking", "other", "each"))
		} else {
			out = append(out, kilo(sp.Name+", cleaned and cut", "fish", 1000, "1 kg").made(""), kilo("Dried "+low, "fish", 250, "250 g").made(""), each(sp.Name+" fingerlings for stocking", "other", "each"))
		}
	default:
		out = append(out, manure)
	}
	return out
}

// HiveGoods lists what beehives give.
func HiveGoods() []Good {
	return []Good{{Name: "Farm honey", Category: "honey", From: "honey", Label: "500 g", Unit: "g", Qty: 500}, kilo("Honey in the comb", "honey", 250, "250 g"), kilo("Beeswax", "other", 100, "100 g").made(""),
		kilo("Bee pollen", "other", 100, "100 g").needing("a pollen trap"), each("Bee colony in a box", "livestock", "each")}
}

// HousePlantGoods lists what a house plant can be sold as. p is nil when the plant isn't in the built-in list.
func HousePlantGoods(name string, p *HousePlant) []Good {
	out := []Good{{Name: name, Category: "plants", From: "houseplant"}, each(name+", rooted cutting", "plants", "each"), each(name+" in a gift pot", "plants", "each")}
	if p == nil {
		return out
	}
	switch p.ID {
	case "aloe_vera":
		out[1].Name = name + ", young plant"
		out = append(out, kilo("Fresh aloe vera leaves", "produce", 500, "500 g"), kilo("Aloe vera gel", "other", 200, "200 g").made(""))
	case "tulsi":
		out[1].Name = name + " seedling"
		out = append(out, kilo("Fresh tulsi leaves", "produce", 100, "100 g"), kilo("Dried tulsi leaves", "produce", 50, "50 g").made(""), kilo("Tulsi seed for sowing", "other", 10, "10 g"))
	case "phalaenopsis", "anthurium":
		out[1].Name = name + ", young plant"
		out = append(out, each(name+", cut flower stem", "other", "each"))
	default:
		for _, m := range p.Propagation {
			if w := strings.ToLower(m.Method); strings.Contains(w, "division") || strings.Contains(w, "offset") || strings.Contains(w, "plantlet") || strings.Contains(w, "seed") {
				out[1].Name = name + ", young plant"
			}
			break
		}
	}
	return out
}
