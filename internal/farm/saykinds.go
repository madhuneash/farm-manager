package farm

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

// SaidKind is one kind of entry that can be said, typed or added by an assistant: what it can be about and what it asks for.
type SaidKind struct {
	Kind    string   `json:"kind"`
	On      []string `json:"on"`                // the kinds of subject; "farm" means none is needed
	Who     bool     `json:"who,omitempty"`     // it must say which one
	Qty     string   `json:"qty,omitempty"`     // need | may
	Unit    string   `json:"unit,omitempty"`    // what the number counts; a harvest has its crop's own units
	Product string   `json:"product,omitempty"` // need | may
	Money   string   `json:"money,omitempty"`   // need | may
	Item    bool     `json:"item,omitempty"`    // a feed from the stock
	Title   bool     `json:"title,omitempty"`   // its words are kept
}

// SaidKinds lists every kind, in the order the forms show them.
var SaidKinds = []SaidKind{
	{Kind: "feed", On: []string{"farm", "batch", "animal"}, Qty: "need", Unit: "kg", Item: true},
	{Kind: "eggs", On: []string{"batch"}, Who: true, Qty: "need", Unit: "eggs"},
	{Kind: "milk", On: []string{"animal"}, Who: true, Qty: "need", Unit: "litre"},
	{Kind: "weight", On: []string{"batch", "animal"}, Who: true, Qty: "need", Unit: "kg"},
	{Kind: "treatment", On: []string{"batch", "animal", "hive"}, Who: true, Product: "need"},
	{Kind: "vaccination", On: []string{"batch", "animal"}, Who: true, Product: "need"},
	{Kind: "deworming", On: []string{"batch", "animal"}, Who: true, Product: "need"},
	{Kind: "sick", On: []string{"animal"}, Who: true},
	{Kind: "heat", On: []string{"animal"}, Who: true},
	{Kind: "mating", On: []string{"animal"}, Who: true},
	{Kind: "birth", On: []string{"animal"}, Who: true, Qty: "need", Unit: "count"},
	{Kind: "hatch", On: []string{"batch"}, Who: true, Qty: "need", Unit: "count"},
	{Kind: "death", On: []string{"batch", "animal"}, Who: true, Qty: "need", Unit: "count"},
	{Kind: "sale", On: []string{"batch", "animal", "propagation"}, Who: true, Qty: "need", Unit: "count", Money: "may"},
	{Kind: "harvest", On: []string{"plot"}, Who: true, Qty: "need", Unit: "crop", Money: "may"},
	{Kind: "watering", On: []string{"plot", "houseplant", "store"}, Who: true, Qty: "may", Unit: "litre"},
	{Kind: "fertilizer", On: []string{"plot", "houseplant"}, Who: true, Qty: "may", Unit: "kg", Product: "may"},
	{Kind: "spray", On: []string{"plot", "houseplant"}, Who: true, Qty: "may", Unit: "kg", Product: "may"},
	{Kind: "weeding", On: []string{"plot"}, Who: true},
	{Kind: "pruning", On: []string{"plot"}, Who: true},
	{Kind: "ploughing", On: []string{"plot"}, Who: true},
	{Kind: "sowing", On: []string{"plot"}, Who: true, Qty: "may", Unit: "count"},
	{Kind: "compost", On: []string{"store"}, Who: true, Qty: "need", Unit: "kg"},
	{Kind: "turning", On: []string{"store"}, Who: true},
	{Kind: "honey", On: []string{"hive"}, Who: true, Qty: "need", Unit: "kg"},
	{Kind: "inspection", On: []string{"hive"}, Who: true},
	{Kind: "feed_bought", On: []string{"farm"}, Qty: "need", Unit: "kg", Item: true, Money: "may"},
	{Kind: "expense", On: []string{"farm", "batch", "animal", "plot", "houseplant", "hive"}, Money: "need", Title: true},
	{Kind: "income", On: []string{"farm", "batch", "animal", "plot", "houseplant", "hive"}, Money: "need", Title: true},
	{Kind: "credit", On: []string{"farm"}, Qty: "need", Unit: "count", Product: "need", Money: "need", Title: true}, // sold, to be paid later
	{Kind: "note", On: []string{"batch", "animal", "plot", "hive", "houseplant", "store"}, Who: true, Title: true},
	{Kind: "reminder", On: []string{"farm", "batch", "animal", "plot", "hive", "houseplant", "store"}, Title: true},
}

// GetSaidKind returns one kind of entry.
func GetSaidKind(kind string) (SaidKind, bool) {
	for _, k := range SaidKinds {
		if k.Kind == kind {
			return k, true
		}
	}
	return SaidKind{}, false
}

