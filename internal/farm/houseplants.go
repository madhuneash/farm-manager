package farm

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/madhuneash/farm-manager/internal/catalog"
	"github.com/madhuneash/farm-manager/internal/plantcare"
)

// PlantsKey is the profit-report row for all house plants and propagation.
const PlantsKey = "plants:all"

// SouthernCountry reports whether a country is (mostly) in the southern hemisphere, to guess the season
// when a home has no location set.
func SouthernCountry(code string) bool { return southernCountries[code] }

var southernCountries = map[string]bool{"AU": true, "NZ": true, "ZA": true, "AR": true, "CL": true, "UY": true, "PY": true,
	"BR": true, "BO": true, "PE": true, "NA": true, "BW": true, "ZW": true, "MZ": true, "MG": true, "LS": true, "SZ": true}

// HousePlant is one indoor or ornamental plant on record.
type HousePlant struct {
	ID         string              `json:"id"`
	Code       string              `json:"code"`
	PlantID    string              `json:"plant_id"`
	CustomName string              `json:"custom_name"`
	Care       *catalog.HousePlant `json:"care,omitempty"` // for plants not in the catalog
	Nickname   string              `json:"nickname"`
	Room       string              `json:"room"`
	Light      string              `json:"light"`
	PotCm      float64             `json:"pot_cm"`
	Soil       string              `json:"soil"`     // the potting mix it grows in
	Draughty   bool                `json:"draughty"` // stands in a cold draught
	Purpose    string              `json:"purpose"`
	Feed       string              `json:"feed"`
	AcquiredOn *string             `json:"acquired_on"`
	PlantedOn  *string             `json:"planted_on"` // when it was sown, rooted or planted, if known
	Growth     *string             `json:"growth"`     // the stage the farmer chose; "" goes by age
	Status     string              `json:"status"`
	Notes      string              `json:"notes"`
	CreatedAt  string              `json:"created_at"`

	Name       string              `json:"name"`
	Scientific string              `json:"scientific"`
	Icon       string              `json:"icon"`
	Schedule   *plantcare.Schedule `json:"schedule,omitempty"`

	AgeStage string `json:"age_stage"`      // sapling | growing | yielding (full grown) | old; "" when not known
	ByAge    string `json:"age_stage_auto"` // what the age alone says
	AgeDays  *int   `json:"age_days"`
}

// Guide is the care guide for the plant, for other packages.
func (h *HousePlant) Guide() (catalog.HousePlant, bool) { return h.guide() }

// guide returns the care guide for the plant: the catalog entry, or the stored one.
func (h *HousePlant) guide() (catalog.HousePlant, bool) {
	if h.PlantID != "" {
		return catalog.GetHousePlant(h.PlantID)
	}
	if h.Care != nil {
		return *h.Care, true
	}
	return catalog.HousePlant{}, false
}

func (h *HousePlant) fill() {
	if g, ok := h.guide(); ok {
		h.Name, h.Scientific, h.Icon = g.Name, g.Scientific, g.Icon
	}
	if h.PlantID == "" {
		h.Name = h.CustomName
		if h.Icon == "" {
			h.Icon = "🪴"
		}
	}
}

// CleanCare makes a care guide from an identification safe to store and schedule from.
func CleanCare(c *catalog.HousePlant) *catalog.HousePlant {
	if c == nil {
		return nil
	}
	out := *c
	clip := func(s string, n int) string {
		s = strings.TrimSpace(s)
		if r := []rune(s); len(r) > n {
			return string(r[:n])
		}
		return s
	}
	out.ID = ""
	out.Name, out.Scientific, out.Icon = clip(out.Name, 80), clip(out.Scientific, 120), clip(out.Icon, 8)
	if out.Icon == "" {
		out.Icon = "🪴"
	}
	book := catalog.HousePlants()
	if _, ok := book.Lights[out.Light]; !ok {
		out.Light = "medium"
	}
	for i := range out.WaterDays {
		out.WaterDays[i] = int(math.Min(90, math.Max(1, float64(out.WaterDays[i]))))
	}
	if out.WaterDays[1] < out.WaterDays[0] {
		out.WaterDays[1] = out.WaterDays[0]
	}
	if _, ok := book.Fertilizers[out.Fertilizer.Kind]; !ok {
		out.Fertilizer.Kind = "balanced"
	}
	out.Fertilizer.EveryDays = int(math.Min(120, math.Max(7, float64(out.Fertilizer.EveryDays))))
	if out.Difficulty != "easy" && out.Difficulty != "medium" && out.Difficulty != "hard" {
		out.Difficulty = ""
	}
	out.LightNote, out.WaterHow, out.Soil, out.Toxicity, out.SaleNote = clip(out.LightNote, 300), clip(out.WaterHow, 400), clip(out.Soil, 300), clip(out.Toxicity, 300), clip(out.SaleNote, 300)
	out.Humidity = clip(out.Humidity, 20)
	if out.RepotYears < 0 || out.RepotYears > 10 {
		out.RepotYears = 2
	}
	if len(out.Propagation) > 6 {
		out.Propagation = out.Propagation[:6]
	}
	for i := range out.Propagation {
		p := &out.Propagation[i]
		p.Method, p.How = clip(p.Method, 80), clip(p.How, 600)
	}
	if len(out.Problems) > 8 {
		out.Problems = out.Problems[:8]
	}
	for i := range out.Problems {
		p := &out.Problems[i]
		p.Sign, p.Cause, p.Fix = clip(p.Sign, 200), clip(p.Cause, 200), clip(p.Fix, 400)
	}
	var tips []string
	for _, t := range out.Tips {
		if t = clip(t, 300); t != "" && len(tips) < 8 {
			tips = append(tips, t)
		}
	}
	out.Tips = tips
	out.Verified, out.Sources = false, nil
	return &out
}

