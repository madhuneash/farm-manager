package farm

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"sort"
	"strings"
	"time"
)

// Money categories by kind. Users pick from these; "other" is always allowed.
var MoneyCategories = map[string][]string{
	"setup": {"land_preparation", "housing", "ponds_tanks", "irrigation", "nursery", "equipment", "beehives", "bee_colonies", "compost_beds", "silage_pit", "utilities", "livestock_purchase", "fencing", "vehicle", "other"},
	"running": {"feed", "medicine", "vet", "labour", "electricity", "water", "transport", "repairs", "insurance",
		"livestock_purchase", "breeding", "bedding", "rent", "seeds", "fertilizer", "crop_protection", "pots_soil", "plant_purchase", "bee_feed", "bee_colonies", "fodder", "compost_material", "worms", "other"},
	"income": {"milk", "eggs", "animal_sale", "bird_sale", "fish_sale", "meat_sale", "crop_sale", "plant_sale", "honey", "beeswax", "bee_products", "pollination", "bee_colony_sale", "manure", "compost", "vermicompost", "worms", "fodder_sale", "breeding_fee", "subsidy", "other"},
}

// MoneyEntry is one cost or income.
type MoneyEntry struct {
	ID              string  `json:"id"`
	Kind            string  `json:"kind"` // setup | running | income
	Category        string  `json:"category"`
	AmountMinor     int64   `json:"amount_minor"`
	Currency        string  `json:"currency"`
	Date            string  `json:"date"`
	Description     string  `json:"description"`
	LinkType        string  `json:"link_type"` // animal | batch | location | species | farm
	LinkID          string  `json:"link_id"`
	LinkLabel       string  `json:"link_label"`
	StockKey        string  `json:"stock_key,omitempty"` // income: what it took from the farm's stock, and how much
	StockQty        float64 `json:"stock_qty,omitempty"`
	UsefulLifeYears *int    `json:"useful_life_years"`
	SourceEventID   *string `json:"source_event_id"`
	CreatedBy       string  `json:"created_by"`
	CreatedByName   string  `json:"created_by_name"`
	CreatedAt       string  `json:"created_at"`
	VoidedAt        *string `json:"voided_at"`
	VoidReason      string  `json:"void_reason"`
}

func validCategory(kind, cat string) bool {
	for _, c := range MoneyCategories[kind] {
		if c == cat {
			return true
		}
	}
	return false
}