// SaidSubject is one thing on the farm an entry can be about.
type SaidSubject struct {
	SaidPick
	Code    string                `json:"code"`
	Species string                `json:"species,omitempty"`
	Kinds   []string              `json:"kinds"`           // the entries that fit it
	Units   []catalog.HarvestUnit `json:"units,omitempty"` // of a crop

	names []string // what it may be called in a sentence
	crop  string
}

func (x SaidSubject) fits(kind string) bool {
	for _, k := range x.Kinds {
		if k == kind {
			return true
		}
	}
	return false
}

// SaidSubjects lists everything on the farm that an entry can be about now.
func (s *Store) SaidSubjects(ctx context.Context, farmID string) ([]SaidSubject, error) {
	out := []SaidSubject{}
	add := func(x SaidSubject, no ...string) {
		skip := map[string]bool{}
		for _, k := range no {
			skip[k] = true
		}
		x.Kinds = []string{}
		for _, k := range SaidKinds {
			for _, on := range k.On {
				if on == x.Type && !skip[k.Kind] {
					x.Kinds = append(x.Kinds, k.Kind)
				}
			}
		}
		out = append(out, x)
	}
	gives := func(species, product string) bool {
		sp, _ := catalog.Get(species)
		for _, p := range sp.Products {
			if p == product {
				return true
			}
		}
		return false
	}
	batches, err := s.ListBatches(ctx, farmID, "", "active", "")
	if err != nil {
		return nil, err
	}
	for _, b := range batches {
		if b.LiveCount <= 0 {
			continue
		}
		var no []string
		if b.Stage == "incubating" { // eggs in the incubator only hatch
			no = []string{"feed", "eggs", "weight", "treatment", "vaccination", "deworming", "death", "sale"}
		} else {
			no = []string{"hatch"}
		}
		if !gives(b.SpeciesID, "eggs") {
			no = append(no, "eggs")
		}
		add(SaidSubject{SaidPick: SaidPick{Type: "batch", ID: b.ID, Name: called(b.Name, b.Tag)}, Code: b.Tag, Species: b.SpeciesID, names: []string{b.Name, b.Tag}}, no...)
	}
	animals, err := s.ListAnimals(ctx, farmID, AnimalFilter{})
	if err != nil {
		return nil, err
	}
	for _, a := range animals {
		if !isActiveStatus(a.Status) {
			continue
		}
		var no []string
		if a.Sex != "female" {
			no = []string{"milk", "heat", "mating", "birth"}
		} else if !gives(a.SpeciesID, "milk") {
			no = []string{"milk"}
		}
		add(SaidSubject{SaidPick: SaidPick{Type: "animal", ID: a.ID, Name: called(a.Nickname, a.Tag)}, Code: a.Tag, Species: a.SpeciesID, names: []string{a.Nickname, a.Tag, a.OwnTag}}, no...)
	}
	plots, err := s.ListPlots(ctx, farmID)
	if err != nil {
		return nil, err
	}
	for _, p := range plots {
		units, err := s.HarvestUnits(ctx, farmID, p)
		if err != nil {
			return nil, err
		}
		title := called(p.Name, p.Code)
		if p.CropName == "" && len(p.Crops) == 0 {
			add(SaidSubject{SaidPick: SaidPick{Type: "plot", ID: p.ID, Name: title}, Code: p.Code, names: []string{p.Name, p.Code}}, "harvest")
			continue
		}
		label := func(crop string) string {
			if crop == "" || strings.Contains(strings.ToLower(title), strings.ToLower(crop)) {
				return title
			}
			return crop + " · " + title
		}
		add(SaidSubject{SaidPick: SaidPick{Type: "plot", ID: p.ID, Name: label(p.CropName)}, Code: p.Code, Units: units[""], names: []string{p.Name, p.Code}, crop: p.CropName})
		for _, c := range p.Crops {
			if c.Status != "harvested" {
				add(SaidSubject{SaidPick: SaidPick{Type: "plot", ID: p.ID, CropID: c.ID, Name: label(c.CropName)}, Code: p.Code, Units: units[c.ID], names: []string{p.Name, p.Code}, crop: c.CropName}, "watering", "expense", "income", "note", "reminder")
			}
		}
	}
	hives, err := s.ListHives(ctx, farmID)
	if err != nil {
		return nil, err
	}
	for _, h := range hives {
		switch h.Status {
		case "dead", "absconded", "merged", "sold", "gone":
			continue
		}
		add(SaidSubject{SaidPick: SaidPick{Type: "hive", ID: h.ID, Name: called(h.Name, h.Code)}, Code: h.Code, names: []string{h.Name, h.Code}})
	}
	plants, err := s.ListHousePlants(ctx, farmID)
	if err != nil {
		return nil, err
	}
	for _, p := range plants {
		if p.Status != "active" && p.Status != "" {
			continue
		}
		add(SaidSubject{SaidPick: SaidPick{Type: "houseplant", ID: p.ID, Name: called(firstOf(p.Nickname, p.Name), p.Code)}, Code: p.Code, names: []string{p.Nickname, p.Code}, crop: p.Name})
	}
	young, err := s.ListPropagations(ctx, farmID)
	if err != nil {
		return nil, err
	}
	for _, p := range young {
		if p.Available > 0 {
			add(SaidSubject{SaidPick: SaidPick{Type: "propagation", ID: p.ID, Name: called(p.Name, p.Code)}, Code: p.Code, names: []string{p.Code}, crop: p.Name})
		}
	}
	stores, err := s.ListStores(ctx, farmID)
	if err != nil {
		return nil, err
	}
	for _, x := range stores {
		var no []string
		if x.Group != "compost" {
			no = []string{"watering", "compost", "turning"}
		}
		add(SaidSubject{SaidPick: SaidPick{Type: "store", ID: x.ID, Name: called(x.Name, x.Code)}, Code: x.Code, names: []string{x.Name, x.Code}}, no...)
	}
	return out, nil
}

