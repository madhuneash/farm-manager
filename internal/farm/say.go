package farm

import (
	"context"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/madhuneash/farm-manager/internal/catalog"
	"github.com/madhuneash/farm-manager/internal/geo"
)

// Spoken entries: "Hill flock ate 5 kg today", "இன்று 20 முட்டை", "कल 3 लीटर दूध". A sentence is turned into a draft by
// plain rules, on the device and without the internet; the farmer sees it and saves it.

// Said is what one sentence was understood to mean.
type Said struct {
	Text        string     `json:"text"`
	Kind        string     `json:"kind"` // one of SaidKinds, or ""
	SubjectType string     `json:"subject_type"`
	SubjectID   string     `json:"subject_id"`
	SubjectName string     `json:"subject_name"`
	CropID      string     `json:"crop_id"` // one of the further crops in a plot
	ItemID      string     `json:"item_id"` // the feed
	ItemName    string     `json:"item_name"`
	Qty         float64    `json:"qty"`
	Unit        string     `json:"unit"`
	UnitG       float64    `json:"unit_g"`  // about what one weighs, for a harvest that is counted
	Product     string     `json:"product"` // medicine, vaccine, fertilizer or spray
	AmountMinor int64      `json:"amount_minor"`
	Category    string     `json:"category"`
	Title       string     `json:"title"` // of a reminder
	Date        string     `json:"date"`
	Needs       []string   `json:"needs"` // kind | qty | amount | subject | item | product | title
	Subjects    []SaidPick `json:"subjects"`
	Items       []SaidPick `json:"items"`
	More        []Said     `json:"more,omitempty"` // the other things the same sentence said
	Left        string     `json:"left,omitempty"` // words that could not be made into an entry

	byName bool // the subjects are the ones it names
}

// SaidPick is one animal, flock, crop or feed it could be.
type SaidPick struct {
	Type   string `json:"type"`
	ID     string `json:"id"`
	CropID string `json:"crop_id,omitempty"`
	Name   string `json:"name"`
}

// Words are matched by how they begin, because Tamil and Hindi add endings.
var saidWords = map[string][]string{
	"remind": {"remind", "நினைவூட்ட", "நினைவு", "ஞாபக", "नினைவ", "याद"},
	"eggs":   {"egg", "முட்டை", "अंड", "अण्ड"},
	"milk":   {"milk", "பால்", "பாலு", "दूध"},
	"weight": {"weigh", "எடை", "वजन", "वज़न"},
	"death":  {"died", "dead", "death", "செத்த", "செத்து", "இறந்த", "இறந்து", "मर", "मौत"},
	"feed":   {"feed", "ate", "eat", "fed", "fodder", "தீவன", "தீனி", "சாப்பி", "சாப்ட", "தின்", "चारा", "दाना", "खाया", "खाई", "खाए", "खिला"},
	"bought": {"bought", "buy", "spent", "paid", "expense", "cost", "வாங்கி", "வாங்கு", "செலவ", "खरीद", "ख़रीद", "खर्च", "ख़र्च"},
	// "Gave" is money given only when the sentence is about nothing else: a cow gives milk too.
	"gave": {"gave", "கொடுத்த", "குடுத்த", "दिया", "दिए", "दिये"},
	"sold": {"sold", "sale", "sell", "earned", "income", "received", "விற்ற", "வித்த", "விற்பனை", "வருமான", "बेच", "बिक", "आमदनी"},

	"credit":      {"credit", "கடன்", "கடனு", "उधार"},
	"young":       {"sapling", "seedling", "cutting", "நாற்று", "கன்று", "पौध"},
	"note":        {"note", "குறிப்பு", "नोट"},
	"harvest":     {"harvest", "picked", "plucked", "cut", "அறுவட", "பறிச்ச", "பறித்த", "அறுத்த", "வெட்டின", "तोड़", "काटा", "काटी", "काटे", "कटाई"},
	"honey":       {"honey", "தேன்", "शहद"},
	"compost":     {"compost", "vermi", "மண்புழு", "கம்போஸ்ட்", "केंचुआ", "कम्पोस्ट", "कंपोस्ट"},
	"turning":     {"turned", "turn", "கிளறி", "புரட்டி", "पलट"},
	"watering":    {"water", "irrigat", "தண்ணீ", "தண்ணி", "பாசன", "पानी", "सिंचाई", "सींच"},
	"fertilizer":  {"fertili", "manure", "urea", "dap", "potash", "npk", "உரம்", "உரத்த", "யூரியா", "खाद", "यूरिया", "उर्वरक"},
	"spray":       {"spray", "pesticide", "தெளி", "அடிச்ச", "அடித்த", "छिड़क"},
	"weeding":     {"weed", "களை", "निराई", "खरपतवार"},
	"pruning":     {"prune", "pruning", "கவாத்து", "छंटाई", "छँटाई"},
	"ploughing":   {"plough", "plowed", "plowing", "tilled", "உழுத", "உழவு", "जुताई", "जोता", "जोती"},
	"sowing":      {"sowed", "sown", "sowing", "planted", "transplant", "விதைச்ச", "விதைத்த", "நட்ட", "நடவு", "बोया", "बोई", "बोए", "बुवाई", "बुआई", "रोपा"},
	"inspection":  {"inspect", "ஆய்வு", "निरीक्षण"},
	"vaccination": {"vaccin", "தடுப்பூசி", "टीका", "टीके"},
	"deworming":   {"deworm", "குடற்புழு", "கிருமி", "कृमि"},
	"treatment":   {"medicine", "treat", "tablet", "injection", "injected", "antibiotic", "மருந்து", "மாத்திர", "ஊசி", "दवा", "गोली", "इंजेक्शन"},
	"sick":        {"sick", "unwell", "நோய்", "சரியில்ல", "बीमार"},
	"heat":        {"heat", "சினைப்பருவ", "हीट"},
	"mating":      {"mated", "mating", "inseminat", "சினைஊசி", "இணைசேர்", "गर्भाधान", "गाभिन"},
	"birth":       {"birth", "calved", "kidded", "lambed", "farrowed", "kindled", "ஈன்ற", "பிரசவ", "ब्याई", "ब्याही", "जन्म"},
	"hatch":       {"hatch", "பொரிச்ச", "பொரித்த", "குஞ்சுபொரி", "अंडों से"},
}

