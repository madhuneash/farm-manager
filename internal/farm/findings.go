package farm

import (
	"context"
	"database/sql"
	"regexp"
	"strings"
	"time"
	"unicode"
)

// The nightly check reads the news afresh every night and words the same outbreak or scheme a little
// differently each time. Everything it finds is stored once: a finding that means the same as a stored one
// updates that one, which keeps its id, key and published date, so nobody is told about it twice.

// Groups that tasks and alerts are shown under.
const (
	GroupTask        = "task"        // written by someone (or added by their assistant): the only thing in Today's tasks
	GroupDisease     = "disease"     // outbreaks reported near the farm, and signs of spread on it
	GroupVaccination = "vaccination" // vaccines due, and free vaccination or health camps
	GroupScheme      = "scheme"      // subsidies, loans, insurance, training and other government help
	GroupCare        = "care"        // what the farm's own records say: births, feed, watering, harvests ...
)

// BenefitGroup is the alert group of a kind of benefit.
func BenefitGroup(kind string) string {
	if kind == "vaccination_camp" || kind == "health_camp" {
		return GroupVaccination
	}
	return GroupScheme
}

func groupOf(kind string) string {
	switch kind {
	case "note":
		return GroupTask
	case "disease":
		return GroupDisease
	case "vaccine_due":
		return GroupVaccination
	case "benefit":
		return GroupScheme
	}
	return GroupCare
}

// newReportAfter is how many days later an outbreak must be reported at the same place to count as a new one.
const newReportAfter = 21

var sameDiseases = [][]string{
	{"bird flu", "avian influenza", "h5n1", "h5n8", "hpai"},
	{"ranikhet", "newcastle"},
	{"foot and mouth", "foot-and-mouth", "fmd"},
	{"ppr", "peste des petits", "goat plague"},
	{"lumpy skin", "lsd"},
	{"african swine", "asf"},
	{"classical swine", "hog cholera"},
	{"haemorrhagic septicaemia", "hemorrhagic septicemia"},
	{"black quarter", "blackleg", "blackquarter"},
	{"duck plague", "duck viral enteritis"},
	{"gumboro", "infectious bursal"},
	{"anthrax"}, {"rabies"}, {"brucellosis"},
}

var (
	plainWords = map[string]bool{}
	yearRange  = regexp.MustCompile(`\b20\d\d(\s*[-–/]\s*\d\d(\d\d)?)?\b`)
	yearWord   = regexp.MustCompile(`\b20\d\d\b`)
	roundWord  = regexp.MustCompile(`(?i)\b(?:round|phase|stage)\s*[-:]?\s*(\d+|[ivx]+)\b`)
)

func init() {
	for _, w := range strings.Fields(`the a an of in at to and or for on by with from per under up via after its is are as
		district districts state village villages taluk block area areas near nearby city town region statewide wide
		free government govt scheme farm farms farmer farmers india`) {
		plainWords[w] = true
	}
}

// meaning is the words of s that tell it apart: lower case, without brackets, joining words and punctuation.
func meaning(s string) map[string]bool {
	out := map[string]bool{}
	depth := 0
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r == '(' || r == '[':
			depth++
			b.WriteRune(' ')
		case r == ')' || r == ']':
			depth = max(depth-1, 0)
			b.WriteRune(' ')
		case depth > 0:
		case unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r):
			b.WriteRune(r)
		default:
			b.WriteRune(' ')
		}
	}
	for _, w := range strings.Fields(b.String()) {
		if len(w) > 4 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") {
			w = strings.TrimSuffix(w, "s")
		}
		if !plainWords[w] {
			out[w] = true
		}
	}
	return out
}

// overlap is how much of the shorter list of words is in the other, and how many words they share.
func overlap(a, b map[string]bool) (float64, int) {
	n := 0
	for w := range a {
		if b[w] {
			n++
		}
	}
	if len(a) == 0 || len(b) == 0 {
		return 0, 0
	}
	return float64(n) / float64(min(len(a), len(b))), n
}