// aboutSubjects gives everything an entry of this kind can be about, and what fits the name given for it.
func aboutSubjects(all []SaidSubject, kind, about string) (fit, named []SaidSubject) {
	var exact []SaidSubject
	for _, x := range all {
		if !x.fits(kind) {
			continue
		}
		fit = append(fit, x)
		if about == "" {
			continue
		}
		hit, whole := false, false
		for _, n := range append([]string{x.Code, x.Name, x.crop}, x.names...) {
			n = strings.ToLower(n)
			whole = whole || n == about
			hit = hit || n != "" && (strings.Contains(n, about) || len(n) > 3 && strings.Contains(" "+about+" ", " "+n+" "))
		}
		switch {
		case whole:
			exact = append(exact, x)
		case hit:
			named = append(named, x)
		}
	}
	if len(exact) > 0 {
		named = exact
	}
	return fit, named
}

// subjectList names up to a dozen things, for a question back to the owner.
func subjectList(xs []SaidSubject) string {
	out := []string{}
	for _, x := range xs {
		if len(out) < 12 {
			if strings.Contains(x.Name, x.Code) {
				out = append(out, x.Name)
			} else {
				out = append(out, x.Name+" ("+x.Code+")")
			}
		}
	}
	sort.Strings(out)
	return strings.Join(out, "; ")
}

// onlyNamed is the one thing the words name, by its name or crop, or nil when they name none or fit several equally.
func onlyNamed(xs []SaidSubject, toks []string) *SaidSubject {
	var best *SaidSubject
	top, same := 1, false // one weak word is not enough
	for i, x := range xs {
		score := 0
		for _, n := range x.names {
			score = max(score, namedIn(n, toks))
		}
		score = max(score*2, cropIn(x.crop, toks))
		if score > top {
			best, top, same = &xs[i], score, false
		} else if score == top && best != nil {
			same = true
		}
	}
	if same {
		return nil
	}
	return best
}

// SaidOptions is what a form needs to let an entry be put right: the kinds, everything they can be about, and the feeds.
type SaidOptions struct {
	Kinds    []SaidKind    `json:"kinds"`
	Subjects []SaidSubject `json:"subjects"`
	Items    []SaidPick    `json:"items"`
}

func (s *Store) SaidOptions(ctx context.Context, farmID string) (SaidOptions, error) {
	o := SaidOptions{Kinds: SaidKinds, Items: []SaidPick{}}
	var err error
	if o.Subjects, err = s.SaidSubjects(ctx, farmID); err != nil {
		return o, err
	}
	stock, err := s.ListStock(ctx, farmID)
	for _, it := range stock {
		if it.Kind == "feed" {
			o.Items = append(o.Items, SaidPick{Type: "stock", ID: it.ID, Name: it.Name})
		}
	}
	return o, err
}

// ---------- Crops and products in a sentence ----------

