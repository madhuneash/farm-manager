package catalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
)

//go:embed cropfacts.json
var cropFactsRaw []byte

// CropInfo is what is known about a plant grown as a crop: enough to place its harvest and to tell whether it
// gets on with another crop in the same field. It comes from the built-in list, a web look-up, the AI helper
// or the farmer.
type CropInfo struct {
	ID              string   `json:"id,omitempty"` // in the built-in list
	Name            string   `json:"name"`
	Aliases         []string `json:"aliases,omitempty"`
	Scientific      string   `json:"scientific,omitempty"`
	Family          string   `json:"family,omitempty"`
	Icon            string   `json:"icon,omitempty"`
	Category        string   `json:"category,omitempty"`
	Kind            string   `json:"kind,omitempty"`               // annual | perennial | timber
	FirstHarvest    int      `json:"first_harvest_days,omitempty"` // from planting
	HarvestEvery    int      `json:"harvest_every_days,omitempty"` // perennials, after the first
	RotationYears   []int    `json:"rotation_years,omitempty"`     // timber: felled at this age
	Spacing         string   `json:"spacing,omitempty"`
	TempC           []int    `json:"temp_c,omitempty"`
	Water           string   `json:"water,omitempty"` // low | medium | high | flooded
	Sun             string   `json:"sun,omitempty"`   // full | part | shade
	HeightM         float64  `json:"height_m,omitempty"`
	Legume          bool     `json:"legume,omitempty"`
	HoldsBackOthers bool     `json:"holds_back_others,omitempty"` // its roots or leaves stunt neighbours
	Soil            string   `json:"soil,omitempty"`
	About           string   `json:"about,omitempty"`
	Tips            []string `json:"tips,omitempty"`
	Sources         []string `json:"sources,omitempty"`
	Origin          string   `json:"origin,omitempty"` // guide | web | ai | farmer
	Verified        bool     `json:"verified,omitempty"`
	Tree            bool     `json:"tree,omitempty"` // counted one by one on the farm; worked out by IsTree
}

type cropPair struct {
	A, B, Level, Rows, Note, Source string
}

var (
	cropInfos   []CropInfo // every plant of the built-in list, catalog crops included
	cropInfoIdx = map[string]int{}
	cropPairs   = map[string]cropPair{}
)

func loadCropFacts() {
	var book struct {
		Crops []CropInfo `json:"crops"`
		Pairs []cropPair `json:"pairs"`
	}
	if err := json.Unmarshal(cropFactsRaw, &book); err != nil {
		panic(fmt.Sprintf("catalog: bad cropfacts.json: %v", err))
	}
	for _, i := range book.Crops {
		i.Origin = "guide"
		if c, ok := cropByID[i.ID]; ok {
			i.Name, i.Icon, i.Category, i.Verified, i.Sources = c.Name, c.Icon, c.Category, c.Verified, c.Sources
			i.Kind, i.FirstHarvest, i.HarvestEvery = "annual", c.Duration(), c.CycleDays
			if c.Perennial {
				i.Kind = "perennial"
			}
			i.TempC = []int{int(c.TempC[0]), int(c.TempC[1])}
			i.Tips = c.StageTips
		}
		i.Tree = IsTree(i)
		cropInfoIdx[i.ID] = len(cropInfos)
		cropInfos = append(cropInfos, i)
	}
	for n := range crops {
		if i, ok := cropInfoIdx[crops[n].ID]; ok {
			crops[n].Tree = cropInfos[i].Tree
		}
	}
	for _, p := range book.Pairs {
		cropPairs[pairKey(p.A, p.B)] = p
	}
}

func pairKey(a, b string) string {
	if a > b {
		a, b = b, a
	}
	return a + "+" + b
}

// IsTree says whether a crop is counted plant by plant: timber, and fruit and other lasting plants of a tree's or vine's size.
func IsTree(i CropInfo) bool {
	if GrassUse(i.Name) != "" {
		return false
	}
	switch i.Kind {
	case "timber", "": // of a name the farmer typed nothing more is known, so it may be a tree
		return true
	case "perennial":
		return i.HeightM == 0 || i.HeightM >= 1.5 && i.ID != "napier" && i.ID != "cardamom" && !strings.EqualFold(i.Name, "cardamom")
	}
	return i.ID == "banana" || i.ID == "papaya" || i.ID == "moringa"
}