var hpLights = map[string]bool{"": true, "low": true, "medium": true, "bright_indirect": true, "direct": true}

const hpCols = `id, code, plant_id, custom_name, care, nickname, room, light, pot_cm, purpose, feed, acquired_on, status, notes, created_at, planted_on, growth, soil, draughty`

func scanHousePlant(sc interface{ Scan(...any) error }) (HousePlant, error) {
	var h HousePlant
	var care string
	err := sc.Scan(&h.ID, &h.Code, &h.PlantID, &h.CustomName, &care, &h.Nickname, &h.Room, &h.Light, &h.PotCm, &h.Purpose, &h.Feed, &h.AcquiredOn, &h.Status, &h.Notes, &h.CreatedAt, &h.PlantedOn, &h.Growth, &h.Soil, &h.Draughty)
	if err != nil {
		return h, err
	}
	if care != "" {
		var c catalog.HousePlant
		if json.Unmarshal([]byte(care), &c) == nil {
			h.Care = &c
		}
	}
	h.fill()
	return h, nil
}

func (s *Store) validateHousePlant(farmID string, h *HousePlant) error {
	h.CustomName, h.Nickname, h.Room = strings.TrimSpace(h.CustomName), strings.TrimSpace(h.Nickname), strings.TrimSpace(h.Room)
	if h.PlantID != "" {
		if _, ok := catalog.GetHousePlant(h.PlantID); !ok {
			return Invalid("unknown plant %q", h.PlantID)
		}
		h.CustomName, h.Care = "", nil
	} else {
		if h.CustomName == "" && h.Care != nil {
			h.CustomName = h.Care.Name
		}
		if h.CustomName == "" {
			return Invalid("choose a plant or type its name")
		}
		h.Care = CleanCare(h.Care)
	}
	if len(h.CustomName) > 80 || len(h.Nickname) > 60 || len(h.Room) > 60 {
		return Invalid("a name is too long")
	}
	if h.Soil = strings.TrimSpace(h.Soil); len(h.Soil) > 200 {
		return Invalid("the potting mix is too long")
	}
	if !hpLights[h.Light] {
		return Invalid("light must be low, medium, bright_indirect or direct")
	}
	if h.PotCm < 0 || h.PotCm > 300 || math.IsNaN(h.PotCm) {
		return Invalid("pot size must be 0–300 cm")
	}
	if h.Purpose == "" {
		h.Purpose = "home"
	}
	if h.Purpose != "home" && h.Purpose != "mother" && h.Purpose != "sale" {
		return Invalid("purpose must be home, mother or sale")
	}
	if h.Feed == "" {
		h.Feed = "inorganic"
	}
	if h.Feed != "organic" && h.Feed != "inorganic" {
		return Invalid("feed must be organic or inorganic")
	}
	if h.Status == "" {
		h.Status = "active"
	}
	if h.Status != "active" && h.Status != "gone" {
		return Invalid("status must be active or gone")
	}
	if h.AcquiredOn != nil && *h.AcquiredOn == "" {
		h.AcquiredOn = nil
	}
	if h.AcquiredOn != nil {
		if _, err := ParseDate(*h.AcquiredOn); err != nil {
			return err
		}
		if *h.AcquiredOn > s.today(farmID) {
			return Invalid("the date can't be in the future")
		}
	}
	if h.PlantedOn = nilIfEmpty(h.PlantedOn); h.PlantedOn != nil {
		if _, err := ParseDate(*h.PlantedOn); err != nil {
			return err
		}
		if *h.PlantedOn > s.today(farmID) {
			return Invalid("the date can't be in the future")
		}
	}
	return nil
}

func careJSON(c *catalog.HousePlant) string {
	if c == nil {
		return ""
	}
	b, _ := json.Marshal(c)
	return string(b)
}