// AddMoney records a cost or income entered by a user.
func (s *Store) AddMoney(ctx context.Context, farmID, userID, currency string, m MoneyEntry) (MoneyEntry, error) {
	if len(m.ID) > 64 {
		return m, Invalid("id too long")
	}
	if m.ID != "" { // client-made id: make offline retries safe
		var n int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM money_entries WHERE id=?`, m.ID).Scan(&n); err != nil {
			return m, err
		}
		if n > 0 {
			return s.getMoney(ctx, farmID, m.ID)
		}
	}
	m.Currency = currency
	var out MoneyEntry
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		err := s.moneyStock(ctx, tx, farmID, &m)
		if err != nil {
			return err
		}
		out, err = s.insertMoney(ctx, tx, farmID, userID, m)
		return err
	})
	if err != nil {
		return out, err
	}
	return s.getMoney(ctx, farmID, out.ID)
}

// moneyStock settles what a sale of milk, eggs, harvest or honey took from stock, and asks when that isn't clear.
func (s *Store) moneyStock(ctx context.Context, q queryer, farmID string, m *MoneyEntry) error {
	if m.Kind != "income" || m.StockKey == noStock {
		m.StockQty = 0
		if m.Kind != "income" {
			m.StockKey = ""
		}
		return nil
	}
	stock, err := s.StockLeft(ctx, q, farmID, m.ID)
	if err != nil {
		return err
	}
	if m.StockKey == "" {
		m.StockKey = guessStock(stock, m.Category, m.Description, m.LinkType, m.LinkID)
	}
	if m.StockKey == "" {
		return nil
	}
	if !validStockKey(m.StockKey, stock) {
		return Invalid("choose what was sold from your stock")
	}
	if m.StockQty < 0 || m.StockQty > 1e7 {
		return Invalid("enter how much was sold")
	}
	if m.StockQty == 0 {
		return ask(ctx, "How much was sold isn't filled in, so it stays in stock and can be sold again. Save it anyway?")
	}
	if day := addDays(s.today(farmID), -keepsFor[stockKind(m.StockKey)]); m.Date < day {
		return nil
	}
	return s.enough(ctx, stock, m.StockKey, m.StockQty)
}

func (s *Store) insertMoney(ctx context.Context, tx *sql.Tx, farmID, userID string, m MoneyEntry) (MoneyEntry, error) {
	if m.Kind != "setup" && m.Kind != "running" && m.Kind != "income" {
		return m, Invalid("kind must be setup, running or income")
	}
	if !validCategory(m.Kind, m.Category) {
		return m, Invalid("unknown %s category %q", m.Kind, m.Category)
	}
	if m.AmountMinor <= 0 {
		return m, Invalid("amount must be more than zero")
	}
	if m.Date == "" {
		m.Date = s.today(farmID)
	}
	if _, err := ParseDate(m.Date); err != nil {
		return m, err
	}
	if err := s.checkAmount(ctx, tx, farmID, m); err != nil {
		return m, err
	}
	if m.LinkType == "" {
		m.LinkType = "farm"
	}
	if err := s.checkLink(ctx, tx, farmID, m.LinkType, m.LinkID); err != nil {
		return m, err
	}
	if m.UsefulLifeYears != nil && (*m.UsefulLifeYears < 1 || *m.UsefulLifeYears > 50 || m.Kind != "setup") {
		return m, Invalid("useful life is for setup items, 1 to 50 years")
	}
	if m.ID == "" {
		m.ID = NewID()
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO money_entries(id,farm_id,kind,category,amount_minor,currency,date,description,link_type,link_id,
		useful_life_years,source_event_id,created_by,created_at,stock_key,stock_qty) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		m.ID, farmID, m.Kind, m.Category, m.AmountMinor, m.Currency, m.Date, strings.TrimSpace(m.Description), m.LinkType, m.LinkID,
		m.UsefulLifeYears, m.SourceEventID, userID, s.stamp(), m.StockKey, m.StockQty)
	if err != nil {
		return m, err
	}
	return m, s.Audit(ctx, tx, farmID, userID, "money.add", "money", m.ID, m.Kind+" "+m.Category)
}

func nilIfEmptyStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (s *Store) checkLink(ctx context.Context, q queryer, farmID, linkType, linkID string) error {
	table := ""
	switch linkType {
	case "farm":
		return nil
	case "species":
		if _, err := s.SpeciesFor(ctx, q, farmID, linkID); err != nil {
			return err
		}
		return nil
	case "animal":
		table = "animals"
	case "batch":
		table = "batches"
	case "location":
		table = "locations"
	case "plot":
		table = "plots"
	case "houseplant":
		table = "houseplants"
	case "propagation":
		table = "propagations"
	case "hive":
		table = "hives"
	case "apiary":
		return nil // the apiary as a whole: an extractor, bee suits, a honey room
	default:
		return Invalid("link must be animal, batch, location, plot, houseplant, propagation, hive, apiary, species or farm")
	}
	var n int
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table+` WHERE id=? AND farm_id=?`, linkID, farmID).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return Invalid("%s not found on this farm", linkType)
	}
	return nil
}

const moneyCols = `m.id, m.kind, m.category, m.amount_minor, m.currency, m.date, m.description, m.link_type, m.link_id,
	CASE m.link_type WHEN 'animal' THEN COALESCE(NULLIF(a.nickname,'') || ' (' || a.tag || ')', a.tag, '') WHEN 'batch' THEN COALESCE(NULLIF(b.name,'') || ' (' || b.tag || ')', b.tag, '') WHEN 'location' THEN COALESCE(NULLIF(NULLIF(l.name,''), l.code) || ' (' || l.code || ')', l.code, '') WHEN 'plot' THEN COALESCE(NULLIF(NULLIF(p.name,''), p.code) || ' (' || p.code || ')', p.code, '') WHEN 'houseplant' THEN COALESCE(NULLIF(hp.nickname,'') || ' (' || hp.code || ')', hp.code, '') WHEN 'propagation' THEN COALESCE(pr.code,'') WHEN 'hive' THEN COALESCE(NULLIF(hv.name,'') || ' (' || hv.code || ')', hv.code, '') WHEN 'apiary' THEN 'Apiary'
		WHEN 'species' THEN m.link_id ELSE 'Whole farm' END,
	m.useful_life_years, m.source_event_id, m.created_by, COALESCE(u.name,''), m.created_at, m.voided_at, m.void_reason, m.stock_key, m.stock_qty`
const moneyFrom = ` FROM money_entries m LEFT JOIN users u ON u.id=m.created_by
	LEFT JOIN animals a ON m.link_type='animal' AND a.id=m.link_id
	LEFT JOIN batches b ON m.link_type='batch' AND b.id=m.link_id
	LEFT JOIN locations l ON m.link_type='location' AND l.id=m.link_id
	LEFT JOIN plots p ON m.link_type='plot' AND p.id=m.link_id
	LEFT JOIN houseplants hp ON m.link_type='houseplant' AND hp.id=m.link_id
	LEFT JOIN propagations pr ON m.link_type='propagation' AND pr.id=m.link_id
	LEFT JOIN hives hv ON m.link_type='hive' AND hv.id=m.link_id `

func scanMoney(sc interface{ Scan(...any) error }) (MoneyEntry, error) {
	var m MoneyEntry
	err := sc.Scan(&m.ID, &m.Kind, &m.Category, &m.AmountMinor, &m.Currency, &m.Date, &m.Description, &m.LinkType, &m.LinkID, &m.LinkLabel,
		&m.UsefulLifeYears, &m.SourceEventID, &m.CreatedBy, &m.CreatedByName, &m.CreatedAt, &m.VoidedAt, &m.VoidReason, &m.StockKey, &m.StockQty)
	return m, err
}

func (s *Store) getMoney(ctx context.Context, farmID, id string) (MoneyEntry, error) {
	m, err := scanMoney(s.DB.QueryRowContext(ctx, `SELECT `+moneyCols+moneyFrom+` WHERE m.farm_id=? AND m.id=?`, farmID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return m, ErrNotFound
	}
	return m, err
}

// MoneyFilter narrows ListMoney.
type MoneyFilter struct {
	Kind, From, To, LinkType, LinkID string
	IncludeVoided                    bool
}

// ListMoney returns entries newest first.
func (s *Store) ListMoney(ctx context.Context, farmID string, f MoneyFilter) ([]MoneyEntry, error) {
	q := `SELECT ` + moneyCols + moneyFrom + ` WHERE m.farm_id=?`
	args := []any{farmID}
	if !f.IncludeVoided {
		q += ` AND m.voided_at IS NULL`
	}
	if f.Kind != "" {
		q += ` AND m.kind=?`
		args = append(args, f.Kind)
	}
	if f.From != "" {
		q += ` AND m.date>=?`
		args = append(args, f.From)
	}
	if f.To != "" {
		q += ` AND m.date<=?`
		args = append(args, f.To)
	}
	if f.LinkType != "" {
		q += ` AND m.link_type=? AND m.link_id=?`
		args = append(args, f.LinkType, f.LinkID)
	}
	q += ` ORDER BY m.date DESC, m.created_at DESC LIMIT 5000`
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MoneyEntry{}
	for rows.Next() {
		m, err := scanMoney(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// VoidMoney cancels an entry. Entries made by a sale event are voided by voiding the event.
func (s *Store) VoidMoney(ctx context.Context, farmID, userID, id, reason string) error {
	m, err := s.getMoney(ctx, farmID, id)
	if err != nil {
		return err
	}
	if m.VoidedAt != nil {
		return Invalid("already voided")
	}
	if m.SourceEventID != nil {
		return Invalid("this income came from a sale entry; void that entry instead")
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE money_entries SET voided_at=?, void_reason=? WHERE id=? AND farm_id=?`, s.stamp(), reason, id, farmID); err != nil {
		return err
	}
	return s.Audit(ctx, s.DB, farmID, userID, "money.void", "money", id, reason)
}