// saidCrops are crop names in Tamil and Hindi, and English words that differ from the crop's name.
var saidCrops = map[string][]string{
	"coconut": {"தேங்கா", "தென்ன", "இளநீர்", "नारियल"}, "banana": {"plantain", "வாழ", "केला", "केले"}, "tomato": {"தக்காளி", "टमाटर"}, "chilli": {"chili", "chilies", "மிளகா", "मिर्च"},
	"brinjal": {"eggplant", "aubergine", "கத்தரி", "கத்திரி", "बैंगन"}, "okra": {"lady", "bhindi", "வெண்ட", "भिंडी"}, "onion": {"வெங்காய", "प्याज"}, "potato": {"உருள", "आलू"},
	"rice": {"paddy", "நெல்", "நெல்லு", "धान", "चावल"}, "maize": {"corn", "மக்காச்சோள", "मक्का"}, "sorghum": {"jowar", "சோளம்", "ज्वार"}, "sugarcane": {"cane", "கரும்பு", "गन्ना", "गन्ने"},
	"groundnut": {"peanut", "நிலக்கடல", "கடல", "मूंगफली"}, "cotton": {"பருத்தி", "कपास"}, "turmeric": {"மஞ்சள்", "हल्दी"}, "mango": {"மாங்கா", "மாம்பழ", "आम"}, "papaya": {"பப்பாளி", "पपीता"},
	"guava": {"கொய்யா", "अमरूद"}, "lemon": {"lime", "எலுமிச்ச", "नींबू", "निंबू"}, "jackfruit": {"பலா", "कटहल"}, "moringa": {"drumstick", "முருங்க", "सहजन"}, "teak": {"தேக்கு", "सागौन"},
	"casuarina": {"சவுக்கு"}, "jasmine": {"மல்லி", "மல்லிக", "चमेली", "मोगरा"}, "marigold": {"செவ்வந்தி", "சாமந்தி", "गेंदा"}, "rose": {"ரோஜா", "गुलाब"}, "watermelon": {"தர்பூச", "तरबूज"},
	"spinach": {"keerai", "palak", "greens", "கீரை", "पालक"}, "cabbage": {"முட்டைகோஸ்", "முட்டைக்கோஸ்", "पत्तागोभी"}, "carrot": {"கேரட்", "गाजर"}, "bean": {"அவரை", "பீன்ஸ்", "सेम"},
	"cucumber": {"வெள்ளரி", "खीरा"}, "pumpkin": {"பூசணி", "कद्दू"}, "coffee": {"காபி", "कॉफी"}, "pepper": {"மிளகு", "काली"}, "millet": {"ragi", "bajra", "கம்பு", "ராகி", "கேழ்வரகு", "बाजरा", "रागी"},
	"cassava": {"tapioca", "மரவள்ளி", "कसावा"}, "bamboo": {"மூங்கில்", "बांस"}, "areca": {"பாக்கு", "सुपारी"}, "cashew": {"முந்திரி", "काजू"}, "pomegranate": {"மாதுள", "अनार"}, "grape": {"திராட்ச", "अंगूर"},
}

var plainCropWords = map[string]bool{"tree": true, "plant": true, "green": true, "red": true, "garden": true, "leaf": true, "country": true, "sweet": true, "field": true, "plot": true, "crop": true, "local": true}

// cropIn is how surely a crop is in the sentence: 2 by its name, 1 by a word for it in another language.
func cropIn(crop string, toks []string) int {
	low := strings.ToLower(crop)
	for _, w := range saidTokens(crop) {
		if len([]rune(w)) >= 3 && !plainCropWords[w] {
			for _, t := range toks {
				if strings.HasPrefix(t, w) || len(w) > 4 && strings.HasSuffix(w, "s") && strings.HasPrefix(t, w[:len(w)-1]) {
					return 2
				}
			}
		}
	}
	for name, words := range saidCrops {
		if !strings.Contains(low, name) {
			known := false
			for _, w := range words {
				known = known || w[0] < 128 && strings.Contains(low, w)
			}
			if !known {
				continue
			}
			words = append([]string{name}, words...)
		}
		if saidHas(toks, words) {
			return 1
		}
	}
	return 0
}

// saidProducts are things put on crops, as they are usually called.
var saidProducts = []struct {
	name  string
	words []string
}{
	{"Vermicompost", []string{"vermi", "மண்புழு", "केंचुआ"}}, {"Neem oil", []string{"neem", "வேப்ப", "नीम"}}, {"Urea", []string{"urea", "யூரியா", "यूरिया"}}, {"DAP", []string{"dap", "டிஏபி", "டி.ஏ.பி", "डीएपी"}},
	{"Potash", []string{"potash", "பொட்டாஷ்", "पोटाश"}}, {"NPK", []string{"npk", "காம்ப்ளக்ஸ்", "एनपीके"}}, {"Compost", []string{"compost", "கம்போஸ்ட்", "कम्पोस्ट", "कंपोस्ट"}},
	{"Panchagavya", []string{"panchaga", "பஞ்சகவ்ய", "पंचगव्य"}}, {"Jeevamrutham", []string{"jeeva", "ஜீவாமிர்", "जीवामृत"}}, {"Farmyard manure", []string{"dung", "manure", "சாணம்", "சாணி", "தொழுவுரம்", "गोबर"}},
}