// GetCropInfo returns the facts of one plant of the built-in list.
func GetCropInfo(id string) (CropInfo, bool) {
	i, ok := cropInfoIdx[id]
	if !ok {
		return CropInfo{}, false
	}
	return cropInfos[i], true
}

// CropInfos returns every plant of the built-in list, by name.
func CropInfos() []CropInfo {
	out := append([]CropInfo{}, cropInfos...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// FindCrops searches the built-in list by common, local or scientific name, best matches first.
func FindCrops(q string) []CropInfo {
	q = strings.ToLower(strings.TrimSpace(q))
	if len([]rune(q)) < 2 {
		return nil
	}
	type hit struct {
		i    CropInfo
		rank int
	}
	var hits []hit
	for _, c := range cropInfos {
		best := 9
		for _, n := range append([]string{c.Name, c.Scientific, strings.ReplaceAll(c.ID, "_", " ")}, c.Aliases...) {
			n = strings.ToLower(n)
			r := 9
			switch {
			case n == q:
				r = 0
			case strings.HasPrefix(n, q):
				r = 1
			case strings.Contains(" "+strings.NewReplacer("(", " ", "/", " ", ",", " ").Replace(n), " "+q):
				r = 2
			case len(q) >= 4 && strings.Contains(n, q):
				r = 3
			}
			if r < best {
				best = r
			}
		}
		if best < 9 {
			hits = append(hits, hit{c, best})
		}
	}
	sort.SliceStable(hits, func(a, b int) bool {
		if hits[a].rank != hits[b].rank {
			return hits[a].rank < hits[b].rank
		}
		return hits[a].i.Name < hits[b].i.Name
	})
	var out []CropInfo
	for _, h := range hits {
		if out = append(out, h.i); len(out) == 6 {
			break
		}
	}
	return out
}

// CleanCropInfo bounds what came from the web, the AI helper or a form.
func CleanCropInfo(i CropInfo) CropInfo {
	clip := func(s string, n int) string {
		r := []rune(strings.TrimSpace(s))
		if len(r) > n {
			r = r[:n]
		}
		return string(r)
	}
	oneOf := func(v string, ok ...string) string {
		v = strings.ToLower(strings.TrimSpace(v))
		for _, o := range ok {
			if v == o {
				return v
			}
		}
		return ""
	}
	bound := func(v, max int) int {
		if v < 0 || v > max {
			return 0
		}
		return v
	}
	list := func(in []string, n, size int) []string {
		var out []string
		for _, s := range in {
			if s = clip(s, size); s != "" && len(out) < n {
				out = append(out, s)
			}
		}
		return out
	}
	i.Name, i.Scientific, i.Family = clip(i.Name, 60), clip(i.Scientific, 120), clip(i.Family, 60)
	i.Icon, i.Spacing, i.Soil, i.About = clip(i.Icon, 8), clip(i.Spacing, 80), clip(i.Soil, 160), clip(i.About, 600)
	i.Category = oneOf(i.Category, "cereal", "pulse", "vegetable", "fruit", "oilseed", "cash", "spice", "fodder", "timber", "plantation", "flower", "tuber", "medicinal", "other")
	i.Kind = oneOf(i.Kind, "annual", "perennial", "timber")
	i.Water, i.Sun = oneOf(i.Water, "low", "medium", "high", "flooded"), oneOf(i.Sun, "full", "part", "shade")
	i.Origin = oneOf(i.Origin, "guide", "web", "ai", "farmer")
	i.FirstHarvest, i.HarvestEvery = bound(i.FirstHarvest, 120*365), bound(i.HarvestEvery, 3650)
	if len(i.RotationYears) != 2 || i.RotationYears[0] < 1 || i.RotationYears[1] < i.RotationYears[0] || i.RotationYears[1] > 150 {
		i.RotationYears = nil
	}
	if i.Kind == "timber" && i.FirstHarvest == 0 && i.RotationYears != nil {
		i.FirstHarvest = i.RotationYears[0] * 365
	}
	if len(i.TempC) != 2 || i.TempC[0] < -20 || i.TempC[1] > 60 || i.TempC[1] <= i.TempC[0] {
		i.TempC = nil
	}
	if !(i.HeightM > 0) || i.HeightM > 120 {
		i.HeightM = 0
	}
	if strings.EqualFold(i.Family, "Fabaceae") || strings.EqualFold(i.Family, "Leguminosae") {
		i.Legume = true
	}
	i.Aliases, i.Tips = list(i.Aliases, 8, 60), list(i.Tips, 6, 240)
	var src []string
	for _, u := range i.Sources {
		if (strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://")) && len(u) < 500 && len(src) < 6 {
			src = append(src, u)
		}
	}
	i.Sources = src
	if i.Origin != "guide" {
		i.Verified = false
	}
	i.Tree = IsTree(i)
	return i
}

// Crop turns the facts into the shape the plan is built from. ok is false when the time to harvest isn't known.
func (i CropInfo) Crop() (Crop, bool) {
	if i.FirstHarvest < 10 {
		return Crop{}, false
	}
	d := float64(i.FirstHarvest)
	a, b, m := int(d*0.2), int(d*0.3), int(d*0.33)
	c := Crop{ID: "custom", Name: i.Name, Icon: i.Icon, Category: i.Category, Legume: i.Legume, Perennial: i.Kind == "perennial", Flooded: i.Water == "flooded",
		Kc: [3]float64{0.5, 1.0, 0.75}, StageDays: [4]int{a, b, m, i.FirstHarvest - a - b - m}, TempC: [2]float64{15, 38}, Sources: i.Sources,
		StageTips: []string{"Keep the soil moist while the crop establishes.", "Weed regularly while plants grow.", "Flowering and fruit set need steady water.", "Reduce watering as the crop matures."}}
	if c.Icon == "" {
		c.Icon = "🌱"
	}
	switch i.Water {
	case "low":
		c.Kc = [3]float64{0.4, 0.8, 0.5}
	case "high", "flooded":
		c.Kc = [3]float64{0.6, 1.15, 0.95}
	}
	if i.Kind == "perennial" {
		c.CycleDays = i.HarvestEvery
	}
	if i.Kind == "timber" {
		c.StageTips = []string{"Water young trees through the first dry season and keep them weed-free.", "Prune side branches for a straight trunk.", "Thin out weak trees so the rest grow thick.", "Ask the forest department about felling and transport rules before you sell."}
	}
	if len(i.TempC) == 2 {
		c.TempC = [2]float64{float64(i.TempC[0]), float64(i.TempC[1])}
	}
	return c, true
}

// MixReason is one thing that speaks for or against two crops in one field. Text is Key with Args filled in;
// apps translate the Key.
type MixReason struct {
	Kind string   `json:"kind"` // good | caution | avoid | info
	Text string   `json:"text"`
	Key  string   `json:"key"`
	Args []string `json:"args,omitempty"`
}

// Mix says how two crops get on in the same field.
type Mix struct {
	A       string      `json:"a"`
	B       string      `json:"b"`
	Level   string      `json:"level"` // good | ok | caution | avoid | unknown
	Reasons []MixReason `json:"reasons"`
	Sources []string    `json:"sources,omitempty"`
}

var waterStep = map[string]int{"low": 1, "medium": 2, "high": 3, "flooded": 4}

// CheckMix compares two crops: advised pairs first, then water, light, warmth, family, height and timing.
func CheckMix(a, b CropInfo) Mix {
	m := Mix{A: a.Name, B: b.Name, Reasons: []MixReason{}}
	has := map[string]bool{}
	add := func(kind, key string, args ...string) {
		text := key
		for _, x := range args {
			text = strings.Replace(text, "%s", x, 1)
		}
		m.Reasons = append(m.Reasons, MixReason{Kind: kind, Text: text, Key: key, Args: args})
		has[kind] = true
	}
	pair, known := cropPairs[pairKey(a.ID, b.ID)]
	if a.ID == "" || b.ID == "" {
		known = false
	}
	if known {
		if pair.Level == "avoid" {
			add("avoid", pair.Note)
		} else {
			add("good", "An intercrop advised by the state agricultural university.")
			if pair.Rows != "" {
				add("info", "Rows of %s to %s: %s.", cropName(pair.A), cropName(pair.B), pair.Rows)
			}
			if pair.Note != "" {
				add("info", pair.Note)
			}
		}
		m.Sources = append(m.Sources, pair.Source)
	}
	if (a.Family == "" && a.Water == "" && a.Sun == "") || (b.Family == "" && b.Water == "" && b.Sun == "") {
		add("info", "Too little is known about one of these crops to compare them. Look up its details first, or ask your agriculture office.")
		m.Level = "unknown"
		return m
	}
	flood := func(i CropInfo) bool { return i.Water == "flooded" }
	if flood(a) != flood(b) {
		wet, dry := a, b
		if flood(b) {
			wet, dry = b, a
		}
		add("avoid", "%s stands in water, which rots the roots of %s.", wet.Name, dry.Name)
	} else if wa, wb := waterStep[a.Water], waterStep[b.Water]; wa > 0 && wb > 0 && (wa-wb >= 2 || wb-wa >= 2) {
		thirsty, dry := a, b
		if wb > wa {
			thirsty, dry = b, a
		}
		add("caution", "%s needs much more water than %s: water them separately.", thirsty.Name, dry.Name)
	}
	if len(a.TempC) == 2 && len(b.TempC) == 2 {
		if lo, hi := max(a.TempC[0], b.TempC[0]), min(a.TempC[1], b.TempC[1]); hi-lo < 5 {
			add("avoid", "They like different weather, so one of them will do badly.")
		}
	}
	for _, x := range [][2]CropInfo{{a, b}, {b, a}} {
		if x[0].HoldsBackOthers {
			add("caution", "%s holds back plants growing close to it.", x[0].Name)
		}
	}
	same := a.Scientific != "" && strings.EqualFold(a.Scientific, b.Scientific)
	switch {
	case same || (a.Family != "" && strings.EqualFold(a.Family, b.Family) && !a.Legume):
		add("caution", "Both are from the same plant family (%s), so pests and diseases pass between them.", a.Family)
	case a.Legume != b.Legume:
		leg, other := a, b
		if b.Legume {
			leg, other = b, a
		}
		if leg.Family != "" && other.Family != "" {
			add("good", "%s fixes nitrogen in the soil, which helps %s.", leg.Name, other.Name)
		}
	}
	tall, short := a, b
	if b.HeightM > a.HeightM {
		tall, short = b, a
	}
	if short.HeightM > 0 && tall.HeightM >= 1.5 && tall.HeightM >= 2*short.HeightM {
		if short.Sun == "part" || short.Sun == "shade" {
			add("good", "%s grows well in the light shade of %s.", short.Name, tall.Name)
		} else if tall.Kind == "timber" || tall.HeightM >= 5 {
			add("caution", "%s needs full sun: grow it only in the first years, before %s closes over it.", short.Name, tall.Name)
		} else {
			add("caution", "%s will shade %s: leave wide rows and run them north to south.", tall.Name, short.Name)
		}
	} else if a.HeightM >= 1.5 && b.HeightM >= 1.5 {
		add("caution", "Both grow tall and compete for light: give each its own strip.")
	}
	quick, slow := a, b
	if b.FirstHarvest < a.FirstHarvest {
		quick, slow = b, a
	}
	if quick.FirstHarvest > 0 && float64(quick.FirstHarvest) <= 0.6*float64(slow.FirstHarvest) {
		add("good", "%s is harvested well before %s needs the space.", quick.Name, slow.Name)
	}
	switch {
	case known:
		m.Level = pair.Level
	case has["avoid"]:
		m.Level = "avoid"
	case has["caution"]:
		m.Level = "caution"
	case has["good"]:
		m.Level = "good"
	default:
		m.Level = "ok"
		add("info", "No known problem between these two.")
	}
	rank := map[string]int{"avoid": 0, "caution": 1, "good": 2, "info": 3}
	if m.Level == "good" {
		rank = map[string]int{"good": 0, "info": 1, "caution": 2, "avoid": 3}
	}
	sort.SliceStable(m.Reasons, func(i, j int) bool { return rank[m.Reasons[i].Kind] < rank[m.Reasons[j].Kind] })
	return m
}

func cropName(id string) string {
	i, _ := GetCropInfo(id)
	return i.Name
}

// HarvestText is the time to the first harvest in words: "70 days", "4 years", "40 to 80 years".
func (i CropInfo) HarvestText() string {
	if len(i.RotationYears) == 2 {
		return fmt.Sprintf("%d to %d years", i.RotationYears[0], i.RotationYears[1])
	}
	if i.FirstHarvest >= 730 {
		return fmt.Sprintf("about %.0f years", math.Round(float64(i.FirstHarvest)/365))
	}
	return fmt.Sprintf("%d days", i.FirstHarvest)
}