var saidSpecies = map[string][]string{
	"chicken": {"chicken", "hen", "rooster", "bird", "கோழி", "சேவல்", "मुर्ग"},
	"duck":    {"duck", "வாத்து", "बत्तख"},
	"quail":   {"quail", "காடை", "बटेर"},
	"cow":     {"cow", "cattle", "மாடு", "மாட்ட", "பசு", "गाय"},
	"buffalo": {"buffalo", "எரும", "भैंस"},
	"goat":    {"goat", "ஆடு", "ஆட்ட", "ஆடுக", "வெள்ளாட", "बकर"},
	"sheep":   {"sheep", "செம்மறி", "भेड़"},
	"rabbit":  {"rabbit", "முயல்", "खरगोश"},
	"pig":     {"pig", "பன்றி", "सूअर"},
}

// expenseCategory is the kind of cost the words are about.
func expenseCategory(toks []string) string {
	for _, c := range saidCategories {
		if saidHas(toks, c.words) {
			return c.category
		}
	}
	return "other"
}

var saidCategories = []struct {
	category string
	words    []string
}{
	{"feed", []string{"feed", "fodder", "தீவன", "தீனி", "चारा", "दाना"}},
	{"medicine", []string{"medicine", "tablet", "vaccine", "மருந்து", "தடுப்பூசி", "दवा", "टीका"}},
	{"vet", []string{"vet", "doctor", "டாக்டர்", "மருத்துவ", "डॉक्टर"}},
	{"labour", []string{"labour", "labor", "wage", "worker", "கூலி", "சம்பள", "मज़दूर", "मजदूर", "वेतन"}},
	{"electricity", []string{"electric", "current", "மின்", "கரண்ட்", "बिजली"}},
	{"transport", []string{"transport", "auto", "lorry", "வண்டி", "லாரி", "किराया", "ढुलाई"}},
	{"seeds", []string{"seed", "விதை", "बीज"}},
	{"fertilizer", []string{"fertili", "உரம்", "உரத்", "खाद"}},
	{"repairs", []string{"repair", "ரிப்பேர்", "பழுது", "मरम्मत"}},
}

var saidDays = []struct {
	words        []string
	past, future int
}{
	{[]string{"day before yesterday", "முந்தாநாள்", "முந்தா", "நேற்றுமுன்", "முந்தைய"}, -2, -2},
	{[]string{"yesterday", "நேற்று", "நேத்து", "நேத்தி"}, -1, -1},
	{[]string{"day after tomorrow", "நாளை மறுநாள்", "நாளைமறு", "நாளன்னைக்கு"}, 2, 2},
	{[]string{"tomorrow", "நாளை", "நாளைக்கு"}, 1, 1},
	{[]string{"परसों"}, -2, 2},
	{[]string{"कल"}, -1, 1},
	{[]string{"today", "இன்று", "இன்னை", "இன்னிக்கு", "आज"}, 0, 0},
}

// numberWords of the three languages. Hundreds and thousands multiply what is before them.
var numberWords = map[string]float64{
	"zero": 0, "one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10, "eleven": 11, "twelve": 12,
	"thirteen": 13, "fourteen": 14, "fifteen": 15, "sixteen": 16, "seventeen": 17, "eighteen": 18, "nineteen": 19, "twenty": 20, "thirty": 30, "forty": 40,
	"fifty": 50, "sixty": 60, "seventy": 70, "eighty": 80, "ninety": 90, "half": 0.5,
	"ஒன்று": 1, "ஒண்ணு": 1, "ஒரு": 1, "இரண்டு": 2, "ரெண்டு": 2, "மூன்று": 3, "மூணு": 3, "நான்கு": 4, "நாலு": 4, "ஐந்து": 5, "அஞ்சு": 5, "ஆறு": 6, "ஏழு": 7, "எட்டு": 8,
	"ஒன்பது": 9, "ஒம்பது": 9, "பத்து": 10, "பதினொன்று": 11, "பதினொண்ணு": 11, "பன்னிரண்டு": 12, "பன்னெண்டு": 12, "பதின்மூன்று": 13, "பதிமூணு": 13, "பதினான்கு": 14, "பதினாலு": 14,
	"பதினைந்து": 15, "பதினஞ்சு": 15, "பதினாறு": 16, "பதினேழு": 17, "பதினெட்டு": 18, "பத்தொன்பது": 19, "இருபது": 20, "இருபத்தைந்து": 25, "இருபத்தஞ்சு": 25, "முப்பது": 30, "நாற்பது": 40,
	"ஐம்பது": 50, "அம்பது": 50, "அறுபது": 60, "எழுபது": 70, "எண்பது": 80, "தொண்ணூறு": 90, "அரை": 0.5, "ஒன்றரை": 1.5, "ஒன்னரை": 1.5, "இரண்டரை": 2.5, "ரெண்டரை": 2.5, "மூன்றரை": 3.5, "மூணரை": 3.5,
	"इकाई": 1, "एक": 1, "दो": 2, "तीन": 3, "चार": 4, "पांच": 5, "पाँच": 5, "छह": 6, "छः": 6, "छे": 6, "सात": 7, "आठ": 8, "नौ": 9, "दस": 10, "ग्यारह": 11, "बारह": 12, "तेरह": 13, "चौदह": 14,
	"पंद्रह": 15, "पन्द्रह": 15, "सोलह": 16, "सत्रह": 17, "अठारह": 18, "उन्नीस": 19, "बीस": 20, "पच्चीस": 25, "तीस": 30, "चालीस": 40, "पचास": 50, "साठ": 60, "सत्तर": 70, "अस्सी": 80, "नब्बे": 90,
	"आधा": 0.5, "डेढ़": 1.5, "ढाई": 2.5,
}