// tellApart are words that make two otherwise alike titles different things: a goat scheme is not a chicken scheme.
var tellApart = [][]string{
	{"goat", "sheep"}, {"cow", "cattle", "dairy", "calf"}, {"buffalo"}, {"chicken", "poultry", "hen", "broiler", "layer"}, {"duck"}, {"quail"},
	{"pig", "swine", "piggery"}, {"rabbit"}, {"horse"}, {"dog"}, {"fish", "fishery", "aquaculture", "shrimp"}, {"bee", "honey", "beekeeping", "apiary"},
	{"paddy", "rice"}, {"coconut"}, {"banana"}, {"vegetable"}, {"tree", "timber"},
}

func kindsIn(s string) map[int]bool {
	out := map[int]bool{}
	words := meaning(s)
	for i, names := range tellApart {
		for _, n := range names {
			if words[n] {
				out[i] = true
			}
		}
	}
	return out
}

// apart says whether both name something, and nothing they name is the same.
func apart(a, b map[int]bool) bool {
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	for k := range a {
		if b[k] {
			return false
		}
	}
	return true
}

// diseaseID is the known disease a text names, or -1.
func diseaseID(s string) int {
	words := " " + strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' {
			return r
		}
		return ' '
	}, strings.ToLower(s)) + " "
	for i, names := range sameDiseases {
		for _, n := range names {
			if strings.Contains(words, " "+n) {
				return i
			}
		}
	}
	return -1
}

func sameDisease(a, b string) bool {
	x, y := diseaseID(a), diseaseID(b)
	if x >= 0 || y >= 0 {
		return x == y
	}
	share, _ := overlap(meaning(a), meaning(b))
	return share >= 0.6
}

// mainPlace is the part of a place that names it: "Hillview district" from "Hillview district, Tamil Nadu (Westbrook)".
func mainPlace(p string) map[string]bool {
	if i := strings.IndexAny(p, ",(;"); i > 0 {
		p = p[:i]
	}
	return meaning(p)
}

func samePlace(a, b string) bool {
	x, y := mainPlace(a), mainPlace(b)
	if len(x) == 0 || len(y) == 0 {
		return len(x) == len(y)
	}
	share, _ := overlap(x, y)
	return share >= 0.5
}

func daysApart(a, b string) int {
	if a == "" || b == "" {
		return 0
	}
	d := daysBetween(a, b)
	return max(d, -d)
}

// sameOutbreak says whether a found outbreak is one already stored. A report of the same disease at the same
// place counts as a new outbreak only when it is weeks newer.
func sameOutbreak(disease, place, reported string, d2, p2, r2 string) bool {
	return daysApart(reported, r2) <= newReportAfter && sameDisease(disease, d2) && samePlace(place, p2)
}

func sameSet(re *regexp.Regexp, a, b string) bool {
	x, y := re.FindAllString(strings.ToLower(a), -1), re.FindAllString(strings.ToLower(b), -1)
	if len(x) == 0 || len(y) == 0 {
		return true
	}
	for _, v := range x {
		for _, w := range y {
			if v == w {
				return true
			}
		}
	}
	return false
}

type helpID struct{ title, kind, place, starts string }

// sameHelp says whether two schemes or camps are the same one under two wordings.
func sameHelp(a, b helpID) bool {
	if !sameSet(yearWord, a.title, b.title) || !sameSet(roundWord, a.title, b.title) || daysApart(a.starts, b.starts) > newReportAfter {
		return false
	}
	// A camp is held somewhere: the same drive in another district is another camp.
	camp := BenefitGroup(a.kind) == GroupVaccination || BenefitGroup(b.kind) == GroupVaccination
	if camp && !samePlace(a.place, b.place) {
		return false
	}
	if p, q := diseaseID(a.title), diseaseID(b.title); p >= 0 && q >= 0 && p != q {
		return false
	}
	if apart(kindsIn(a.title), kindsIn(b.title)) {
		return false
	}
	x, y := meaning(yearRange.ReplaceAllString(a.title, " ")), meaning(yearRange.ReplaceAllString(b.title, " "))
	share, n := overlap(x, y)
	return share == 1 && n >= 1 && len(x) == len(y) || share >= 0.75 && n >= 2
}