// ---------- Splitting shared costs ----------

// Split divides an amount by weights so the parts always add up to the exact total (largest remainder).
func Split(amount int64, weights map[string]int) map[string]int64 {
	out := map[string]int64{}
	var total int64
	keys := make([]string, 0, len(weights))
	for k, w := range weights {
		if w > 0 {
			total += int64(w)
			keys = append(keys, k)
		}
	}
	if total == 0 {
		return out
	}
	if total > 1e6 { // large sums times large weights must still fit
		small := map[string]int{}
		for _, k := range keys {
			small[k] = max(1, int(float64(weights[k])*1e6/float64(total)))
		}
		total = 0
		for _, n := range small {
			total += int64(n)
		}
		weights = small
	}
	sort.Strings(keys)
	type rem struct {
		key string
		r   int64
	}
	rems := []rem{}
	var given int64
	for _, k := range keys {
		share := amount * int64(weights[k]) / total
		out[k] = share
		given += share
		rems = append(rems, rem{k, amount * int64(weights[k]) % total})
	}
	sort.SliceStable(rems, func(i, j int) bool { return rems[i].r > rems[j].r })
	for i := int64(0); i < amount-given; i++ {
		out[rems[i].key]++
	}
	return out
}

// allocator works out which species each money entry belongs to.
type allocator struct {
	animalSpecies map[string]string
	batchSpecies  map[string]string
	farmWeights   map[string]int // by kind of animal, what all of it eats
	cropWeights   map[string]int // by crop, its land in m²
	subjects      map[string]int // "animal|id" or "batch|id": what it eats, its part of its kind's costs
	animalSpent   int64          // running costs entered for animals, and for crops: how shared costs divide between them
	cropSpent     int64
	locWeights    map[string]map[string]int
	plotCrop      map[string]string // plot id -> "crop:<id>"
	logCrop       map[string]string // work entry id -> the further crop of the plot it was for
}