// saidUnitWords are the names of harvest units in a sentence, when they differ from the unit's own.
var saidUnitWords = map[string][]string{
	"bunches": {"தார்", "குலை", "கட்டு", "गुच्छ", "घौद"}, "tonnes": {"ton", "டன்", "टन"}, "quintals": {"குவிண்டால்", "க்விண்டால்", "क्विंटल", "कुंतल"}, "bags": {"sack", "மூட்ட", "बोरी", "बोरा", "बैग"},
	"nuts": {"காய்", "தேங்கா", "coconut", "नारियल"}, "tender coconuts": {"tender", "இளநீர்", "डाभ"}, "fruits": {"பழம்", "பழங்", "காய்", "फल"}, "crates": {"box", "பெட்டி", "கிரேட்", "पेटी", "क्रेट"},
	"bundles": {"கட்டு", "गट्ठर", "बंडल"}, "poles": {"கம்பு", "கம்பம்", "बल्ली"}, "logs": {"மரக்கட்ட", "लट्ठ"}, "leaves": {"leaf", "இலை", "पत्ते", "पत्ता"},
}

// harvestUnit is the unit said right after a number, among those the crop is counted in; the usual one when none is said.
func harvestUnit(toks []string, n saidNumber, units []catalog.HarvestUnit) (string, float64) {
	if n.unit == "kg" || n.unit == "g" {
		return "kg", 1000
	}
	after := toks[min(n.to, len(toks)):min(n.to+2, len(toks))]
	for pass := 0; pass < 2; pass++ {
		for _, u := range units {
			words := saidUnitWords[u.Label]
			if pass == 0 {
				words = []string{strings.TrimSuffix(u.Label, "s")}
				if strings.HasSuffix(u.Label, "ches") {
					words = []string{strings.TrimSuffix(u.Label, "es")}
				}
			}
			if saidHas(after, words) {
				return u.Label, float64(u.Grams)
			}
		}
	}
	for label, words := range saidUnitWords { // a unit this crop isn't usually counted in
		if label != "nuts" && label != "fruits" && label != "tender coconuts" && saidHas(after, append([]string{strings.TrimSuffix(label, "s")}, words...)) {
			switch label {
			case "tonnes":
				return label, 1_000_000
			case "quintals":
				return label, 100_000
			}
			return label, 0
		}
	}
	if len(units) > 0 {
		return units[0].Label, float64(units[0].Grams)
	}
	return "kg", 1000
}

// saidProduct is the medicine, vaccine or fertilizer named in the sentence, or "".
func (s *Store) saidProduct(ctx context.Context, farmID, kind, species string, toks []string) (string, error) {
	best, name := 0, ""
	try := func(n string, words ...string) {
		score := namedIn(n, toks)
		if score < 2 && len(words) > 0 && saidHas(toks, words) {
			score = 2
		}
		if score > best && score > 1 { // a medicine is never guessed by its sound
			best, name = score, n
		}
	}
	switch kind {
	case "vaccination":
		_, list, err := s.FarmVaccines(ctx, farmID)
		if err != nil {
			return "", err
		}
		for _, v := range list {
			if species == "" || v.ForSpecies(species) {
				try(v.Name)
				if name == "" && namedIn(v.Disease, toks) > 1 {
					best, name = 1, v.Name
				}
			}
		}
		fallthrough
	case "treatment", "deworming":
		products, err := s.ListHealthProducts(ctx, farmID)
		if err != nil {
			return "", err
		}
		for _, p := range products {
			if species == "" || p.SpeciesID == "" || p.SpeciesID == species {
				try(p.Name)
			}
		}
	case "fertilizer", "spray":
		for _, p := range saidProducts {
			try(p.name, p.words...)
			if name != "" {
				break
			}
		}
	}
	return name, nil
}

// ---------- An entry given in parts, by an assistant ----------

// LogParts is an entry as an assistant gives it: the thing by name, and amounts as the owner said them.
type LogParts struct {
	Kind, About, Unit, Product, Text, Date string
	Qty                                    float64
	AmountMinor                            int64
}

