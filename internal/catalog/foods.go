package catalog

import (
	_ "embed"
	"encoding/json"
	"strings"
)

// Nutrient is one thing a food has. Daily is about what an adult needs a day: the US FDA's daily values for food labels.
type Nutrient struct {
	ID    string
	Name  string
	Unit  string
	Daily float64 // 0 = not something to look for more of
	FDC   int     // its number in FoodData Central
	Words string  // what people call it, for searching without a model
}

// Nutrients that are looked up, in the order they are shown.
var Nutrients = []Nutrient{
	{"energy", "Energy", "kcal", 2000, 1008, "calorie|calories|energy|kcal"},
	{"protein", "Protein", "g", 50, 1003, "protein|புரதம்|புரத|प्रोटीन"},
	{"fat", "Fat", "g", 78, 1004, "fat|கொழுப்பு|वसा"},
	{"carbs", "Carbohydrate", "g", 275, 1005, "carb|carbs|carbohydrate|carbohydrates|மாவுச்சத்து"},
	{"fibre", "Fibre", "g", 28, 1079, "fibre|fiber|நார்ச்சத்து|फाइबर"},
	{"sugar", "Sugar", "g", 0, 2000, "sugar|sugars|சர்க்கரை|चीनी"},
	{"calcium", "Calcium", "mg", 1300, 1087, "calcium|கால்சியம்|கால்சிய|कैल्शियम"},
	{"iron", "Iron", "mg", 18, 1089, "iron|இரும்புச்சத்து|இரும்பு|आयरन|लोहा"},
	{"magnesium", "Magnesium", "mg", 420, 1090, "magnesium|மெக்னீசியம்|मैग्नीशियम"},
	{"potassium", "Potassium", "mg", 4700, 1092, "potassium|பொட்டாசியம்|पोटैशियम"},
	{"sodium", "Sodium", "mg", 2300, 1093, "sodium|salt|உப்பு|सोडियम"},
	{"zinc", "Zinc", "mg", 11, 1095, "zinc|துத்தநாகம்|जिंक"},
	{"vitamin_a", "Vitamin A", "µg", 900, 1106, "vitamin a|வைட்டமின் ஏ|विटामिन ए"},
	{"vitamin_c", "Vitamin C", "mg", 90, 1162, "vitamin c|வைட்டமின் சி|विटामिन सी"},
	{"vitamin_d", "Vitamin D", "µg", 20, 1114, "vitamin d|வைட்டமின் டி|विटामिन डी"},
	{"vitamin_e", "Vitamin E", "mg", 15, 1109, "vitamin e|வைட்டமின் ஈ|विटामिन ई"},
	{"vitamin_k", "Vitamin K", "µg", 120, 1185, "vitamin k|வைட்டமின் கே|विटामिन के"},
	{"vitamin_b6", "Vitamin B6", "mg", 1.7, 1175, "vitamin b6|b6"},
	{"vitamin_b12", "Vitamin B12", "µg", 2.4, 1178, "vitamin b12|b12"},
	{"folate", "Folate", "µg", 400, 1190, "folate|folic|folic acid|ஃபோலிக்|फोलिक"},
}

// NutrientByID finds one.
func NutrientByID(id string) (Nutrient, bool) {
	for _, n := range Nutrients {
		if n.ID == id {
			return n, true
		}
	}
	return Nutrient{}, false
}

// Food is what 100 g of a food typically has. The figures are the US Department of Agriculture's FoodData Central (public domain, CC0).
type Food struct {
	ID    int                `json:"id"`
	Name  string             `json:"name"`
	Words string             `json:"words,omitempty"`
	N     map[string]float64 `json:"n"`
}

//go:embed foods.json
var foodsJSON []byte

var foods = func() (out []Food) {
	if err := json.Unmarshal(foodsJSON, &out); err != nil {
		panic("foods.json: " + err.Error())
	}
	return
}()

// notRaw are words that make it another food than the fresh one.
var notRaw = []string{"oil", "powder", "pickle", "dried", "dry", "chips", "copra", "flour", "jam", "juice", "syrup", "seed", "seeds", "seedling", "seedlings", "sapling", "plant", "plants",
	"halwa", "sweet corn", "flower", "flowers", "shell", "shells", "coir", "fibre", "fiber", "malt", "vinegar", "cake", "masala", "roasted", "fried", "salted", "smoked", "feed", "fodder"}

// Plain is a name in small letters with single spaces, and without what stands in brackets.
func Plain(s string) string {
	if a, b := strings.Index(s, "("), strings.LastIndex(s, ")"); a > 0 && b > a {
		s = s[:a] + s[b+1:]
	}
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune(",.;:?!/-–+'’\"", r) {
			return ' '
		}
		return r
	}, strings.ToLower(s))
	return strings.Join(strings.Fields(s), " ")
}

// HasWord says whether a plain name has the word, also in the plural.
func HasWord(plain, word string) bool {
	s := " " + plain + " "
	return strings.Contains(s, " "+word+" ") || strings.Contains(s, " "+word+"s ") || strings.Contains(s, " "+word+"es ")
}

// Processed says whether a name is of something made from a food, so that the fresh food's figures don't fit it.
func Processed(name string) bool {
	p := Plain(name)
	honey := HasWord(p, "honey") // "wild flower honey" is honey
	for _, w := range notRaw {
		if HasWord(p, w) && !(honey && strings.HasPrefix(w, "flower")) {
			return true
		}
	}
	return false
}

// Kind is eggs, dairy, meat or plant.
func (f Food) Kind() string {
	head, _, _ := strings.Cut(f.Name, ",")
	switch head {
	case "Egg":
		return "eggs"
	case "Milk", "Yogurt", "Cheese", "Butter":
		return "dairy"
	case "Game meat", "Chicken", "Duck", "Quail", "Fish", "Lamb", "Pork", "Beef", "Turkey":
		return "meat"
	}
	return "plant"
}

// KnownFood finds the food a product's name means, by the longest name that fits: "tender coconut" before "coconut".
func KnownFood(name, kind string) (Food, bool) {
	p, best, long := Plain(name), -1, 0
	if Processed(name) {
		return Food{}, false
	}
	for i, f := range foods {
		if f.Kind() != kind {
			continue
		}
		for _, w := range strings.Split(f.Words, "|") {
			if len(w) > long && HasWord(p, w) {
				best, long = i, len(w)
			}
		}
	}
	if best < 0 {
		return Food{}, false
	}
	return foods[best], true
}