// CreateHousePlant adds a plant.
func (s *Store) CreateHousePlant(ctx context.Context, farmID, userID string, h HousePlant) (HousePlant, error) {
	if err := s.validateHousePlant(farmID, &h); err != nil {
		return h, err
	}
	var err error
	if h.Growth, err = keepStage(h.Growth, nil, false); err != nil {
		return h, err
	}
	h.ID = NewID()
	err = s.withTx(ctx, func(tx *sql.Tx) error {
		_, code, err := freeNumber(ctx, tx, farmID, "houseplant", 0, "houseplants", "code", func(n int) string { return LocationCode("HP", n) })
		if err != nil {
			return err
		}
		h.Code = code
		if _, err := tx.ExecContext(ctx, `INSERT INTO houseplants(farm_id, `+hpCols+`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, farmID,
			h.ID, h.Code, h.PlantID, h.CustomName, careJSON(h.Care), h.Nickname, h.Room, h.Light, h.PotCm, h.Purpose, h.Feed, h.AcquiredOn, h.Status, strings.TrimSpace(h.Notes), s.stamp(), h.PlantedOn, *h.Growth, h.Soil, h.Draughty); err != nil {
			return err
		}
		return s.Audit(ctx, tx, farmID, userID, "houseplant.create", "houseplant", h.ID, h.Code)
	})
	if err != nil {
		return h, err
	}
	return s.GetHousePlant(ctx, farmID, h.ID)
}

// UpdateHousePlant changes a plant's details.
func (s *Store) UpdateHousePlant(ctx context.Context, farmID, userID, id string, h HousePlant) (HousePlant, error) {
	cur, err := s.GetHousePlant(ctx, farmID, id)
	if err != nil {
		return h, err
	}
	if h.PlantID == "" && h.Care == nil {
		h.Care = cur.Care // keep the stored guide unless a new one is given
	}
	if h.Growth, err = keepStage(h.Growth, cur.Growth, true); err != nil {
		return h, err
	}
	if err := s.validateHousePlant(farmID, &h); err != nil {
		return h, err
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE houseplants SET plant_id=?, custom_name=?, care=?, nickname=?, room=?, light=?, pot_cm=?, purpose=?, feed=?, acquired_on=?, status=?, notes=?, planted_on=?, growth=?, soil=?, draughty=?
		WHERE id=? AND farm_id=?`, h.PlantID, h.CustomName, careJSON(h.Care), h.Nickname, h.Room, h.Light, h.PotCm, h.Purpose, h.Feed, h.AcquiredOn, h.Status, strings.TrimSpace(h.Notes), h.PlantedOn, *h.Growth, h.Soil, h.Draughty, id, farmID); err != nil {
		return h, err
	}
	_ = s.Audit(ctx, s.DB, farmID, userID, "houseplant.update", "houseplant", id, cur.Code)
	return s.GetHousePlant(ctx, farmID, id)
}

// GetHousePlant returns one plant with its care schedule.
func (s *Store) GetHousePlant(ctx context.Context, farmID, id string) (HousePlant, error) {
	h, err := scanHousePlant(s.DB.QueryRowContext(ctx, `SELECT `+hpCols+` FROM houseplants WHERE id=? AND farm_id=?`, id, farmID))
	if errors.Is(err, sql.ErrNoRows) {
		return h, ErrNotFound
	}
	if err != nil {
		return h, err
	}
	if err := s.schedule(ctx, farmID, []*HousePlant{&h}); err != nil {
		return h, err
	}
	return h, nil
}

// ListHousePlants lists the plants with their schedules, active first.
func (s *Store) ListHousePlants(ctx context.Context, farmID string) ([]HousePlant, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+hpCols+` FROM houseplants WHERE farm_id=? ORDER BY status, code`, farmID)
	if err != nil {
		return nil, err
	}
	out := []HousePlant{}
	for rows.Next() {
		h, err := scanHousePlant(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, h)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	ptrs := make([]*HousePlant, len(out))
	for i := range out {
		ptrs[i] = &out[i]
	}
	return out, s.schedule(ctx, farmID, ptrs)
}

// homeSeason returns where the home is, for the season.
func (s *Store) homeSeason(ctx context.Context, farmID string) (*float64, bool, error) {
	var country string
	if err := s.DB.QueryRowContext(ctx, `SELECT country FROM farms WHERE id=?`, farmID).Scan(&country); err != nil {
		return nil, false, err
	}
	land, err := s.GetLand(ctx, farmID)
	if err != nil {
		return nil, false, err
	}
	return land.Latitude, southernCountries[country], nil
}

// schedule fills in each active plant's care schedule from its last logged care.
func (s *Store) schedule(ctx context.Context, farmID string, plants []*HousePlant) error {
	for _, h := range plants {
		if h.PlantedOn != nil {
			if d := daysBetween(*h.PlantedOn, s.today(farmID)); d >= 0 {
				h.AgeDays, h.ByAge = &d, plantGrowth(d)
			}
		}
		if h.AgeStage = h.ByAge; h.Growth != nil && *h.Growth != "" {
			h.AgeStage = *h.Growth
		}
	}
	if len(plants) == 0 {
		return nil
	}
	lat, southern, err := s.homeSeason(ctx, farmID)
	if err != nil {
		return err
	}
	last := map[string]map[string]string{} // plant -> type -> last date
	rows, err := s.DB.QueryContext(ctx, `SELECT houseplant_id, type, MAX(date) FROM houseplant_logs WHERE farm_id=? AND voided_at IS NULL AND type IN ('water','feed','repot')
		GROUP BY houseplant_id, type`, farmID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id, t, d string
		if err := rows.Scan(&id, &t, &d); err != nil {
			rows.Close()
			return err
		}
		if last[id] == nil {
			last[id] = map[string]string{}
		}
		last[id][t] = d
	}
	rows.Close()
	for _, h := range plants {
		g, ok := h.guide()
		if !ok || h.Status != "active" || g.WaterDays[0] == 0 {
			continue
		}
		in := plantcare.Input{Plant: g, Today: s.today(farmID), Latitude: lat, Southern: southern, Light: h.Light, PotCm: h.PotCm,
			LastWatered: last[h.ID]["water"], LastFed: last[h.ID]["feed"], LastRepotted: last[h.ID]["repot"], OrganicFeed: h.Feed == "organic"}
		if h.AcquiredOn != nil {
			in.AcquiredOn = *h.AcquiredOn
		}
		sc := plantcare.Build(in)
		h.Schedule = &sc
	}
	return rows.Err()
}

// HousePlantLogTypes are the kinds of care that can be logged.
var HousePlantLogTypes = []string{"water", "mist", "feed", "repot", "prune", "pest", "labour", "harvest", "note"}

// HousePlantLog is one piece of care.
type HousePlantLog struct {
	ID            string         `json:"id"`
	HousePlantID  string         `json:"houseplant_id"`
	Type          string         `json:"type"`
	Date          string         `json:"date"`
	Data          map[string]any `json:"data"`
	Notes         string         `json:"notes"`
	CreatedBy     string         `json:"created_by"`
	CreatedByName string         `json:"created_by_name"`
	CreatedAt     string         `json:"created_at"`
	VoidedAt      *string        `json:"voided_at"`
	VoidReason    string         `json:"void_reason"`
}

const hpLogCols = `l.id, l.houseplant_id, l.type, l.date, l.data, l.notes, l.created_by, COALESCE(u.name,''), l.created_at, l.voided_at, l.void_reason`

func scanHPLog(sc interface{ Scan(...any) error }) (HousePlantLog, error) {
	var l HousePlantLog
	var raw string
	if err := sc.Scan(&l.ID, &l.HousePlantID, &l.Type, &l.Date, &raw, &l.Notes, &l.CreatedBy, &l.CreatedByName, &l.CreatedAt, &l.VoidedAt, &l.VoidReason); err != nil {
		return l, err
	}
	l.Data = map[string]any{}
	_ = json.Unmarshal([]byte(raw), &l.Data)
	return l, nil
}

// AddHousePlantLog records care. A cost (pots, soil, feed) becomes a running cost for the plant.
func (s *Store) AddHousePlantLog(ctx context.Context, farmID, userID, currency string, l HousePlantLog) (HousePlantLog, error) {
	if len(l.ID) > 64 {
		return l, Invalid("id too long")
	}
	if l.ID != "" {
		if got, err := s.getHPLog(ctx, farmID, l.ID); err == nil {
			return got, nil // offline retry: already saved
		}
	} else {
		l.ID = NewID()
	}
	valid := false
	for _, t := range HousePlantLogTypes {
		valid = valid || t == l.Type
	}
	if !valid {
		return l, Invalid("unknown care type %q", l.Type)
	}
	if l.Date == "" {
		l.Date = s.today(farmID)
	}
	if _, err := ParseDate(l.Date); err != nil {
		return l, err
	}
	if l.Date > s.today(farmID) {
		return l, Invalid("the date can't be in the future")
	}
	h, err := s.GetHousePlant(ctx, farmID, l.HousePlantID)
	if err != nil {
		return l, err
	}
	if h.AcquiredOn != nil && *h.AcquiredOn != "" && l.Date < *h.AcquiredOn {
		if err := ask(ctx, "%s is before you got %s, on %s. Is that right?", l.Date, h.Code, *h.AcquiredOn); err != nil {
			return l, err
		}
	}
	if l.Data == nil {
		l.Data = map[string]any{}
	}
	if num(l.Data, "cost_minor") < 0 {
		return l, Invalid("cost can't be negative")
	}
	if err := checkPlantWork(l.Type, l.Data); err != nil {
		return l, err
	}
	raw, err := json.Marshal(l.Data)
	if err != nil || len(raw) > 4<<10 {
		return l, Invalid("details are too large")
	}
	err = s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO houseplant_logs(id,farm_id,houseplant_id,type,date,data,notes,created_by,created_at) VALUES (?,?,?,?,?,?,?,?,?)`,
			l.ID, farmID, l.HousePlantID, l.Type, l.Date, string(raw), strings.TrimSpace(l.Notes), userID, s.stamp()); err != nil {
			return err
		}
		c, kind, cat := int64(num(l.Data, "cost_minor")), "running", plantCost(l.Type)
		if cat == "" {
			cat = "pots_soil"
		}
		if l.Type == "harvest" { // flowers, leaves or cuttings sold
			c, kind, cat = int64(num(l.Data, "price_minor")), "income", "plant_sale"
		}
		if c > 0 {
			src := l.ID
			if _, err := s.insertMoney(ctx, tx, farmID, userID, MoneyEntry{ID: NewID(), Kind: kind, Category: cat, AmountMinor: c, Currency: currency,
				Date: l.Date, Description: plantMoneyText(l.Type, h.Code), LinkType: "houseplant", LinkID: h.ID, SourceEventID: &src}); err != nil {
				return err
			}
		}
		return s.Audit(ctx, tx, farmID, userID, "houseplant.log", "houseplant", h.ID, l.Type)
	})
	if err != nil {
		return l, err
	}
	return s.getHPLog(ctx, farmID, l.ID)
}

func (s *Store) getHPLog(ctx context.Context, farmID, id string) (HousePlantLog, error) {
	l, err := scanHPLog(s.DB.QueryRowContext(ctx, `SELECT `+hpLogCols+` FROM houseplant_logs l LEFT JOIN users u ON u.id=l.created_by WHERE l.id=? AND l.farm_id=?`, id, farmID))
	if errors.Is(err, sql.ErrNoRows) {
		return l, ErrNotFound
	}
	return l, err
}

// ListHousePlantLogs returns a plant's care, newest first.
func (s *Store) ListHousePlantLogs(ctx context.Context, farmID, id string) ([]HousePlantLog, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+hpLogCols+` FROM houseplant_logs l LEFT JOIN users u ON u.id=l.created_by
		WHERE l.farm_id=? AND l.houseplant_id=? ORDER BY l.date DESC, l.created_at DESC LIMIT 200`, farmID, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []HousePlantLog{}
	for rows.Next() {
		l, err := scanHPLog(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// VoidHousePlantLog marks a wrong entry void, with any money it created.
func (s *Store) VoidHousePlantLog(ctx context.Context, farmID, userID, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return Invalid("give a reason")
	}
	l, err := s.getHPLog(ctx, farmID, id)
	if err != nil {
		return err
	}
	if l.VoidedAt != nil {
		return Invalid("already void")
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		now := s.stamp()
		if _, err := tx.ExecContext(ctx, `UPDATE houseplant_logs SET voided_at=?, void_reason=? WHERE id=?`, now, reason, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE money_entries SET voided_at=?, void_reason=? WHERE farm_id=? AND source_event_id=? AND voided_at IS NULL`, now, reason, farmID, id); err != nil {
			return err
		}
		return s.Audit(ctx, tx, farmID, userID, "houseplant.void", "houseplant", l.HousePlantID, reason)
	})
}