// DraftLog turns the parts into a draft to look at and save with SaveSaid. Nothing is saved. What is unclear is refused
// with the choices, so that the owner can be asked.
func (s *Store) DraftLog(ctx context.Context, farmID string, in LogParts) (Said, error) {
	d := Said{Kind: in.Kind, Qty: in.Qty, Product: strings.TrimSpace(in.Product), AmountMinor: in.AmountMinor, Date: in.Date, Text: strings.TrimSpace(in.Text), Needs: []string{}, Subjects: []SaidPick{}, Items: []SaidPick{}}
	k, ok := GetSaidKind(in.Kind)
	if !ok {
		return d, Invalid("unknown kind of entry %q", in.Kind)
	}
	all, err := s.SaidSubjects(ctx, farmID)
	if err != nil {
		return d, err
	}
	about := strings.ToLower(strings.TrimSpace(in.About))
	if k.Item { // the feed is named in product, who ate it in about
		stock, err := s.ListStock(ctx, farmID)
		if err != nil {
			return d, err
		}
		var exact, part, names []string
		ids := map[string]string{}
		for _, it := range stock {
			if it.Kind != "feed" {
				continue
			}
			names, ids[it.Name] = append(names, it.Name), it.ID
			switch low, want := strings.ToLower(it.Name), strings.ToLower(d.Product); {
			case low == want:
				exact = append(exact, it.Name)
			case want != "" && (strings.Contains(low, want) || strings.Contains(want, low)):
				part = append(part, it.Name)
			}
		}
		if len(exact) == 0 {
			exact = part
		}
		if d.Product == "" && len(names) == 1 {
			exact = names
		}
		if len(exact) != 1 {
			if len(names) == 0 {
				return d, Invalid("no feed is listed on the farm yet; add it in the app first")
			}
			return d, Invalid("give the feed in product, one of: %s", strings.Join(names[:min(len(names), 12)], "; "))
		}
		d.ItemID, d.ItemName, d.Product = ids[exact[0]], exact[0], ""
	}
	fit, part := aboutSubjects(all, d.Kind, about)
	list := subjectList
	var on *SaidSubject
	switch {
	case about != "" && len(part) == 1:
		on = &part[0]
	case about != "" && len(part) > 1:
		return d, Invalid("%q fits several: %s. Ask the owner which one", in.About, list(part))
	case about != "" && !k.Who && (about == "farm" || about == "the farm"):
	case about != "" && len(fit) == 0:
		return d, Invalid("nothing on the farm can have an entry of this kind")
	case about != "":
		return d, Invalid("nothing that can have this entry is called %q. It can be: %s", in.About, list(fit))
	case k.Who && len(fit) == 1:
		on = &fit[0]
	case k.Who && len(fit) == 0:
		return d, Invalid("nothing on the farm can have an entry of this kind")
	case k.Who:
		return d, Invalid("say in about which one, one of: %s", list(fit))
	case about == "" && (d.Kind == "expense" || d.Kind == "income"): // "transport of the coconuts" belongs to the coconut plot
		on = onlyNamed(fit, saidTokens(d.Text))
	}
	if on != nil {
		d.SubjectType, d.SubjectID, d.SubjectName, d.CropID = on.Type, on.ID, on.Name, on.CropID
	}
	if k.Qty == "need" && d.Qty <= 0 {
		if d.SubjectType != "animal" || d.Kind != "death" && d.Kind != "sale" {
			return d, Invalid("give the amount")
		}
		d.Qty = 1
	}
	if k.Qty == "" && d.Qty > 0 {
		return d, Invalid("this kind of entry has no amount; put it in text")
	}
	if k.Product == "need" && d.Product == "" {
		return d, Invalid("give the medicine or vaccine in product: ask the owner its name")
	}
	if k.Money == "need" && d.AmountMinor <= 0 {
		return d, Invalid("give the money")
	}
	if k.Money == "" && d.AmountMinor > 0 {
		return d, Invalid("this kind of entry has no money; add an expense or income for it")
	}
	if k.Title {
		if d.Title = d.Text; d.Title == "" {
			return d, Invalid("give the words in text")
		}
	}
	switch toks := saidTokens(d.Text); {
	case d.Kind == "expense":
		d.Category = expenseCategory(toks)
	case d.Kind != "income":
	case saidHas(toks, saidWords["eggs"]):
		d.Category = "eggs"
	case saidHas(toks, saidWords["milk"]):
		d.Category = "milk"
	case saidHas(toks, saidWords["honey"]) || d.SubjectType == "hive":
		d.Category = "honey"
	case d.SubjectType == "plot":
		d.Category = "crop_sale"
	default:
		d.Category = "other"
	}
	unit := strings.ToLower(strings.TrimSpace(in.Unit))
	switch {
	case k.Item:
		d.Unit = "kg"
		if u := unitOf(unit); u == "bag" {
			d.Unit = "bag"
		} else if u == "g" {
			d.Qty /= 1000
		} else if unit != "" && u != "kg" {
			return d, Invalid("unit must be kg or bag")
		}
	case k.Unit == "crop":
		d.Unit, d.UnitG = harvestUnit([]string{"1", unit}, saidNumber{v: 1, to: 1, unit: unitOf(unit)}, on.Units)
		if unit != "" {
			known := false
			for _, u := range on.Units {
				if strings.EqualFold(u.Label, unit) {
					d.Unit, d.UnitG, known = u.Label, float64(u.Grams), true
				}
			}
			if g := unitOf(unit) == "g"; g {
				d.Qty /= 1000
			} else if !known && d.Unit == on.Units[0].Label && !saidHas([]string{unit}, append(saidUnitWords[d.Unit], strings.TrimSuffix(d.Unit, "s"))) && unitOf(unit) != "kg" {
				d.Unit, d.UnitG = unit, 0
			}
		}
	case k.Unit == "kg" && unit != "":
		switch unitOf(unit) {
		case "g":
			d.Qty /= 1000
		case "kg":
		case "litre":
			if d.Kind != "fertilizer" && d.Kind != "spray" {
				return d, Invalid("unit must be kg")
			}
		default:
			return d, Invalid("unit must be kg")
		}
		d.Unit = "kg"
	default:
		if want := unitOf(unit); want != "" && want != k.Unit {
			return d, Invalid("this entry is counted in %s", map[string]string{"litre": "litres", "eggs": "eggs"}[k.Unit]+map[bool]string{true: "numbers", false: ""}[k.Unit == "count"])
		}
		d.Unit = k.Unit
	}
	if (k.Unit == "count" || k.Unit == "eggs") && d.Qty != math.Trunc(d.Qty) {
		return d, Invalid("the amount must be a whole number")
	}
	return d, s.checkSaidDay(farmID, &d)
}