var numberScales = map[string]float64{"hundred": 100, "thousand": 1000, "lakh": 100000, "நூறு": 100, "நூத்தி": 100, "ஆயிரம்": 1000, "லட்சம்": 100000, "सौ": 100, "हज़ार": 1000, "हजार": 1000, "लाख": 100000,
	"இருநூறு": 200, "முன்னூறு": 300, "நானூறு": 400, "ஐநூறு": 500, "ஐந்நூறு": 500}

var saidUnits = []struct {
	unit  string
	words []string
}{
	{"kg", []string{"kg", "kilo", "கிலோ", "किलो"}},
	{"g", []string{"g", "gram", "கிராம்", "ग्राम"}},
	{"litre", []string{"lit", "ltr", "லிட்ட", "लीटर", "लिटर"}},
	{"bag", []string{"bag", "sack", "மூட்டை", "மூட்ட", "பேக்", "बोरी", "बोरा", "बैग"}},
	{"pence", []string{"p", "pence", "penny", "cents", "paise", "paisa", "பைசா", "पैसे"}}, // a hundredth of the money
	{"money", []string{"rs", "rupee", "₹", "£", "$", "€", "pound", "quid", "dollar", "euro", "ரூபாய்", "ரூபா", "ரூ", "रुपए", "रुपये", "रुपय", "रुपया", "रू"}},
}

// saidTokens splits a sentence into words and numbers, with the digits of every script as 0 to 9.
func saidTokens(text string) []string {
	var b strings.Builder
	prev := rune(0)
	for _, r := range strings.ToLower(text) {
		switch {
		case r >= '௦' && r <= '௯':
			r = '0' + r - '௦'
		case r >= '०' && r <= '९':
			r = '0' + r - '०'
		}
		digit := r >= '0' && r <= '9'
		wasDigit := prev >= '0' && prev <= '9'
		if (r == '.' || r == ',') && wasDigit {
			if r == '.' {
				b.WriteRune(r)
			}
			continue // 1,500 is one number
		}
		if digit != wasDigit && prev != 0 && prev != '.' { // "5kg", "₹200"
			b.WriteByte(' ')
		}
		if unicode.IsLetter(r) || unicode.IsMark(r) || digit || unicode.Is(unicode.Sc, r) {
			b.WriteRune(r)
		} else {
			b.WriteByte(' ')
		}
		prev = r
	}
	return strings.Fields(b.String())
}

type saidNumber struct {
	v        float64
	from, to int // tokens
	unit     string
}

func unitOf(tok string) string {
	for _, u := range saidUnits {
		for _, w := range u.words {
			if tok == w || len([]rune(w)) > 2 && strings.HasPrefix(tok, w) {
				return u.unit
			}
		}
	}
	return ""
}

func saidNumbers(toks []string) []saidNumber {
	var out []saidNumber
	for i := 0; i < len(toks); {
		total, cur, any := 0.0, 0.0, false
		j := i
		for ; j < len(toks); j++ {
			tok := strings.Trim(toks[j], ".")
			if v, err := strconv.ParseFloat(tok, 64); err == nil && tok != "" && (tok[0] >= '0' && tok[0] <= '9') {
				if any {
					break
				}
				cur, any = v, true
				continue
			}
			if v, ok := numberWords[tok]; ok {
				if any && (cur < 20 || v >= 10) && cur != 0 { // "twenty five" is one number, "two three" isn't
					break
				}
				cur, any = cur+v, true
				continue
			}
			if v, ok := numberScales[tok]; ok {
				if v > 100 && v < 1000 { // இருநூறு is 200 by itself
					cur += v
				} else {
					total, cur = total+math.Max(1, cur)*v, 0
				}
				any = true
				continue
			}
			break
		}
		if !any {
			i++
			continue
		}
		n := saidNumber{v: total + cur, from: i, to: j}
		if j < len(toks) {
			n.unit = unitOf(toks[j])
		}
		after := len(out) > 0 && out[len(out)-1].unit == "money" && out[len(out)-1].to+1 == i // right behind "3 pounds"
		if n.unit == "" && !after && i > 0 && unitOf(toks[i-1]) == "money" {                  // "₹ 200", "ரூ 200"
			n.unit = "money"
		}
		if n.unit == "pence" || n.unit == "" && after && j == len(toks) && n.v < 100 {
			n.v /= 100
			if k := len(out) - 1; after { // "3 pounds 50", "3 rupees 50 paise"
				out[k].v, out[k].to = out[k].v+n.v, j
				i = j
				continue
			}
			n.unit = "money"
		}
		out = append(out, n)
		i = j
	}
	return out
}