// ---------- Propagation ----------

// Propagation is a batch of cuttings, divisions, pups or seedlings being grown on to keep or sell.
type Propagation struct {
	ID         string  `json:"id"`
	Code       string  `json:"code"`
	PlantID    string  `json:"plant_id"`
	CustomName string  `json:"custom_name"`
	ParentID   *string `json:"parent_id"`
	Method     string  `json:"method"`
	StartedOn  string  `json:"started_on"`
	Started    int     `json:"started"`
	Rooted     int     `json:"rooted"`
	Sold       int     `json:"sold"`
	Lost       int     `json:"lost"`
	Kept       int     `json:"kept"`
	Stage      string  `json:"stage"`
	Notes      string  `json:"notes"`
	CreatedAt  string  `json:"created_at"`

	Name        string `json:"name"`
	Icon        string `json:"icon"`
	ParentCode  string `json:"parent_code"`
	Available   int    `json:"available"`    // still in the batch
	Sellable    int    `json:"sellable"`     // rooted plants not yet sold or kept
	ReadyAround string `json:"ready_around"` // estimated sale date from the catalog
	IncomeMinor int64  `json:"income_minor"`
}

var propStages = map[string]bool{"rooting": true, "growing": true, "ready": true, "closed": true}

const propCols = `p.id, p.code, p.plant_id, p.custom_name, p.parent_id, p.method, p.started_on, p.started, p.rooted, p.sold, p.lost, p.kept, p.stage, p.notes, p.created_at, COALESCE(h.code,'')`

