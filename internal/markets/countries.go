package markets

import (
	"slices"
	"strings"
)

// The steps, papers and rules in markets.go are India's. Elsewhere IndiaMART isn't offered, Amazon is the country's own, and
// nothing asks for a GST or FSSAI number.

const (
	srcUKFood   = "https://www.gov.uk/food-business-registration"
	srcUKPlants = "https://www.gov.uk/guidance/issuing-plant-passports-to-trade-plants-in-great-britain"
)

// amazons are the countries with an Amazon of their own, and how its address ends.
var amazons = map[string]string{"GB": "co.uk", "US": "com", "CA": "ca", "MX": "com.mx", "BR": "com.br", "IE": "ie", "DE": "de", "FR": "fr", "IT": "it", "ES": "es", "NL": "nl", "BE": "com.be",
	"SE": "se", "PL": "pl", "TR": "com.tr", "AE": "ae", "SA": "sa", "EG": "eg", "AU": "com.au", "SG": "sg", "JP": "co.jp", "ZA": "co.za"}

func india(country string) bool { return country == "" || strings.EqualFold(country, "IN") }

// For lists the markets a farm in this country can use, in the order they are shown.
func For(country string) []Market {
	if india(country) {
		return All
	}
	country = strings.ToUpper(country)
	out := []Market{}
	for _, m := range All {
		switch m.ID {
		case "indiamart":
			continue
		case "amazon":
			end, ok := amazons[country]
			if !ok {
				continue
			}
			home := "https://sellercentral.amazon." + end
			m.How, m.Open = "Farm Manager prepares the details; you paste them into Seller Central.", home+"/product-search"
			m.Need = []string{"Proof of who you are and where you live", "Bank account in the same name", foodPaper(country), "Phone number and email"}
			m.Steps = []Step{{"papers", "Keep your identity papers, bank details and, for food, your registration ready.", ""}, {"open", "Open Seller Central and make a seller account. Look at the monthly fee before you choose a plan.", home},
				{"store", "Choose a store name and give the address parcels are sent from.", ""}, {"ship", "Choose whether you send parcels yourself or keep stock with Amazon.", ""}, {"bank", "Add the bank account you want to be paid into.", ""},
				{"barcode", "No barcode on your product? Ask for a GTIN exemption in Seller Central's help before you list it.", ""}}
			m.Link, m.Keys = nil, nil // posting by itself knows only Amazon India's forms
		case "facebook":
			m.Steps = slices.DeleteFunc(slices.Clone(m.Steps), func(s Step) bool { return s.ID == "business" })
		}
		out = append(out, m)
	}
	return out
}

func foodPaper(country string) string {
	if country == "GB" {
		return "Food business registration with your council, for anything eaten. It is free: do it 28 days before you start"
	}
	return "Your country's food registration, for anything eaten"
}

// ruleFor is the fixed rule in a country.
func ruleFor(market, kind, country string) rule {
	r, ok := rules[market][kind]
	if !ok {
		return rule{Check, unclear, ""}
	}
	if india(country) {
		return r
	}
	uk := strings.EqualFold(country, "GB")
	switch {
	case market == "amazon" && (kind == "fresh" || kind == "animal_fresh"):
		return rule{Check, "Food that goes off quickly is hard to sell here. Read Amazon's food rules for your country first.", ""}
	case market == "amazon" && (kind == "packed_food" || kind == "animal_packed"):
		if uk {
			return rule{Check, "Packed and labelled, from a food business registered with your council. Amazon may ask to approve you first.", srcUKFood}
		}
		return rule{Check, "Packed and labelled, with your country's food registration. Amazon may ask to approve you first.", ""}
	case kind == "plant" && uk:
		return rule{Check, "Plants sold online need a UK plant passport. Ask APHA first. Plants you hand over in person don't.", srcUKPlants}
	case kind == "seed":
		return rule{Check, "Seeds for sowing may need a licence. Check your country's rules first.", ""}
	case kind == "timber":
		return rule{Check, "Felling trees can need permission. Check your country's rules first.", ""}
	}
	return r
}