// CropKey is the profit-report key for a crop: "crop:tomato", "crop:custom:Taro".
func CropKey(cropID, cropName string) string {
	switch cropID {
	case "":
		return "crop:fallow"
	case "custom":
		return "crop:custom:" + cropName
	}
	return "crop:" + cropID
}

func (s *Store) newAllocator(ctx context.Context, farmID string) (*allocator, error) {
	al := &allocator{animalSpecies: map[string]string{}, batchSpecies: map[string]string{}, farmWeights: map[string]int{}, locWeights: map[string]map[string]int{},
		plotCrop: map[string]string{}, logCrop: map[string]string{}, cropWeights: map[string]int{}}
	var err error
	if al.subjects, err = s.feedShares(ctx, farmID); err != nil {
		return nil, err
	}
	plots, err := s.ListPlots(ctx, farmID)
	if err != nil {
		return nil, err
	}
	for _, p := range plots {
		for _, c := range append([]Plot{p}, cropsOf(p)...) {
			if c.Status == "growing" && c.CropID != "" {
				m2 := p.AreaM2
				if len(p.Crops) > 0 && c.ShareM2 > 0 {
					m2 = c.ShareM2
				}
				al.cropWeights[CropKey(c.CropID, c.CropName)] += max(1, int(m2))
			}
		}
	}
	if err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(CASE WHEN link_type IN ('animal','batch','species') THEN amount_minor END),0), COALESCE(SUM(CASE WHEN link_type='plot' THEN amount_minor END),0)
		FROM money_entries WHERE farm_id=? AND kind='running' AND voided_at IS NULL`, farmID).Scan(&al.animalSpent, &al.cropSpent); err != nil {
		return nil, err
	}
	prows, err := s.DB.QueryContext(ctx, `SELECT id, crop_id, crop_name FROM plots WHERE farm_id=?`, farmID)
	if err != nil {
		return nil, err
	}
	for prows.Next() {
		var id, crop, name string
		if err := prows.Scan(&id, &crop, &name); err != nil {
			prows.Close()
			return nil, err
		}
		al.plotCrop[id] = CropKey(crop, name)
	}
	prows.Close()
	lrows, err := s.DB.QueryContext(ctx, `SELECT l.id, c.crop_id, c.crop_name FROM plot_logs l JOIN plot_crops c ON c.id=json_extract(l.data,'$.plot_crop_id') WHERE l.farm_id=?`, farmID)
	if err != nil {
		return nil, err
	}
	for lrows.Next() {
		var id, crop, name string
		if err := lrows.Scan(&id, &crop, &name); err != nil {
			lrows.Close()
			return nil, err
		}
		al.logCrop[id] = CropKey(crop, name)
	}
	lrows.Close()
	addLoc := func(loc, sp string, n int) {
		if loc == "" {
			return
		}
		if al.locWeights[loc] == nil {
			al.locWeights[loc] = map[string]int{}
		}
		al.locWeights[loc][sp] += n
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, species_id, status, COALESCE(location_id,'') FROM animals WHERE farm_id=?`, farmID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id, sp, st, loc string
		if err := rows.Scan(&id, &sp, &st, &loc); err != nil {
			rows.Close()
			return nil, err
		}
		al.animalSpecies[id] = sp
		if isActiveStatus(st) {
			al.farmWeights[sp] += al.subjects["animal|"+id]
			addLoc(loc, sp, al.subjects["animal|"+id])
		}
	}
	rows.Close()
	rows, err = s.DB.QueryContext(ctx, `SELECT id, species_id, status, live_count, COALESCE(location_id,''), stage FROM batches WHERE farm_id=?`, farmID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, sp, st, loc, stage string
		var n int
		if err := rows.Scan(&id, &sp, &st, &n, &loc, &stage); err != nil {
			return nil, err
		}
		al.batchSpecies[id] = sp
		if st == "active" && stage != "incubating" {
			al.farmWeights[sp] += al.subjects["batch|"+id]
			addLoc(loc, sp, al.subjects["batch|"+id])
		}
	}
	return al, rows.Err()
}