func (s *Store) scanProp(sc interface{ Scan(...any) error }) (Propagation, error) {
	var p Propagation
	err := sc.Scan(&p.ID, &p.Code, &p.PlantID, &p.CustomName, &p.ParentID, &p.Method, &p.StartedOn, &p.Started, &p.Rooted, &p.Sold, &p.Lost, &p.Kept, &p.Stage, &p.Notes, &p.CreatedAt, &p.ParentCode)
	if err != nil {
		return p, err
	}
	p.Name, p.Icon = p.CustomName, "🌱"
	if g, ok := catalog.GetHousePlant(p.PlantID); ok {
		p.Name, p.Icon = g.Name, g.Icon
		weeks := 0
		for _, m := range g.Propagation {
			if strings.EqualFold(m.Method, p.Method) || weeks == 0 {
				weeks = m.WeeksToSale
			}
		}
		if weeks > 0 {
			if t, err := ParseDate(p.StartedOn); err == nil {
				p.ReadyAround = t.AddDate(0, 0, weeks*7).Format(dateLayout)
			}
		}
	}
	p.Available = p.Started - p.Sold - p.Lost - p.Kept
	p.Sellable = max(0, min(p.Available, p.Rooted-p.Sold-p.Kept))
	return p, nil
}

func (s *Store) validateProp(ctx context.Context, farmID string, p *Propagation) error {
	p.CustomName, p.Method = strings.TrimSpace(p.CustomName), strings.TrimSpace(p.Method)
	if p.ParentID != nil && *p.ParentID == "" {
		p.ParentID = nil
	}
	if p.ParentID != nil {
		parent, err := s.GetHousePlant(ctx, farmID, *p.ParentID)
		if err != nil {
			return Invalid("the mother plant isn't on record")
		}
		if p.PlantID == "" && p.CustomName == "" {
			p.PlantID, p.CustomName = parent.PlantID, parent.CustomName
		}
	}
	if p.PlantID != "" {
		if _, ok := catalog.GetHousePlant(p.PlantID); !ok {
			return Invalid("unknown plant %q", p.PlantID)
		}
		p.CustomName = ""
	} else if p.CustomName == "" {
		return Invalid("choose the plant or type its name")
	}
	if len(p.CustomName) > 80 || len(p.Method) > 60 {
		return Invalid("a name is too long")
	}
	if p.Started <= 0 || p.Started > 100000 {
		return Invalid("give how many you started (1 or more)")
	}
	if p.Rooted < 0 || p.Lost < 0 || p.Kept < 0 || p.Sold < 0 {
		return Invalid("counts can't be negative")
	}
	if p.Rooted > p.Started {
		return Invalid("more rooted than started")
	}
	if p.Sold+p.Lost+p.Kept > p.Started {
		return Invalid("sold, lost and kept add up to more than were started")
	}
	if p.Sold+p.Kept > p.Rooted {
		return Invalid("sold and kept add up to more than have rooted")
	}
	if p.StartedOn == "" {
		p.StartedOn = s.today(farmID)
	}
	if _, err := ParseDate(p.StartedOn); err != nil {
		return err
	}
	if p.Stage == "" {
		p.Stage = "rooting"
	}
	if !propStages[p.Stage] {
		return Invalid("stage must be rooting, growing, ready or closed")
	}
	return nil
}