type stored struct {
	id, key, name, kind, place, starts, reported, updated string
	dismissed                                             sql.NullString
}

func findings(ctx context.Context, tx *sql.Tx, table, farmID string) ([]stored, error) {
	q := `SELECT id, key, disease, '', place, '', reported_on, updated_at, dismissed_at FROM disease_alerts WHERE farm_id=? AND origin='watch' ORDER BY found_at, id`
	if table == "farm_benefits" {
		q = `SELECT id, key, title, kind, place, starts_on, reported_on, updated_at, dismissed_at FROM farm_benefits WHERE farm_id=? ORDER BY found_at, id`
	}
	rows, err := tx.QueryContext(ctx, q, farmID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []stored
	for rows.Next() {
		var r stored
		if err := rows.Scan(&r.id, &r.key, &r.name, &r.kind, &r.place, &r.starts, &r.reported, &r.updated, &r.dismissed); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (r stored) same(table string, o stored) bool {
	if table == "farm_benefits" {
		return sameHelp(helpID{r.name, r.kind, r.place, r.starts}, helpID{o.name, o.kind, o.place, o.starts})
	}
	return sameOutbreak(r.name, r.place, r.reported, o.name, o.place, o.reported)
}

// keyFor returns the key to store a finding under: that of the same one found before, or a new one.
func keyFor(have []stored, table, prefix string, f stored) string {
	for i := len(have) - 1; i >= 0; i-- { // the latest first
		if have[i].same(table, f) {
			return have[i].key
		}
	}
	key := findingKey(prefix, f.name, f.place)
	for _, h := range have {
		if h.key == key { // the same words for something new: a later outbreak, another year's scheme
			return clipRunes(key, 280) + "|" + firstOf(f.reported, f.starts, time.Now().UTC().Format(dateLayout))
		}
	}
	return key
}

func firstOf(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}

// mergeFindings joins rows that mean the same into the one found first. It keeps the first published date,
// and stays hidden if any of them was.
func mergeFindings(ctx context.Context, tx *sql.Tx, table, farmID string) error {
	all, err := findings(ctx, tx, table, farmID)
	if err != nil {
		return err
	}
	var kept []stored
next:
	for _, r := range all {
		for i := range kept {
			k := &kept[i]
			if !k.same(table, r) {
				continue
			}
			if k.reported == "" || (r.reported != "" && r.reported < k.reported) {
				k.reported = r.reported
			}
			k.updated = max(k.updated, r.updated)
			if !k.dismissed.Valid {
				k.dismissed = r.dismissed
			}
			if _, err := tx.ExecContext(ctx, `UPDATE `+table+` SET reported_on=?, updated_at=?, dismissed_at=? WHERE id=?`, k.reported, k.updated, k.dismissed, k.id); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE id=?`, r.id); err != nil {
				return err
			}
			continue next
		}
		kept = append(kept, r)
	}
	return nil
}

// MergeFindings tidies every farm's stored outbreaks and schemes: each is kept once.
func (s *Store) MergeFindings(ctx context.Context) error {
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM farms`)
	if err != nil {
		return err
	}
	var farms []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		farms = append(farms, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range farms {
		if err := s.withTx(ctx, func(tx *sql.Tx) error {
			if err := mergeFindings(ctx, tx, "disease_alerts", id); err != nil {
				return err
			}
			return mergeFindings(ctx, tx, "farm_benefits", id)
		}); err != nil {
			return err
		}
	}
	return nil
}