// Unallocated is the bucket for shared costs when there are no animals to split them over.
const Unallocated = "_farm"

func (al *allocator) allocate(m MoneyEntry) map[string]int64 {
	switch m.LinkType {
	case "animal":
		if sp := al.animalSpecies[m.LinkID]; sp != "" {
			return map[string]int64{sp: m.AmountMinor}
		}
	case "batch":
		if sp := al.batchSpecies[m.LinkID]; sp != "" {
			return map[string]int64{sp: m.AmountMinor}
		}
	case "species":
		return map[string]int64{m.LinkID: m.AmountMinor}
	case "plot":
		if m.SourceEventID != nil && al.logCrop[*m.SourceEventID] != "" {
			return map[string]int64{al.logCrop[*m.SourceEventID]: m.AmountMinor}
		}
		if k := al.plotCrop[m.LinkID]; k != "" {
			return map[string]int64{k: m.AmountMinor}
		}
	case "houseplant", "propagation":
		return map[string]int64{PlantsKey: m.AmountMinor}
	case "hive", "apiary":
		return map[string]int64{ApiaryKey: m.AmountMinor}
	case "location":
		if w := al.locWeights[m.LinkID]; len(w) > 0 {
			return Split(m.AmountMinor, w)
		}
	case "farm":
		// Farm-wide income (e.g. a subsidy) is not split; only shared costs are.
		if m.Kind != "income" {
			return al.shareFarm(m)
		}
	}
	return map[string]int64{Unallocated: m.AmountMinor}
}