// CreatePropagation starts a batch.
func (s *Store) CreatePropagation(ctx context.Context, farmID, userID string, p Propagation) (Propagation, error) {
	p.Sold = 0
	if err := s.validateProp(ctx, farmID, &p); err != nil {
		return p, err
	}
	p.ID = NewID()
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		_, code, err := freeNumber(ctx, tx, farmID, "propagation", 0, "propagations", "code", func(n int) string { return LocationCode("PRP", n) })
		if err != nil {
			return err
		}
		p.Code = code
		if _, err := tx.ExecContext(ctx, `INSERT INTO propagations(id,farm_id,code,plant_id,custom_name,parent_id,method,started_on,started,rooted,sold,lost,kept,stage,notes,created_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,0,?,?,?,?,?)`, p.ID, farmID, p.Code, p.PlantID, p.CustomName, p.ParentID, p.Method, p.StartedOn, p.Started, p.Rooted, p.Lost, p.Kept, p.Stage, strings.TrimSpace(p.Notes), s.stamp()); err != nil {
			return err
		}
		return s.Audit(ctx, tx, farmID, userID, "propagation.create", "propagation", p.ID, p.Code)
	})
	if err != nil {
		return p, err
	}
	return s.GetPropagation(ctx, farmID, p.ID)
}