func saidHas(toks []string, words []string) bool {
	for _, t := range toks {
		for _, w := range words {
			if t == w || strings.HasPrefix(t, w) && len([]rune(w)) >= 3 || strings.HasPrefix(t, w) && w[0] > 127 {
				return true
			}
		}
	}
	return false
}

// sound is a rough consonant skeleton, so that "ஹில்" fits "Hill" and "लक्ष्मी" fits "Lakshmi".
func sound(s string) string {
	groups := []struct{ to, from string }{
		{"k", "kgqcககगघखकഗ"}, {"t", "tdடததतटदडथधठढ"}, {"p", "pbfvwபவफपबभव"}, {"s", "sjzxசஜஸஷशषसजझच"}, {"n", "nநனணஞஙनणञङ"}, {"m", "mமम"},
		{"l", "lலளழलळ"}, {"r", "rரறरड़ढ़"}, {"h", "hஹह"}, {"y", "yயय"},
	}
	var b strings.Builder
	last := ""
	for _, r := range strings.ToLower(s) {
		for _, g := range groups {
			if strings.ContainsRune(g.from, r) {
				if g.to != last && g.to != "y" && !(g.to == "h" && b.Len() > 0) {
					b.WriteString(g.to)
				}
				last = g.to
				break
			}
		}
		if strings.ContainsRune(" aeiou", r) {
			last = ""
		}
	}
	return b.String()
}

func near(a, b string) bool {
	if a == b {
		return true
	}
	if len(a) < 4 || len(b) < 4 {
		return false
	}
	// one sound more, less or different
	for i := 0; i <= len(a); i++ {
		if i < len(a) && a[:i]+a[i+1:] == b {
			return true
		}
		if i < len(b) && i <= len(a) && b[:i]+b[i+1:] == a {
			return true
		}
		if i < len(a) && len(a) == len(b) && a[:i] == b[:i] && a[i+1:] == b[i+1:] {
			return true
		}
	}
	return false
}

// namedIn is how surely a name is in the sentence: 3 written as it is, 2 most of its words, 1 by its sound.
func namedIn(name string, toks []string) int {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return 0
	}
	text := " " + strings.Join(toks, " ") + " "
	words := saidTokens(name)
	if strings.Contains(text, " "+strings.Join(words, " ")+" ") {
		return 3
	}
	for _, w := range words {
		if len([]rune(w)) > 3 && w != "flock" && w != "batch" && strings.Contains(text, " "+w+" ") {
			return 2
		}
	}
	want := sound(words[0])
	if len(want) < 2 {
		return 0
	}
	for _, t := range toks {
		if t[0] > 127 && near(sound(t), want) {
			return 1
		}
	}
	return 0
}

// Understand turns a spoken or typed sentence into draft entries: the first, with any others in More. Nothing is saved.
func (s *Store) Understand(ctx context.Context, farmID, text string) (Said, error) {
	whole, err := s.understandOne(ctx, farmID, text)
	if err != nil || whole.Kind == "reminder" || whole.Kind == "note" {
		return whole, err
	}
	pieces := saidPieces(whole.Text, func(piece string) bool { // "watered the tomatoes" needs no number
		d, err := s.understandOne(ctx, farmID, piece)
		if err != nil || d.Kind == "" || d.Kind == "note" || d.Kind == "reminder" {
			return false
		}
		for _, n := range d.Needs {
			if n != "subject" {
				return false
			}
		}
		return true
	})
	if n := len(whole.Subjects); whole.Kind == "milk" && whole.byName && n > 1 && n <= 6 && whole.Qty > 0 && len(pieces) < 2 {
		return sharedMilk(whole), nil
	}
	if len(pieces) < 2 {
		return whole, nil
	}
	today := s.today(farmID)
	var got []Said
	var left []string
	for _, piece := range pieces {
		d, err := s.understandOne(ctx, farmID, piece)
		if err != nil {
			return whole, err
		}
		if d.Kind == "" {
			left = append(left, piece)
			continue
		}
		if d.Date == today {
			d.Date = whole.Date // "… yesterday" is said once
		}
		if d.SubjectID == "" && len(got) > 0 && len(d.Needs) > 0 { // "2 hens died and 1 was sold"
			if first := got[0]; first.SubjectID != "" {
				for _, x := range d.Subjects {
					if x.Type == first.SubjectType && x.ID == first.SubjectID && x.CropID == first.CropID {
						d.SubjectType, d.SubjectID, d.SubjectName, d.CropID = first.SubjectType, first.SubjectID, first.SubjectName, first.CropID
						keep := []string{}
						for _, n := range d.Needs {
							if n != "subject" {
								keep = append(keep, n)
							}
						}
						d.Needs = keep
						break
					}
				}
			}
		}
		got = append(got, d)
	}
	if len(got) == 0 {
		return whole, nil
	}
	out := got[0]
	out.More, out.Left = got[1:], strings.Join(left, "; ")
	return out, nil
}