// ---------- Reports ----------

// SpeciesMoney is one row of the profit report.
type SpeciesMoney struct {
	SpeciesID    string             `json:"species_id"`
	Income       int64              `json:"income"`
	Running      int64              `json:"running"`
	Setup        int64              `json:"setup"`
	Depreciation int64              `json:"depreciation"`
	Profit       int64              `json:"profit"` // income - running - depreciation
	Production   map[string]float64 `json:"production"`
	CostPerUnit  map[string]int64   `json:"cost_per_unit"` // running cost per litre / egg / kg
}

// ProfitReport is the money summary for a period.
type ProfitReport struct {
	From, To      string                      `json:"-"`
	Period        map[string]string           `json:"period"`
	Currency      string                      `json:"currency"`
	Species       []*SpeciesMoney             `json:"species"`
	Totals        SpeciesMoney                `json:"totals"`
	ByCategory    map[string]map[string]int64 `json:"by_category"`
	Monthly       []MonthMoney                `json:"monthly"`
	Investment    int64                       `json:"investment"`      // all setup costs ever
	CumulativeNet int64                       `json:"cumulative_net"`  // all income - running - setup ever
	AvgMonthlyNet int64                       `json:"avg_monthly_net"` // income - running, last 6 months
	PaybackMonths *float64                    `json:"payback_months"`  // months until investment is recovered, if profitable
	Recovered     bool                        `json:"recovered"`
}

// MonthMoney is one month's totals for charts.
type MonthMoney struct {
	Month   string `json:"month"`
	Income  int64  `json:"income"`
	Running int64  `json:"running"`
	Setup   int64  `json:"setup"`
}