// UpdatePropagation changes counts, stage and notes (sales go through SellPropagation).
func (s *Store) UpdatePropagation(ctx context.Context, farmID, userID, id string, p Propagation) (Propagation, error) {
	cur, err := s.GetPropagation(ctx, farmID, id)
	if err != nil {
		return p, err
	}
	p.PlantID, p.CustomName, p.ParentID, p.Sold = cur.PlantID, cur.CustomName, cur.ParentID, cur.Sold
	if p.StartedOn == "" {
		p.StartedOn = cur.StartedOn
	}
	if err := s.validateProp(ctx, farmID, &p); err != nil {
		return p, err
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE propagations SET method=?, started_on=?, started=?, rooted=?, lost=?, kept=?, stage=?, notes=? WHERE id=? AND farm_id=?`,
		p.Method, p.StartedOn, p.Started, p.Rooted, p.Lost, p.Kept, p.Stage, strings.TrimSpace(p.Notes), id, farmID); err != nil {
		return p, err
	}
	_ = s.Audit(ctx, s.DB, farmID, userID, "propagation.update", "propagation", id, cur.Code)
	return s.GetPropagation(ctx, farmID, id)
}

// SellPropagation records plants sold from a batch, with the income.
func (s *Store) SellPropagation(ctx context.Context, farmID, userID, currency, id string, count int, priceMinor int64, date, buyer string) (Propagation, error) {
	p, err := s.GetPropagation(ctx, farmID, id)
	if err != nil {
		return p, err
	}
	if p.Sellable == 0 {
		return p, Invalid("no rooted plants are left to sell in this batch; update how many have rooted first")
	}
	if count <= 0 || count > p.Sellable {
		return p, Invalid("you can sell 1 to %d rooted plants from this batch", p.Sellable)
	}
	if priceMinor < 0 {
		return p, Invalid("price can't be negative")
	}
	if date == "" {
		date = s.today(farmID)
	}
	if _, err := ParseDate(date); err != nil {
		return p, err
	}
	if date > s.today(farmID) {
		return p, Invalid("the date can't be in the future")
	}
	err = s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE propagations SET sold = sold + ? WHERE id=? AND started - sold - lost - kept >= ? AND rooted - sold - kept >= ?`, count, id, count, count); err != nil {
			return err
		}
		if priceMinor > 0 {
			desc := fmt.Sprintf("%d × %s (%s)", count, p.Name, p.Code)
			if buyer = strings.TrimSpace(buyer); buyer != "" {
				desc += " to " + buyer
			}
			if _, err := s.insertMoney(ctx, tx, farmID, userID, MoneyEntry{ID: NewID(), Kind: "income", Category: "plant_sale", AmountMinor: priceMinor, Currency: currency,
				Date: date, Description: desc, LinkType: "propagation", LinkID: id}); err != nil {
				return err
			}
		}
		return s.Audit(ctx, tx, farmID, userID, "propagation.sell", "propagation", id, fmt.Sprintf("%d sold", count))
	})
	if err != nil {
		return p, err
	}
	return s.GetPropagation(ctx, farmID, id)
}

// GetPropagation returns one batch with its sales income.
func (s *Store) GetPropagation(ctx context.Context, farmID, id string) (Propagation, error) {
	p, err := s.scanProp(s.DB.QueryRowContext(ctx, `SELECT `+propCols+` FROM propagations p LEFT JOIN houseplants h ON h.id=p.parent_id WHERE p.id=? AND p.farm_id=?`, id, farmID))
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	if err != nil {
		return p, err
	}
	err = s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount_minor),0) FROM money_entries WHERE farm_id=? AND link_type='propagation' AND link_id=? AND kind='income' AND voided_at IS NULL`, farmID, id).Scan(&p.IncomeMinor)
	return p, err
}

// ListPropagations lists batches, open ones first.
func (s *Store) ListPropagations(ctx context.Context, farmID string) ([]Propagation, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+propCols+` FROM propagations p LEFT JOIN houseplants h ON h.id=p.parent_id WHERE p.farm_id=?
		ORDER BY p.stage='closed', p.started_on DESC`, farmID)
	if err != nil {
		return nil, err
	}
	out := []Propagation{}
	for rows.Next() {
		p, err := s.scanProp(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	inc := map[string]int64{}
	irows, err := s.DB.QueryContext(ctx, `SELECT link_id, SUM(amount_minor) FROM money_entries WHERE farm_id=? AND link_type='propagation' AND kind='income' AND voided_at IS NULL GROUP BY link_id`, farmID)
	if err != nil {
		return nil, err
	}
	defer irows.Close()
	for irows.Next() {
		var id string
		var v int64
		if err := irows.Scan(&id, &v); err != nil {
			return nil, err
		}
		inc[id] = v
	}
	for i := range out {
		out[i].IncomeMinor = inc[out[i].ID]
	}
	return out, irows.Err()
}

// ---------- Identification requests ----------

// PlantIDRequest is one identification (from a photo) or look-up (by name).
type PlantIDRequest struct {
	ID         string          `json:"id"`
	Status     string          `json:"status"`
	Kind       string          `json:"kind"`
	Query      string          `json:"query"`
	Result     json.RawMessage `json:"result"`
	Error      string          `json:"error"`
	CreatedAt  string          `json:"created_at"`
	FinishedAt *string         `json:"finished_at"`
}

const pidCols = `id, status, kind, query, result, error, created_at, finished_at`

func scanPID(sc interface{ Scan(...any) error }) (PlantIDRequest, error) {
	var p PlantIDRequest
	var res string
	err := sc.Scan(&p.ID, &p.Status, &p.Kind, &p.Query, &res, &p.Error, &p.CreatedAt, &p.FinishedAt)
	p.Result = json.RawMessage(res)
	return p, err
}

// CreatePlantID opens a pending identification. Each farm runs at most two at a time.
func (s *Store) CreatePlantID(ctx context.Context, farmID, userID, kind, query string) (PlantIDRequest, error) {
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM plant_ids WHERE farm_id=? AND status='pending'`, farmID).Scan(&n); err != nil {
		return PlantIDRequest{}, err
	}
	if n >= 2 {
		return PlantIDRequest{}, fmt.Errorf("%w: two identifications are already running; wait for them to finish", ErrConflict)
	}
	p := PlantIDRequest{ID: NewID(), Status: "pending", Kind: kind, Query: strings.TrimSpace(query), Result: json.RawMessage("{}"), CreatedAt: s.stamp()}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO plant_ids(id,farm_id,status,kind,query,created_by,created_at) VALUES (?,?,?,?,?,?,?)`, p.ID, farmID, p.Status, kind, p.Query, userID, p.CreatedAt)
	return p, err
}

// FinishPlantID stores the answer or why it failed.
func (s *Store) FinishPlantID(ctx context.Context, id string, result json.RawMessage, failure string) error {
	status := "done"
	if failure != "" {
		status, result = "failed", json.RawMessage("{}")
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE plant_ids SET status=?, result=?, error=?, finished_at=? WHERE id=? AND status='pending'`, status, string(result), failure, s.stamp(), id)
	return err
}