// saidJoin are the words and marks between two things said in one breath. A comma inside 1,500 isn't one.
var saidJoin = regexp.MustCompile(`(?i)\s+(?:and then|and also|and|then|also|plus|மற்றும்|அப்புறம்|பிறகு|और फिर|और|फिर|तथा)\s+|[;\n]+|,(?:\s+|$)|\.\s+`)

// saidPieces cuts a sentence where it goes on to another thing. Every piece has its own number or is complete
// without one, as "bought medicine and feed for 500" is one thing.
func saidPieces(text string, complete func(string) bool) []string {
	var out []string
	carry := ""
	at := 0
	add := func(piece, join string) {
		piece = strings.TrimSpace(piece)
		if piece == "" {
			return
		}
		toks := saidTokens(piece)
		nums := saidNumbers(toks)
		onlyMoney := len(nums) > 0
		rest := len(toks)
		for _, n := range nums {
			onlyMoney = onlyMoney && n.unit == "money"
			rest -= n.to - n.from
		}
		switch {
		case len(nums) == 0 && complete(carry+piece):
			out = append(out, carry+piece)
			carry = ""
		case len(out) > 0 && carry == "" && (len(nums) == 0 || onlyMoney && rest <= 2): // "…, 60 rupees"
			out[len(out)-1] += join + piece
		case len(nums) == 0:
			carry += piece + " "
		default:
			out = append(out, carry+piece)
			carry = ""
		}
	}
	join := ""
	for _, m := range saidJoin.FindAllStringIndex(text, -1) {
		add(text[at:m[0]], join)
		join, at = text[m[0]:m[1]], m[1]
	}
	add(text[at:], join)
	return out
}