// Profit builds the profit report for [from, to].
func (s *Store) Profit(ctx context.Context, farmID, currency, from, to string) (*ProfitReport, error) {
	if to == "" {
		to = s.today(farmID)
	}
	if from == "" {
		from = to[:4] + "-01-01"
	}
	all, err := s.ListMoney(ctx, farmID, MoneyFilter{})
	if err != nil {
		return nil, err
	}
	al, err := s.newAllocator(ctx, farmID)
	if err != nil {
		return nil, err
	}
	rep := &ProfitReport{Period: map[string]string{"from": from, "to": to}, Currency: currency,
		Species: []*SpeciesMoney{}, Monthly: []MonthMoney{},
		Totals:     SpeciesMoney{Production: map[string]float64{}, CostPerUnit: map[string]int64{}},
		ByCategory: map[string]map[string]int64{"setup": {}, "running": {}, "income": {}}}
	rows := map[string]*SpeciesMoney{}
	row := func(sp string) *SpeciesMoney {
		if rows[sp] == nil {
			rows[sp] = &SpeciesMoney{SpeciesID: sp, Production: map[string]float64{}, CostPerUnit: map[string]int64{}}
		}
		return rows[sp]
	}
	months := map[string]*MonthMoney{}
	sixMonthsAgo := addDays(s.today(farmID), -182)
	var recentNet int64
	firstDate := ""
	for _, m := range all {
		if m.Currency != currency {
			continue // entries in an old currency are left out rather than mixed
		}
		switch m.Kind {
		case "setup":
			rep.Investment += m.AmountMinor
			rep.CumulativeNet -= m.AmountMinor
		case "running":
			rep.CumulativeNet -= m.AmountMinor
		case "income":
			rep.CumulativeNet += m.AmountMinor
		}
		if firstDate == "" || m.Date < firstDate {
			firstDate = m.Date
		}
		if m.Date >= sixMonthsAgo && m.Kind != "setup" {
			if m.Kind == "income" {
				recentNet += m.AmountMinor
			} else {
				recentNet -= m.AmountMinor
			}
		}
		parts := al.allocate(m)
		// Depreciation of setup items, for the part of their life inside the period.
		if m.Kind == "setup" && m.UsefulLifeYears != nil {
			dep := depreciation(m.AmountMinor, m.Date, *m.UsefulLifeYears, from, to)
			if dep > 0 {
				for sp, v := range Split(dep, weightsOf(parts)) {
					row(sp).Depreciation += v
				}
			}
		}
		if m.Date < from || m.Date > to {
			continue
		}
		rep.ByCategory[m.Kind][m.Category] += m.AmountMinor
		mm := months[m.Date[:7]]
		if mm == nil {
			mm = &MonthMoney{Month: m.Date[:7]}
			months[m.Date[:7]] = mm
		}
		for sp, v := range parts {
			r := row(sp)
			switch m.Kind {
			case "setup":
				r.Setup += v
			case "running":
				r.Running += v
			case "income":
				r.Income += v
			}
		}
		switch m.Kind {
		case "setup":
			mm.Setup += m.AmountMinor
		case "running":
			mm.Running += m.AmountMinor
		case "income":
			mm.Income += m.AmountMinor
		}
	}
	// Production in the period, for cost per litre / egg / kg.
	prod, err := s.production(ctx, farmID, from, to)
	if err != nil {
		return nil, err
	}
	for sp, p := range prod {
		r := row(sp)
		for k, v := range p {
			r.Production[k] += v
		}
	}
	for _, r := range rows {
		r.Profit = r.Income - r.Running - r.Depreciation
		for k, v := range r.Production {
			if v > 0 && r.Running > 0 {
				r.CostPerUnit[k] = int64(float64(r.Running) / v)
			}
		}
		rep.Totals.Income += r.Income
		rep.Totals.Running += r.Running
		rep.Totals.Setup += r.Setup
		rep.Totals.Depreciation += r.Depreciation
		rep.Species = append(rep.Species, r)
	}
	rep.Totals.Profit = rep.Totals.Income - rep.Totals.Running - rep.Totals.Depreciation
	sort.Slice(rep.Species, func(i, j int) bool { return rep.Species[i].SpeciesID < rep.Species[j].SpeciesID })
	for _, mm := range months {
		rep.Monthly = append(rep.Monthly, *mm)
	}
	sort.Slice(rep.Monthly, func(i, j int) bool { return rep.Monthly[i].Month < rep.Monthly[j].Month })

	// Payback: how long until income covers what was invested, at the recent monthly rate.
	if firstDate != "" {
		span := daysBetween(firstDate, s.today(farmID))
		monthsSpan := float64(span) / 30.4
		if monthsSpan > 6 {
			monthsSpan = 6
		}
		if monthsSpan < 1 {
			monthsSpan = 1
		}
		rep.AvgMonthlyNet = int64(float64(recentNet) / monthsSpan)
	}
	if rep.CumulativeNet >= 0 && rep.Investment > 0 {
		rep.Recovered = true
	} else if rep.AvgMonthlyNet > 0 {
		m := round1(float64(-rep.CumulativeNet) / float64(rep.AvgMonthlyNet))
		rep.PaybackMonths = &m
	}
	return rep, nil
}

func weightsOf(parts map[string]int64) map[string]int {
	w := map[string]int{}
	for k, v := range parts {
		// scale down to keep within int; proportions are what matter
		w[k] = int(v/100 + 1)
	}
	return w
}

// depreciation returns the straight-line depreciation of a setup cost that falls inside [from, to].
func depreciation(amount int64, bought string, years int, from, to string) int64 {
	start, err := time.Parse(dateLayout, bought)
	if err != nil {
		return 0
	}
	end := start.AddDate(years, 0, 0)
	f, _ := time.Parse(dateLayout, from)
	t, _ := time.Parse(dateLayout, to)
	t = t.AddDate(0, 0, 1) // inclusive end
	if f.Before(start) {
		f = start
	}
	if t.After(end) {
		t = end
	}
	if !t.After(f) {
		return 0
	}
	life := end.Sub(start).Hours()
	return int64(float64(amount) * t.Sub(f).Hours() / life)
}