// GetPlantID returns one identification.
func (s *Store) GetPlantID(ctx context.Context, farmID, id string) (PlantIDRequest, error) {
	p, err := scanPID(s.DB.QueryRowContext(ctx, `SELECT `+pidCols+` FROM plant_ids WHERE id=? AND farm_id=?`, id, farmID))
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

// ListPlantIDs returns recent identifications.
func (s *Store) ListPlantIDs(ctx context.Context, farmID string) ([]PlantIDRequest, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+pidCols+` FROM plant_ids WHERE farm_id=? AND kind<>'crop' ORDER BY created_at DESC LIMIT 12`, farmID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PlantIDRequest{}
	for rows.Next() {
		p, err := scanPID(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// DeletePlantIDs removes finished identifications: one by id, or every finished one when id is empty.
// One still being worked on is kept, so its answer has somewhere to land.
func (s *Store) DeletePlantIDs(ctx context.Context, farmID, id string) (int64, error) {
	q, args := `DELETE FROM plant_ids WHERE farm_id=? AND status<>'pending'`, []any{farmID}
	if id != "" {
		q += ` AND id=?`
		args = append(args, id)
	}
	res, err := s.DB.ExecContext(ctx, q, args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// FailStalePlantIDs marks identifications left pending by a restart as failed.
func (s *Store) FailStalePlantIDs(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE plant_ids SET status='failed', error='the server restarted before the answer came; try again', finished_at=? WHERE status='pending'`, s.stamp())
	return err
}

// houseplantReminders adds watering, feeding and repotting tasks.
func (s *Store) houseplantReminders(ctx context.Context, farmID string, add func(Reminder)) error {
	today := s.today(farmID)
	plants, err := s.ListHousePlants(ctx, farmID)
	if err != nil {
		return err
	}
	for _, h := range plants {
		sc := h.Schedule
		if sc == nil {
			continue
		}
		name := h.Code + " " + h.Name
		if h.Nickname != "" {
			name = h.Nickname + " (" + h.Name + ")"
		}
		switch sc.WaterStatus {
		case "due":
			add(Reminder{Kind: "plant_water", Level: "info", Date: sc.NextWater, Title: "Check and water " + name, SubjectType: "houseplant", SubjectID: h.ID, SubjectTag: h.Code})
		case "unknown":
			add(Reminder{Kind: "plant_water", Level: "info", Date: sc.NextWater, Title: "Feel the soil of " + name + " and log when you water it, so the app can plan", SubjectType: "houseplant", SubjectID: h.ID, SubjectTag: h.Code})
		}
		if sc.FeedStatus == "due" {
			add(Reminder{Kind: "plant_feed", Level: "info", Date: notBefore(sc.NextFeed, today), Title: "Feed " + name, SubjectType: "houseplant", SubjectID: h.ID, SubjectTag: h.Code})
		}
		if sc.RepotStatus == "due" && sc.Season != "rest" {
			add(Reminder{Kind: "plant_repot", Level: "info", Date: notBefore(sc.RepotDue, today), Title: "Repot " + name + " (a pot 2–5 cm wider)", SubjectType: "houseplant", SubjectID: h.ID, SubjectTag: h.Code})
		}
	}
	props, err := s.ListPropagations(ctx, farmID)
	if err != nil {
		return err
	}
	for _, p := range props {
		if p.Stage != "closed" && p.Stage != "ready" && p.ReadyAround != "" && p.ReadyAround <= s.today(farmID) && p.Available > 0 {
			add(Reminder{Kind: "prop_ready", Level: "info", Date: p.ReadyAround, Title: fmt.Sprintf("%s: %d %s may be ready to pot up or sell", p.Code, p.Available, p.Name), SubjectType: "propagation", SubjectID: p.ID, SubjectTag: p.Code})
		}
	}
	return nil
}

// notBefore keeps a feeding or repotting reminder from reading "171 days overdue": for these,
// how late it is says nothing useful, only that it is due now.
func notBefore(date, today string) string {
	if date < today {
		return today
	}
	return date
}