func (s *Store) understandOne(ctx context.Context, farmID, text string) (Said, error) {
	text = strings.TrimSpace(text)
	d := Said{Text: text, Needs: []string{}, Subjects: []SaidPick{}, Items: []SaidPick{}}
	if text == "" {
		return d, Invalid("say or type what happened")
	}
	if len([]rune(text)) > 300 {
		return d, Invalid("that is too long; say one thing at a time")
	}
	toks := saidTokens(text)
	has := func(k string) bool { return saidHas(toks, saidWords[k]) }
	nums := saidNumbers(toks)
	money := -1
	for i, n := range nums {
		if n.unit == "money" {
			money = i
		}
	}
	if k := len(nums) - 1; money < 0 && k > 0 && nums[k].unit == "" && toks[nums[k].from-1] == "for" && (nums[k].to == len(toks) || toks[nums[k].to] == "today" || toks[nums[k].to] == "yesterday") && (has("sold") || has("bought")) {
		money = k // "sold 12 eggs for 3"
	}
	// Everything it could be about, by name, by its crop, or by the kind of animal.
	all, err := s.SaidSubjects(ctx, farmID)
	if err != nil {
		return d, err
	}
	kind := ""
	for sp, words := range saidSpecies {
		if saidHas(toks, words) {
			kind = sp
			break
		}
	}
	score := make([]int, len(all))
	named := map[string]int{}
	for i, x := range all {
		for _, n := range x.names {
			score[i] = max(score[i], namedIn(n, toks))
		}
		score[i] = max(score[i]*2, cropIn(x.crop, toks))
		if x.CropID != "" && cropIn(x.crop, toks) == 0 { // the plot's name alone means its main crop
			score[i] = 0
		}
		named[x.Type] = max(named[x.Type], score[i])
	}
	animal := kind != "" || named["animal"] > 0 || named["batch"] > 0
	bees := false // தேனீ is a bee, தேன் its honey
	for _, t := range toks {
		bees = bees || strings.HasPrefix(t, "தேனீ")
	}
	var feed []SaidPick // the feeds it names
	stock, err := s.ListStock(ctx, farmID)
	if err != nil {
		return d, err
	}
	for _, it := range stock {
		if it.Kind == "feed" && namedIn(it.Name, toks) > 1 {
			feed = append(feed, SaidPick{Type: "stock", ID: it.ID, Name: it.Name})
		}
	}
	weighed, litres := false, false
	for _, n := range nums {
		litres = litres || n.unit == "litre"
		weighed = weighed || n.unit == "kg" || n.unit == "bag"
	}
	switch {
	case has("remind"):
		d.Kind = "reminder"
	case has("note") && toks[0] != "" && saidHas(toks[:1], saidWords["note"]):
		d.Kind = "note"
	case has("credit") && !saidHas(toks[:1], saidWords["bought"]):
		d.Kind = "credit"
	case has("sold") && named["propagation"] > 0 && !animal && (has("young") || named["plot"] == 0):
		d.Kind = "sale"
	case has("sold"):
		d.Kind = "income"
		if animal && !has("eggs") && !has("milk") && named["plot"] == 0 {
			d.Kind = "sale"
		}
	case has("bought") && len(feed) > 0 && weighed:
		d.Kind = "feed_bought"
	case has("bought") || money >= 0:
		d.Kind = "expense"
	case has("death"):
		d.Kind = "death"
	case has("hatch"):
		d.Kind = "hatch"
	case has("birth"):
		d.Kind = "birth"
	case has("mating"):
		d.Kind = "mating"
	case has("vaccination"):
		d.Kind = "vaccination"
	case has("deworming"):
		d.Kind = "deworming"
	case has("spray"):
		d.Kind = "spray"
	case has("treatment"):
		d.Kind = "treatment"
	case has("sick"):
		d.Kind = "sick"
	case has("heat"):
		d.Kind = "heat"
	case has("honey") && !bees:
		d.Kind = "honey"
	case has("inspection"):
		d.Kind = "inspection"
	case has("compost") && has("turning"):
		d.Kind = "turning"
	case has("compost") && has("harvest"):
		d.Kind = "compost"
	case has("eggs"):
		d.Kind = "eggs"
	case has("milk"):
		d.Kind = "milk"
	case litres && (named["animal"] > 0 || kind == "cow" || kind == "buffalo" || kind == "goat") && !has("watering") && !has("treatment"): // "Lakshmi gave 8 litres"
		d.Kind = "milk"
	case has("weight"):
		d.Kind = "weight"
	case has("weeding"):
		d.Kind = "weeding"
	case has("pruning"):
		d.Kind = "pruning"
	case has("ploughing"):
		d.Kind = "ploughing"
	case has("fertilizer") || has("compost"):
		d.Kind = "fertilizer"
	case has("harvest"):
		d.Kind = "harvest"
	case has("sowing"):
		d.Kind = "sowing"
	case has("feed"):
		d.Kind = "feed"
	case has("watering"):
		d.Kind = "watering"
	case named["plot"] > 0 && !animal && len(nums) > 0: // "100 coconuts"
		d.Kind = "harvest"
	case has("gave"):
		d.Kind = "expense"
	default:
		// "15 kg Hill flock" alone could be feed or a weight: ask.
		d.Needs = append(d.Needs, "kind")
	}
	about, _ := GetSaidKind(d.Kind)

	today := s.today(farmID)
	d.Date = today
	low := " " + strings.Join(toks, " ")
	for _, x := range saidDays {
		hit := false
		for _, w := range x.words {
			hit = hit || strings.Contains(low, " "+w)
		}
		if hit {
			if d.Kind == "reminder" {
				d.Date = addDays(today, max(0, x.future))
			} else {
				d.Date = addDays(today, min(0, x.past))
			}
			break
		}
	}

	if d.Date == today && !saidHas(toks, []string{"today", "இன்று", "இன்னை", "इन्नि", "आज"}) {
		if ahead, ok := saidWeekday(toks, today); ok && d.Kind == "reminder" {
			d.Date = addDays(today, ahead)
		} else if ok && ahead < 7 {
			d.Date = addDays(today, ahead-7)
		}
	}

	if d.Kind == "reminder" {
		d.Title = reminderTitle(text)
		if d.Title == "" {
			d.Needs = append(d.Needs, "title")
		}
	}

	if d.Kind == "note" {
		d.Title = strings.TrimLeft(strings.TrimSpace(strings.TrimPrefix(text, strings.Fields(text)[0])), ":-, ")
		if low := strings.ToLower(d.Title); strings.HasPrefix(low, "that ") {
			d.Title = d.Title[5:]
		}
		if d.Title == "" {
			d.Needs = append(d.Needs, "title")
		}
	}

	// Who it is about: by name, else by kind, else the only one it can be.
	best := 0
	var picks []SaidSubject
	for i, x := range all {
		if d.Kind == "" {
			if x.Type != "batch" && x.Type != "animal" || x.fits("hatch") {
				continue
			}
		} else if !x.fits(d.Kind) {
			continue
		}
		if score[i] == 0 && (kind != "" && x.Species != kind || kind == "" && !about.Who && x.Type != "batch" && x.Type != "animal") {
			continue
		}
		switch {
		case score[i] > best:
			best, picks = score[i], []SaidSubject{x}
		case score[i] == best:
			picks = append(picks, x)
		}
	}
	order := map[string]int{"batch": 0, "animal": 1, "plot": 2}
	sort.SliceStable(picks, func(i, j int) bool { return order[picks[i].Type] < order[picks[j].Type] }) // flocks first
	switch {
	case d.Kind == "feed_bought":
		picks = nil
	case len(picks) == 1 && (best > 0 || kind != "" || about.Who || d.Kind == "feed"):
		d.SubjectType, d.SubjectID, d.SubjectName, d.CropID = picks[0].Type, picks[0].ID, picks[0].Name, picks[0].CropID
	case about.Who:
		d.Needs = append(d.Needs, "subject")
	}
	if d.SubjectID == "" {
		d.byName = best >= 4
		for _, p := range picks {
			if len(d.Subjects) < 40 {
				d.Subjects = append(d.Subjects, p.SaidPick)
			}
		}
	}

	// A number that is part of the name ("Shed 2 hens") isn't the amount.
	inName := map[string]bool{}
	for _, t := range saidTokens(d.SubjectName) {
		inName[t] = true
	}
	want := map[string][]string{"feed": {"kg", "bag", "g"}, "feed_bought": {"kg", "bag", "g"}, "milk": {"litre"}, "weight": {"kg", "g"}, "honey": {"kg", "g"}, "compost": {"kg", "g"},
		"watering": {"litre"}, "fertilizer": {"kg", "g", "litre"}, "spray": {"kg", "g", "litre"}, "harvest": {"kg", "g", "bag"}}[d.Kind]
	pick := func(units []string) *saidNumber {
		for _, u := range units {
			for i := range nums {
				if nums[i].unit == u {
					return &nums[i]
				}
			}
		}
		for i := range nums {
			if nums[i].unit == "" && !(nums[i].to-nums[i].from == 1 && inName[toks[nums[i].from]]) {
				return &nums[i]
			}
		}
		return nil
	}
	switch d.Kind {
	case "feed", "eggs", "milk", "weight", "death", "feed_bought", "honey", "compost", "watering", "fertilizer", "spray", "harvest", "birth", "hatch", "sale", "sowing", "credit":
		n := pick(want)
		if (d.Kind == "death" || d.Kind == "sale") && d.SubjectType == "animal" {
			if d.Kind == "death" && n != nil && n.v != 1 {
				n = nil
			}
			if n == nil || d.Kind == "sale" {
				n = &saidNumber{v: 1}
			}
		}
		if d.Kind == "credit" {
			for i := range nums { // "10 litres of milk": the amount is the first number that isn't money
				if nums[i].unit != "money" {
					n = &nums[i]
					break
				}
			}
		}
		if d.Kind == "watering" && n != nil && n.unit != "litre" { // "watered 2 rows" isn't litres
			n = nil
		}
		if n == nil || n.v <= 0 {
			if about.Qty == "need" {
				d.Needs = append(d.Needs, "qty")
			}
			break
		}
		d.Qty, d.Unit = n.v, map[string]string{"feed": "kg", "eggs": "eggs", "milk": "litre", "weight": "kg", "feed_bought": "kg", "honey": "kg", "compost": "kg", "watering": "litre", "fertilizer": "kg", "spray": "kg"}[d.Kind]
		if d.Kind == "harvest" {
			var units []catalog.HarvestUnit
			if len(picks) > 0 {
				units = picks[0].Units
			}
			d.Unit, d.UnitG = harvestUnit(toks, *n, units)
		}
		if n.unit == "g" {
			d.Qty /= 1000
		}
		if n.unit == "bag" && about.Item {
			d.Unit = "bag"
		}
	case "expense", "income":
		n := &saidNumber{} // the money
		if money >= 0 {
			n = &nums[money]
		} else if len(nums) > 0 {
			for i := range nums { // the largest number without a unit is the money
				if nums[i].unit == "" && nums[i].v > n.v {
					n = &nums[i]
				}
			}
		}
		if n.v <= 0 {
			d.Needs = append(d.Needs, "amount")
		} else {
			currency, err := s.FarmCurrency(ctx, farmID)
			if err != nil {
				return d, err
			}
			d.AmountMinor = int64(math.Round(n.v * math.Pow10(geo.MinorDigits(currency))))
		}
		d.Title, d.Category = text, "other"
		if d.Kind == "income" {
			switch {
			case has("eggs"):
				d.Category = "eggs"
			case has("milk"):
				d.Category = "milk"
			case has("honey"):
				d.Category = "honey"
			case named["plot"] > 0:
				d.Category = "crop_sale"
			case kind != "":
				if sp, ok := catalog.Get(kind); ok && sp.Category == "poultry" {
					d.Category = "bird_sale"
				} else {
					d.Category = "animal_sale"
				}
			}
			break
		}
		d.Category = expenseCategory(toks)
		if d.Category == "other" || d.Category == "labour" {
			w, err := s.saidWorker(ctx, farmID, toks)
			if err != nil {
				return d, err
			}
			if w != nil {
				d.Category, d.Title = "labour", wagesTo+w.Name
			}
		}
	}

	if about.Money == "may" || d.Kind == "credit" { // "sold 5 hens for 2000": the money is the number with a unit, or the larger one after "for"
		v := 0.0
		if money >= 0 {
			v = nums[money].v
		} else {
			for _, n := range nums {
				if n.unit == "" && n.v > v && (n.v != d.Qty || d.SubjectType == "animal" && d.Kind == "sale") && d.Kind != "harvest" {
					v = n.v
				}
			}
		}
		if v > 0 {
			currency, err := s.FarmCurrency(ctx, farmID)
			if err != nil {
				return d, err
			}
			d.AmountMinor = int64(math.Round(v * math.Pow10(geo.MinorDigits(currency))))
		}
	}
	if d.Kind == "credit" {
		d.Title, d.Product = saidBuyer(text), saidGoods(toks)
		if d.Title == "" {
			d.Needs = append(d.Needs, "title")
		}
		if d.Product == "" {
			d.Needs = append(d.Needs, "product")
		}
		if d.AmountMinor == 0 {
			d.Needs = append(d.Needs, "amount")
		}
	} else if about.Product != "" {
		species := kind
		if d.SubjectID != "" {
			species = picks[0].Species
		}
		if d.Product, err = s.saidProduct(ctx, farmID, d.Kind, species, toks); err != nil {
			return d, err
		}
		if d.Product == "" && about.Product == "need" {
			d.Needs = append(d.Needs, "product")
		}
	}
	if d.Kind == "feed_bought" {
		if len(feed) == 1 {
			d.ItemID, d.ItemName = feed[0].ID, feed[0].Name
		} else {
			d.Items = append(d.Items, feed...)
			d.Needs = append(d.Needs, "item")
		}
	}

	if d.Kind == "feed" {
		species := kind
		for _, c := range picks {
			if c.ID == d.SubjectID {
				species = c.Species
			}
		}
		var hits []SaidPick
		top := 0
		for _, it := range stock {
			if it.Kind != "feed" || it.OnHand <= 0 {
				continue
			}
			score := namedIn(it.Name, toks) * 2
			if species != "" && it.SpeciesID == species {
				score++
			} else if species != "" && it.SpeciesID != "" && score == 0 {
				continue
			}
			p := SaidPick{Type: "stock", ID: it.ID, Name: it.Name}
			if score > top {
				top, hits = score, nil
			}
			if score == top {
				hits = append(hits, p)
			}
		}
		if len(hits) == 1 {
			d.ItemID, d.ItemName = hits[0].ID, hits[0].Name
		} else {
			d.Items = append(d.Items, hits...)
			d.Needs = append(d.Needs, "item")
		}
	}
	return d, nil
}