// production sums production events per species and product in a period.
func (s *Store) production(ctx context.Context, farmID, from, to string) (map[string]map[string]float64, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT COALESCE(a.species_id, b.species_id, ''), json_extract(e.data,'$.product'), COALESCE(json_extract(e.data,'$.qty'),0)
		FROM events e
		LEFT JOIN animals a ON e.subject_type='animal' AND a.id=e.subject_id
		LEFT JOIN batches b ON e.subject_type='batch' AND b.id=e.subject_id
		WHERE e.farm_id=? AND e.type='production' AND e.voided_at IS NULL AND e.date>=? AND e.date<=?`, farmID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]map[string]float64{}
	for rows.Next() {
		var sp string
		var product sql.NullString
		var qty float64
		if err := rows.Scan(&sp, &product, &qty); err != nil {
			return nil, err
		}
		if sp == "" || !product.Valid {
			continue
		}
		if out[sp] == nil {
			out[sp] = map[string]float64{}
		}
		out[sp][product.String] += qty
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Crop harvests, in kg, for cost per kg of each crop.
	crows, err := s.DB.QueryContext(ctx, `SELECT COALESCE(c.crop_id,p.crop_id), COALESCE(c.crop_name,p.crop_name), COALESCE(json_extract(l.data,'$.qty_kg'),0),
		COALESCE(json_extract(l.data,'$.unit'),''), COALESCE(json_extract(l.data,'$.qty'),0) FROM plot_logs l JOIN plots p ON p.id=l.plot_id
		LEFT JOIN plot_crops c ON c.id=json_extract(l.data,'$.plot_crop_id')
		WHERE l.farm_id=? AND l.type='harvest' AND l.voided_at IS NULL AND l.date>=? AND l.date<=?`, farmID, from, to)
	if err != nil {
		return nil, err
	}
	defer crows.Close()
	for crows.Next() {
		var crop, name, unit string
		var qty, n float64
		if err := crows.Scan(&crop, &name, &qty, &unit, &n); err != nil {
			return nil, err
		}
		k := CropKey(crop, name)
		if out[k] == nil {
			out[k] = map[string]float64{}
		}
		if qty == 0 && unit != "" { // counted, and nobody knows the weight: nuts, bunches
			out[k][strings.ToLower(unit)] += n
			continue
		}
		out[k]["kg"] += qty
	}
	return out, crows.Err()
}

// SubjectMoney is the money for one animal or batch: direct entries plus its share of shared costs.
type SubjectMoney struct {
	DirectCost   int64 `json:"direct_cost"`
	DirectIncome int64 `json:"direct_income"`
	SharedCost   int64 `json:"shared_cost"` // its share, by what it eats, of species/location/farm costs
	Net          int64 `json:"net"`
}

// MoneyForSubject totals what was spent on and earned from one animal or batch.
func (s *Store) MoneyForSubject(ctx context.Context, farmID, currency, subjectType, subjectID, speciesID string, heads int) (SubjectMoney, error) {
	var out SubjectMoney
	all, err := s.ListMoney(ctx, farmID, MoneyFilter{})
	if err != nil {
		return out, err
	}
	al, err := s.newAllocator(ctx, farmID)
	if err != nil {
		return out, err
	}
	mine, kind := al.subjects[subjectType+"|"+subjectID], al.farmWeights[speciesID]
	for _, m := range all {
		if m.Currency != currency {
			continue
		}
		if m.LinkType == subjectType && m.LinkID == subjectID {
			if m.Kind == "income" {
				out.DirectIncome += m.AmountMinor
			} else {
				out.DirectCost += m.AmountMinor
			}
			continue
		}
		if m.Kind == "income" || heads <= 0 || mine <= 0 || kind <= 0 {
			continue
		}
		if m.LinkType == "species" || m.LinkType == "location" || m.LinkType == "farm" {
			part := al.allocate(m)[speciesID]
			out.SharedCost += int64(math.Round(float64(part) * float64(mine) / float64(kind)))
		}
	}
	out.Net = out.DirectIncome - out.DirectCost - out.SharedCost
	return out, nil
}
