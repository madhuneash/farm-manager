package catalog

import (
	"sort"
	"strings"
)

// coolCountries have summers too short or too cool for the tropical crops of the list, outdoors.
var coolCountries = map[string]bool{"GB": true, "IE": true, "NL": true, "BE": true, "LU": true, "DE": true, "DK": true, "NO": true, "SE": true, "FI": true, "IS": true,
	"EE": true, "LV": true, "LT": true, "PL": true, "CZ": true, "AT": true, "CH": true}

// coolCrops grow outdoors in those countries, or are seldom grown anywhere warmer.
var coolCrops = map[string]bool{"wheat": true, "potato": true, "onion": true, "cabbage": true, "cauliflower": true, "carrot": true, "lettuce": true, "leafy_greens": true,
	"beans": true, "pumpkin": true, "garlic": true, "radish": true, "fennel": true, "coriander": true, "fodder_maize": true, "maize": true, "mustard": true,
	"barley": true, "oats": true, "field_bean": true, "pea": true, "oilseed_rape": true, "leek": true, "kale": true}

// onlyCool are left out of the advice for warm countries, where other crops of their kind are usual.
var onlyCool = map[string]bool{"field_bean": true, "oilseed_rape": true, "leek": true, "kale": true}

// Cool lists the cool countries and the crops that grow outdoors there, for the forms.
func Cool() map[string][]string {
	out := map[string][]string{}
	for k, m := range map[string]map[string]bool{"countries": coolCountries, "crops": coolCrops} {
		for id := range m {
			out[k] = append(out[k], id)
		}
		sort.Strings(out[k])
	}
	return out
}

// GrowsIn says whether a crop is worth suggesting for a country. A farmer can still choose any crop.
func GrowsIn(c CropInfo, country string) bool {
	if coolCountries[strings.ToUpper(country)] {
		return coolCrops[c.ID]
	}
	return !onlyCool[c.ID]
}