// reminderTitle is the sentence without "remind me to" and the day.
func reminderTitle(text string) string {
	low := strings.ToLower(text)
	for _, w := range []string{"please ", "remind me to ", "remind me ", "remind "} {
		if i := strings.Index(low, w); i == 0 {
			text = text[len(w):]
			low = strings.ToLower(text)
		}
	}
	out := []string{}
	for _, w := range strings.Fields(text) {
		l := strings.ToLower(strings.Trim(w, ".,!?"))
		drop := saidDay(l) >= 0 || l == "எனக்கு" || l == "मुझे" || l == "दिलाना" || l == "दिला" || l == "दो" && strings.Contains(text, "याद") || l == "செய்" || l == "படுத்து"
		for _, x := range saidWords["remind"] {
			drop = drop || strings.HasPrefix(l, x)
		}
		for _, x := range saidDays {
			for _, y := range x.words {
				drop = drop || l == y || y[0] > 127 && strings.HasPrefix(l, y)
			}
		}
		if !drop {
			out = append(out, w)
		}
	}
	if n := len(out); n > 1 && strings.EqualFold(out[n-1], "on") { // "… on Monday"
		out = out[:n-1]
	}
	if len(out) > 2 && strings.EqualFold(out[0], "on") && strings.EqualFold(out[1], "to") { // "Remind me on Monday to …"
		out = out[2:]
	}
	t := []rune(strings.Trim(strings.Join(out, " "), " .,!?"))
	if len(t) == 0 {
		return ""
	}
	t[0] = unicode.ToUpper(t[0])
	return clipRunes(string(t), 120)
}