func (s *Store) checkSaidDay(farmID string, d *Said) error {
	if d.Date == "" {
		d.Date = s.today(farmID)
	}
	if _, err := ParseDate(d.Date); err != nil {
		return err
	}
	if d.Kind != "reminder" && d.Date > s.today(farmID) {
		return Invalid("the date can't be in the future")
	}
	return nil
}

// saveSaidMore saves the kinds beyond the first eight.
func (s *Store) saveSaidMore(ctx context.Context, farmID, userID, currency string, d Said, event func(string, map[string]any) error) error {
	said := ""
	if d.Text != "" {
		said = "Said: " + clipRunes(d.Text, 200)
	}
	k, ok := GetSaidKind(d.Kind)
	if !ok {
		return fmt.Errorf("%w", Invalid("choose what to record"))
	}
	if d.SubjectID == "" && k.Who {
		return Invalid("choose which one it was")
	}
	on := len(k.On) == 0 || d.SubjectID == ""
	for _, t := range k.On {
		on = on || t == d.SubjectType
	}
	if !on {
		return Invalid("that kind of entry doesn't fit the one chosen")
	}
	if d.Qty < 0 || d.AmountMinor < 0 || k.Qty == "need" && d.Qty <= 0 {
		return Invalid("enter how much")
	}
	d.Product = clipRunes(strings.TrimSpace(d.Product), 120)
	if k.Product == "need" && d.Product == "" {
		return Invalid("enter the name of the medicine or vaccine")
	}
	plot := func(typ string, data map[string]any) error {
		if d.CropID != "" {
			data["plot_crop_id"] = d.CropID
		}
		if d.Product != "" {
			data["product"] = d.Product
		}
		_, err := s.AddPlotLog(ctx, farmID, userID, currency, PlotLog{PlotID: d.SubjectID, Type: typ, Date: d.Date, Data: data, Notes: said})
		return err
	}
	pot := func(typ string) error {
		data := map[string]any{}
		if d.Product != "" {
			data["product"] = d.Product
		}
		_, err := s.AddHousePlantLog(ctx, farmID, userID, currency, HousePlantLog{HousePlantID: d.SubjectID, Type: typ, Date: d.Date, Data: data, Notes: said})
		return err
	}
	heap := func(typ string, kg float64) error {
		_, err := s.AddStoreLog(ctx, farmID, userID, currency, StoreLog{StoreID: d.SubjectID, Type: typ, Date: d.Date, QtyKg: kg, Notes: said})
		return err
	}
	hive := func(typ string, data map[string]any) error {
		_, err := s.AddHiveLog(ctx, farmID, userID, currency, HiveLog{HiveID: d.SubjectID, Type: typ, Date: d.Date, Data: data, Notes: said})
		return err
	}
	amount := func(key string) map[string]any {
		if d.Qty > 0 {
			return map[string]any{key: d.Qty}
		}
		return map[string]any{}
	}
	switch d.Kind {
	case "treatment", "deworming", "vaccination":
		if d.SubjectType == "hive" {
			return hive("treatment", map[string]any{"product": d.Product})
		}
		species := ""
		all, err := s.SaidSubjects(ctx, farmID)
		if err != nil {
			return err
		}
		for _, x := range all {
			if x.Type == d.SubjectType && x.ID == d.SubjectID {
				species = x.Species
			}
		}
		// A medicine the farm has listed brings its days without milk, meat or eggs.
		products, err := s.ListHealthProducts(ctx, farmID)
		if err != nil {
			return err
		}
		id := ""
		for _, p := range products {
			if strings.EqualFold(p.Name, d.Product) && (p.SpeciesID == "" || p.SpeciesID == species) {
				id = p.ID
			}
		}
		if d.Kind == "vaccination" {
			_, list, err := s.FarmVaccines(ctx, farmID)
			if err != nil {
				return err
			}
			for _, v := range list {
				if strings.EqualFold(v.Name, d.Product) && v.ForSpecies(species) { // so that the schedule counts it
					_, err := s.RecordVaccination(ctx, farmID, userID, currency, v.ID, d.Date, id, said, []string{d.SubjectType + "|" + d.SubjectID})
					return err
				}
			}
		}
		data := map[string]any{"product_name": d.Product}
		if id != "" {
			data["product_id"] = id
		}
		return event(d.Kind, data)
	case "sick":
		return event("status", map[string]any{"status": "sick"})
	case "heat":
		return event("heat", map[string]any{})
	case "mating":
		return event("service", map[string]any{})
	case "birth":
		return event("birth", map[string]any{"alive": d.Qty})
	case "hatch":
		return event("hatch", map[string]any{"count": d.Qty})
	case "sale":
		if d.SubjectType == "propagation" {
			_, err := s.SellPropagation(ctx, farmID, userID, currency, d.SubjectID, int(math.Round(d.Qty)), d.AmountMinor, d.Date, "")
			return err
		}
		data := map[string]any{}
		if d.SubjectType == "batch" {
			data["count"] = d.Qty
		}
		if d.AmountMinor > 0 {
			data["price_minor"] = float64(d.AmountMinor)
		}
		return event("sale", data)
	case "harvest":
		data := map[string]any{"qty": d.Qty, "unit": d.Unit}
		if d.UnitG > 0 {
			data["unit_g"] = d.UnitG
		}
		if d.AmountMinor > 0 {
			data["price_minor"] = float64(d.AmountMinor)
		}
		return plot("harvest", data)
	case "watering":
		switch d.SubjectType {
		case "houseplant":
			return pot("water")
		case "store":
			return heap("water", 0)
		}
		return plot("watering", amount("litres"))
	case "fertilizer":
		if d.SubjectType == "houseplant" {
			return pot("feed")
		}
		return plot("fertilizer", amount("kg"))
	case "spray":
		if d.SubjectType == "houseplant" {
			return pot("pest")
		}
		return plot("spray", amount("kg"))
	case "credit":
		if d.Title == "" || d.Title == d.Text || d.AmountMinor <= 0 {
			return Invalid("enter who took it and what they owe")
		}
		o := Order{Customer: d.Title, Item: d.Product, Category: saidSaleCategory(d.Product), Qty: d.Qty, AmountMinor: d.AmountMinor, DueOn: d.Date, Notes: said}
		if o.Unit = "kg"; o.Category == "milk" {
			o.Unit = "litres"
		} else if o.Category != "crop_sale" && o.Category != "honey" && o.Category != "other" {
			o.Unit = ""
		}
		o, err := s.SaveOrder(ctx, farmID, userID, o)
		if err != nil {
			return err
		}
		_, err = s.SetOrderStatus(ctx, farmID, userID, o.ID, "delivered", d.Date)
		return err
	case "sowing":
		p, err := s.GetPlot(ctx, farmID, d.SubjectID)
		if err != nil {
			return err
		}
		tree := p.TreeCrop && d.CropID == ""
		for _, c := range p.Crops {
			tree = tree || c.ID == d.CropID && c.TreeCrop
		}
		if tree && d.Qty >= 1 && d.Qty == math.Trunc(d.Qty) {
			return plot(treeLog, map[string]any{"change": "planted", "count": d.Qty})
		}
		return plot(d.Kind, map[string]any{})
	case "weeding", "pruning", "ploughing":
		return plot(d.Kind, map[string]any{})
	case "compost":
		return heap("harvest", d.Qty)
	case "turning":
		return heap("turn", 0)
	case "honey":
		return hive("harvest", map[string]any{"honey_kg": d.Qty})
	case "inspection":
		return hive("inspection", map[string]any{})
	case "feed_bought":
		if d.ItemID == "" {
			return Invalid("choose the feed")
		}
		m := StockMove{ItemID: d.ItemID, Direction: "in", Date: d.Date, CostMinor: d.AmountMinor, Note: said}
		if d.Unit == "bag" {
			m.Qty = d.Qty
		} else {
			m.Kg = d.Qty
		}
		_, err := s.MoveStock(ctx, farmID, userID, currency, m)
		return err
	case "note":
		_, err := s.AddWrittenNote(ctx, farmID, userID, WrittenNote{SubjectType: d.SubjectType, SubjectID: d.SubjectID, Text: d.Title})
		return err
	}
	return fmt.Errorf("%w", Invalid("choose what to record"))
}