// SaveSaid saves a draft the farmer looked at, through the same rules as the forms.
func (s *Store) SaveSaid(ctx context.Context, farmID, userID, currency string, d Said) error {
	if err := s.checkSaidDay(farmID, &d); err != nil {
		return err
	}
	who := func() error {
		if d.SubjectID == "" {
			return Invalid("choose which animal or flock")
		}
		return nil
	}
	event := func(typ string, data map[string]any) error {
		if err := who(); err != nil {
			return err
		}
		if d.Text != "" {
			data["note"] = "Said: " + clipRunes(d.Text, 200)
		}
		_, err := s.RecordEvent(ctx, farmID, userID, currency, Event{SubjectType: d.SubjectType, SubjectID: d.SubjectID, Type: typ, Date: d.Date, Data: data})
		return err
	}
	if d.Qty <= 0 && (d.Kind == "feed" || d.Kind == "eggs" || d.Kind == "milk" || d.Kind == "weight" || d.Kind == "death") {
		return Invalid("enter how much")
	}
	switch d.Kind {
	case "feed":
		if d.ItemID == "" {
			return Invalid("choose the feed")
		}
		m := StockMove{ItemID: d.ItemID, Direction: "out", Date: d.Date}
		if d.Unit == "bag" {
			m.Qty = d.Qty
		} else {
			m.Kg = d.Qty
		}
		if d.SubjectID != "" {
			m.LinkType, m.LinkID = d.SubjectType, d.SubjectID
		}
		_, err := s.MoveStock(ctx, farmID, userID, currency, m)
		return err
	case "eggs":
		return event("production", map[string]any{"product": "eggs", "qty": d.Qty, "unit": "eggs"})
	case "milk":
		return event("production", map[string]any{"product": "milk", "qty": d.Qty, "unit": "litres"})
	case "weight":
		if d.SubjectType == "batch" {
			return event("weigh", map[string]any{"avg_weight_g": math.Round(d.Qty * 1000)})
		}
		return event("weigh", map[string]any{"weight_kg": d.Qty})
	case "death":
		if d.SubjectType == "batch" {
			return event("death", map[string]any{"count": d.Qty})
		}
		return event("death", map[string]any{})
	case "expense", "income":
		if name, ok := strings.CutPrefix(d.Title, wagesTo); ok && d.Kind == "expense" && d.Category == "labour" {
			workers, err := s.Workers(ctx, farmID, "")
			if err != nil {
				return err
			}
			for _, w := range workers {
				if w.Name == name && w.LeftOn == "" { // so that what is owed goes down too
					_, err := s.PayWorker(ctx, farmID, userID, currency, WorkerPayment{WorkerID: w.ID, Date: d.Date, AmountMinor: d.AmountMinor})
					return err
				}
			}
		}
		m := MoneyEntry{Kind: map[string]string{"expense": "running", "income": "income"}[d.Kind], Category: d.Category, AmountMinor: d.AmountMinor, Date: d.Date, Description: clipRunes(d.Title, 200)}
		if d.SubjectID != "" {
			m.LinkType, m.LinkID = d.SubjectType, d.SubjectID
		}
		_, err := s.AddMoney(ctx, farmID, userID, currency, m)
		return err
	case "reminder":
		n := Note{Title: d.Title, DueOn: d.Date, SubjectType: "farm"}
		if d.SubjectID != "" {
			n.SubjectType, n.SubjectID = d.SubjectType, d.SubjectID
		}
		_, err := s.CreateNote(ctx, farmID, userID, n)
		return err
	}
	return s.saveSaidMore(ctx, farmID, userID, currency, d, event)
}
