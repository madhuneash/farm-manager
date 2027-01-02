package farm

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/madhuneash/farm-manager/internal/advisor"
	"github.com/madhuneash/farm-manager/internal/catalog"
)

// AreaUnits are the area units a farm can see its land in, as square metres per unit.
var AreaUnits = map[string]float64{
	"m2": 1, "sqft": 0.09290304, "cent": 40.468564224, "guntha": 101.17141056, "acre": 4046.8564224, "hectare": 10000,
}

// Land is the farm's land: total area, where it is (for local weather) and the main soil type.
type Land struct {
	TotalAreaM2 float64  `json:"total_area_m2"`
	AreaUnit    string   `json:"area_unit"`
	Latitude    *float64 `json:"latitude"`
	Longitude   *float64 `json:"longitude"`
	Soil        string   `json:"soil"`
	WaterSource string   `json:"water_source"`
	District    string   `json:"district"` // for local disease alerts; the state is the farm's region
	UsedAreaM2  float64  `json:"used_area_m2"`
	FreeAreaM2  float64  `json:"free_area_m2"` // what no plot covers yet; 0 when the total isn't set
	Full        bool     `json:"full"`         // the total is set and plots cover all of it
	PlotCount   int      `json:"plot_count"`
}

var soils = map[string]bool{"": true, "sandy": true, "loam": true, "clay": true}

// GetLand returns the land settings, with defaults when none were saved yet.
func (s *Store) GetLand(ctx context.Context, farmID string) (Land, error) {
	l := Land{AreaUnit: "acre"}
	err := s.DB.QueryRowContext(ctx, `SELECT total_area_m2, area_unit, latitude, longitude, soil, water_source, district FROM land WHERE farm_id=?`, farmID).
		Scan(&l.TotalAreaM2, &l.AreaUnit, &l.Latitude, &l.Longitude, &l.Soil, &l.WaterSource, &l.District)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return l, err
	}
	err = s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(area_m2),0), COUNT(*) FROM plots WHERE farm_id=?`, farmID).Scan(&l.UsedAreaM2, &l.PlotCount)
	if l.TotalAreaM2 > 0 {
		l.FreeAreaM2 = math.Max(0, l.TotalAreaM2-l.UsedAreaM2)
		// Areas typed as "0.33 acres" leave slivers: under a thousandth of the land is nothing to plant.
		l.Full = l.FreeAreaM2 < l.TotalAreaM2/1000
	}
	return l, err
}

// AreaText is an area as the farm reads it: "1.5 acres".
func AreaText(m2 float64, unit string) string {
	names := map[string]string{"m2": "m²", "sqft": "sq ft", "cent": "cents", "guntha": "guntha", "acre": "acres", "hectare": "hectares"}
	per, name := AreaUnits[unit], names[unit]
	if per == 0 {
		per, name = 1, "m²"
	}
	v := math.Round(m2/per*100) / 100
	if v == 1 && (unit == "acre" || unit == "cent" || unit == "hectare") {
		name = unit
	}
	return strconv.FormatFloat(v, 'f', -1, 64) + " " + name
}

// SetLand saves the land settings.
func (s *Store) SetLand(ctx context.Context, farmID, userID string, l Land) (Land, error) {
	if _, ok := AreaUnits[l.AreaUnit]; !ok {
		return l, Invalid("unknown area unit %q", l.AreaUnit)
	}
	if l.TotalAreaM2 < 0 || math.IsNaN(l.TotalAreaM2) || l.TotalAreaM2 > 1e10 {
		return l, Invalid("total area must be a positive number")
	}
	if (l.Latitude == nil) != (l.Longitude == nil) {
		return l, Invalid("give both latitude and longitude, or neither")
	}
	if l.Latitude != nil && (*l.Latitude < -90 || *l.Latitude > 90 || *l.Longitude < -180 || *l.Longitude > 180) {
		return l, Invalid("latitude must be -90 to 90 and longitude -180 to 180")
	}
	if !soils[l.Soil] {
		return l, Invalid("soil must be sandy, loam or clay")
	}
	cur, err := s.GetLand(ctx, farmID)
	if err != nil {
		return l, err
	}
	if l.TotalAreaM2 > 0 && cur.UsedAreaM2 > l.TotalAreaM2*1.0001 {
		return l, Invalid("the plots already cover more than that; shrink or remove plots first")
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO land(farm_id,total_area_m2,area_unit,latitude,longitude,soil,water_source,district,updated_at) VALUES (?,?,?,?,?,?,?,?,?)
		ON CONFLICT(farm_id) DO UPDATE SET total_area_m2=excluded.total_area_m2, area_unit=excluded.area_unit, latitude=excluded.latitude,
		longitude=excluded.longitude, soil=excluded.soil, water_source=excluded.water_source, district=excluded.district, updated_at=excluded.updated_at`,
		farmID, l.TotalAreaM2, l.AreaUnit, l.Latitude, l.Longitude, l.Soil, strings.TrimSpace(l.WaterSource), clipRunes(strings.TrimSpace(l.District), 80), s.stamp())
	if err != nil {
		return l, err
	}
	_ = s.Audit(ctx, s.DB, farmID, userID, "land.update", "land", farmID, fmt.Sprintf("%.0f m²", l.TotalAreaM2))
	return s.GetLand(ctx, farmID)
}

// Plot is one partition of the land with what grows on it.
type Plot struct {
	ID         string  `json:"id"`
	Code       string  `json:"code"`
	Name       string  `json:"name"`
	AreaM2     float64 `json:"area_m2"`
	CropID     string  `json:"crop_id"`
	CropName   string  `json:"crop_name"`
	Variety    string  `json:"variety"`
	Status     string  `json:"status"`
	PlantedOn  *string `json:"planted_on"`
	Method     string  `json:"method"`
	Irrigation string  `json:"irrigation"`
	EmitterLPH float64 `json:"emitter_lph"`   // drip: one dripper, litres per hour (0 = not known)
	Emitters   int     `json:"emitters"`      // drip: drippers on the plot
	Sprinkler  float64 `json:"sprinkler_mmh"` // sprinkler: mm of water an hour
	Soil       string  `json:"soil"`
	Notes      string  `json:"notes"`
	CreatedAt  string  `json:"created_at"`
	Icon       string  `json:"icon"`
	Category   string  `json:"category"`

	CropInfo      *catalog.CropInfo `json:"crop_info,omitempty"` // details of a crop that isn't in the guide
	Crops         []PlotCrop        `json:"crops"`               // more crops in the same field
	ShareM2       float64           `json:"share_m2"`            // the ground its own crop has
	TreeCrop      bool              `json:"tree_crop"`           // counted one by one
	Trees         *int              `json:"trees"`               // standing now; null until counted
	TreesLost     int               `json:"trees_lost"`
	TreesReplaced int               `json:"trees_replaced"`
	TreeStage     *string           `json:"tree_stage"` // the stage the farmer chose; "" goes by age
	TreeAge
	extra string // set when this stands for one of its further crops
}

var (
	plotStatuses = map[string]bool{"planned": true, "growing": true, "harvested": true, "fallow": true}
	plotMethods  = map[string]bool{"organic": true, "inorganic": true, "mixed": true}
	irrigations  = map[string]bool{"drip": true, "sprinkler": true, "flood": true, "manual": true, "rainfed": true}
)

const plotCols = `id, code, name, area_m2, crop_id, crop_name, variety, status, planted_on, method, irrigation, soil, notes, created_at, emitter_lph, emitters, sprinkler_mmh, crop_info, tree_stage`

func scanPlot(sc interface{ Scan(...any) error }) (Plot, error) {
	var p Plot
	var info string
	err := sc.Scan(&p.ID, &p.Code, &p.Name, &p.AreaM2, &p.CropID, &p.CropName, &p.Variety, &p.Status, &p.PlantedOn, &p.Method, &p.Irrigation, &p.Soil, &p.Notes, &p.CreatedAt, &p.EmitterLPH, &p.Emitters, &p.Sprinkler, &info, &p.TreeStage)
	if err != nil {
		return p, err
	}
	p.CropInfo = readInfo(info)
	p.fill()
	return p, nil
}

// fill adds the display name and icon from the catalog.
func (p *Plot) fill() {
	switch p.CropID {
	case "":
		p.Icon, p.Category = "🟫", "fallow"
		if p.CropName == "" {
			p.CropName = "Nothing planted"
		}
	case "custom":
		p.Icon, p.Category = "🌱", "other"
		if i := p.CropInfo; i != nil {
			if i.Icon != "" {
				p.Icon = i.Icon
			}
			if i.Category != "" {
				p.Category = i.Category
			}
		}
	default:
		if c, ok := catalog.GetCrop(p.CropID); ok {
			p.CropName, p.Icon, p.Category = c.Name, c.Icon, c.Category
		}
	}
}

func (s *Store) validatePlot(ctx context.Context, farmID, selfID string, p *Plot) error {
	p.Name = strings.TrimSpace(p.Name)
	p.CropName = strings.TrimSpace(p.CropName)
	p.Variety = strings.TrimSpace(p.Variety)
	if !(p.AreaM2 > 0) || p.AreaM2 > 1e10 {
		return Invalid("area must be more than zero")
	}
	switch p.CropID {
	case "":
		p.CropName = ""
	case "custom":
		if p.CropName == "" {
			return Invalid("give the crop's name")
		}
		if len(p.CropName) > 60 {
			return Invalid("crop name is too long")
		}
	default:
		if _, ok := catalog.GetCrop(p.CropID); !ok {
			return Invalid("unknown crop %q", p.CropID)
		}
		p.CropName, p.CropInfo = "", nil
	}
	if p.Status == "" {
		p.Status = "planned"
	}
	if p.Method == "" {
		p.Method = "organic"
	}
	if p.Irrigation == "" {
		p.Irrigation = "manual"
	}
	switch {
	case !plotStatuses[p.Status]:
		return Invalid("choose whether the field is planned, growing, harvested or empty")
	case !plotMethods[p.Method]:
		return Invalid("choose organic, inorganic or mixed farming")
	case !irrigations[p.Irrigation]:
		return Invalid("choose how the field is watered from the list")
	case !soils[p.Soil]:
		return Invalid("choose the soil from the list")
	}
	if p.EmitterLPH < 0 || p.EmitterLPH > 100 || p.Emitters < 0 || p.Emitters > 1000000 || p.Sprinkler < 0 || p.Sprinkler > 100 {
		return Invalid("dripper flow (0–100 L/h), dripper count or sprinkler rate (0–100 mm/h) is out of range")
	}
	if p.PlantedOn != nil && *p.PlantedOn == "" {
		p.PlantedOn = nil
	}
	if p.PlantedOn != nil {
		if _, err := ParseDate(*p.PlantedOn); err != nil {
			return err
		}
		if p.Status == "planned" && *p.PlantedOn <= s.today(farmID) {
			p.Status = "growing"
		}
		if p.Status == "growing" && *p.PlantedOn > addDays(s.today(farmID), 1) {
			return Invalid("a growing crop can't be planted in the future; mark the plot as planned")
		}
	}
	if p.Status == "growing" && p.PlantedOn == nil {
		t := s.today(farmID)
		p.PlantedOn = &t
	}
	if p.CropID == "" && p.Status == "growing" {
		return Invalid("choose a crop for a plot that is growing")
	}
	land, err := s.GetLand(ctx, farmID)
	if err != nil {
		return err
	}
	if land.TotalAreaM2 > 0 {
		var others, before float64
		if err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(CASE WHEN id<>? THEN area_m2 END),0), COALESCE(SUM(CASE WHEN id=? THEN area_m2 END),0) FROM plots WHERE farm_id=?`,
			selfID, selfID, farmID).Scan(&others, &before); err != nil {
			return err
		}
		// A plot that doesn't grow can always be saved, even if two devices together planned more than the land.
		if p.AreaM2 > before && others+p.AreaM2 > land.TotalAreaM2*1.0001 {
			free := math.Max(0, land.TotalAreaM2-others)
			if free-before < land.TotalAreaM2/1000 {
				return Invalid("the total land area is exhausted: all %s are in plots. Make the land bigger, or shrink a plot first", AreaText(land.TotalAreaM2, land.AreaUnit))
			}
			if before > 0 {
				return Invalid("this plot can be at most %s: the rest of the farm's %s is in other plots", AreaText(free, land.AreaUnit), AreaText(land.TotalAreaM2, land.AreaUnit))
			}
			return Invalid("only %s of land is free; the plots can't add up to more than the farm's %s", AreaText(free, land.AreaUnit), AreaText(land.TotalAreaM2, land.AreaUnit))
		}
	}
	return nil
}

// CreatePlot adds a partition of land.
func (s *Store) CreatePlot(ctx context.Context, farmID, userID string, p Plot) (Plot, error) {
	if err := s.validatePlot(ctx, farmID, "", &p); err != nil {
		return p, err
	}
	if err := checkTrees(p.Trees); err != nil {
		return p, err
	}
	var err error
	if p.TreeStage, err = keepStage(p.TreeStage, nil, false); err != nil {
		return p, err
	}
	p.ID = NewID()
	err = s.withTx(ctx, func(tx *sql.Tx) error {
		_, code, err := freeNumber(ctx, tx, farmID, "plot", 0, "plots", "code", func(n int) string { return LocationCode("PLT", n) })
		if err != nil {
			return err
		}
		p.Code = code
		if p.Name == "" {
			p.Name = p.Code
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO plots(farm_id, `+plotCols+`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, farmID,
			p.ID, p.Code, p.Name, p.AreaM2, p.CropID, p.CropName, p.Variety, p.Status, p.PlantedOn, p.Method, p.Irrigation, p.Soil, strings.TrimSpace(p.Notes), s.stamp(),
			p.EmitterLPH, p.Emitters, p.Sprinkler, infoJSON(p.CropInfo), *p.TreeStage)
		if err != nil {
			return err
		}
		return s.Audit(ctx, tx, farmID, userID, "plot.create", "plot", p.ID, p.Code)
	})
	if err != nil {
		return p, err
	}
	if p.CropID != "" {
		if err := s.setTrees(ctx, farmID, userID, p.ID, "", p.Trees, p.PlantedOn); err != nil {
			return p, err
		}
	}
	return s.GetPlot(ctx, farmID, p.ID)
}

// UpdatePlot changes a plot (crop, area, method ...). Starting a new season is an update with a new crop and date.
func (s *Store) UpdatePlot(ctx context.Context, farmID, userID, id string, p Plot) (Plot, error) {
	cur, err := s.GetPlot(ctx, farmID, id)
	if err != nil {
		return p, err
	}
	if p.CropInfo == nil && p.CropID == cur.CropID && strings.TrimSpace(p.CropName) == cur.CropName {
		p.CropInfo = cur.CropInfo // an app that doesn't know about details must not wipe them
	}
	if err := s.validatePlot(ctx, farmID, id, &p); err != nil {
		return p, err
	}
	if err := checkTrees(p.Trees); err != nil {
		return p, err
	}
	if p.Name == "" {
		p.Name = cur.Code
	}
	if p.TreeStage, err = keepStage(p.TreeStage, cur.TreeStage, CropKey(p.CropID, p.CropName) == CropKey(cur.CropID, cur.CropName)); err != nil {
		return p, err
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE plots SET name=?, area_m2=?, crop_id=?, crop_name=?, variety=?, status=?, planted_on=?, method=?, irrigation=?, soil=?, notes=?,
		emitter_lph=?, emitters=?, sprinkler_mmh=?, crop_info=?, tree_stage=? WHERE id=? AND farm_id=?`, p.Name, p.AreaM2, p.CropID, p.CropName, p.Variety, p.Status, p.PlantedOn, p.Method,
		p.Irrigation, p.Soil, strings.TrimSpace(p.Notes), p.EmitterLPH, p.Emitters, p.Sprinkler, infoJSON(p.CropInfo), *p.TreeStage, id, farmID)
	if err != nil {
		return p, err
	}
	_ = s.Audit(ctx, s.DB, farmID, userID, "plot.update", "plot", id, cur.Code)
	if cropLeft(cur.CropID, cur.CropName, cur.Status, cur.PlantedOn, p.CropID, p.CropName, p.PlantedOn) {
		if err := s.keepCrop(ctx, farmID, userID, id, cur.CropID, cur.CropName, cur.PlantedOn); err != nil {
			return p, err
		}
	}
	if p.CropID != "" && p.treeKey() != cur.treeKey() { // another crop now: its trees are counted afresh
		if err := s.setTrees(ctx, farmID, userID, id, "", p.Trees, p.PlantedOn); err != nil {
			return p, err
		}
	}
	return s.GetPlot(ctx, farmID, id)
}

// GetPlot returns one plot.
func (s *Store) GetPlot(ctx context.Context, farmID, id string) (Plot, error) {
	p, err := scanPlot(s.DB.QueryRowContext(ctx, `SELECT `+plotCols+` FROM plots WHERE id=? AND farm_id=?`, id, farmID))
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	if err != nil {
		return p, err
	}
	return p, s.attachCrops(ctx, farmID, []*Plot{&p})
}

// ListPlots lists the farm's plots by code.
func (s *Store) ListPlots(ctx context.Context, farmID string) ([]Plot, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+plotCols+` FROM plots WHERE farm_id=? ORDER BY code`, farmID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Plot{}
	for rows.Next() {
		p, err := scanPlot(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	ptrs := make([]*Plot, len(out))
	for i := range out {
		ptrs[i] = &out[i]
	}
	return out, s.attachCrops(ctx, farmID, ptrs)
}

// ---------- Work logs ----------

// PlotLog is one piece of work on a plot.
type PlotLog struct {
	ID            string         `json:"id"`
	PlotID        string         `json:"plot_id"`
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

// PlotLogTypes are the kinds of work that can be logged.
var PlotLogTypes = []string{"harvest", "labour", "fertilizer", "watering", "spray", "weeding", "pruning", "ploughing", "sowing", "observation", "note"}

func num(d map[string]any, k string) float64 {
	switch v := d[k].(type) {
	case float64:
		return v
	case json.Number:
		f, _ := v.Float64()
		return f
	}
	return 0
}

func dataStr(d map[string]any, k string) string {
	v, _ := d[k].(string)
	return strings.TrimSpace(v)
}

// AddPlotLog records work on a plot. A harvest with a price adds income; a fertilizer or spray with a cost adds a running cost.
func (s *Store) AddPlotLog(ctx context.Context, farmID, userID, currency string, l PlotLog) (PlotLog, error) {
	if len(l.ID) > 64 {
		return l, Invalid("id too long")
	}
	if l.ID != "" {
		var n int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM plot_logs WHERE id=?`, l.ID).Scan(&n); err != nil {
			return l, err
		}
		if n > 0 { // offline retry: already saved
			return s.getPlotLog(ctx, farmID, l.ID)
		}
	} else {
		l.ID = NewID()
	}
	valid := l.Type == treeLog // entered from its own form, not chosen in the list
	for _, t := range PlotLogTypes {
		valid = valid || t == l.Type
	}
	if !valid {
		return l, Invalid("unknown work type %q", l.Type)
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
	plot, err := s.GetPlot(ctx, farmID, l.PlotID)
	if err != nil {
		return l, err
	}
	if l.Data == nil {
		l.Data = map[string]any{}
	}
	if l.Type == treeLog {
		if plot, err = s.newTreeGroup(ctx, farmID, userID, plot, &l); err != nil {
			return l, err
		}
	}
	whole := plot
	extra := dataStr(l.Data, "plot_crop_id")
	if extra != "" { // work on one of the further crops
		found := false
		for _, c := range plot.Crops {
			if c.ID == extra {
				plot.CropName, found = c.CropName, true
			}
		}
		if !found {
			return l, Invalid("that crop isn't in this plot")
		}
	}
	for _, k := range []string{"qty_kg", "litres", "kg", "people", "price_minor", "cost_minor"} {
		if num(l.Data, k) < 0 {
			return l, Invalid("%s can't be negative", k)
		}
	}
	if l.Type == "harvest" {
		if err := checkHarvest(l.Data); err != nil {
			return l, err
		}
	}
	if l.Type == "harvest" {
		if err := s.harvestSanity(ctx, farmID, whole, extra, l); err != nil {
			return l, err
		}
	}
	if l.Type == "labour" && num(l.Data, "people") > 1000 {
		return l, Invalid("that is too many people")
	}
	if l.Type == treeLog {
		if err := s.checkTreeLog(whole, &l); err != nil {
			return l, err
		}
	}
	raw, err := json.Marshal(l.Data)
	if err != nil || len(raw) > 8<<10 {
		return l, Invalid("details are too large")
	}
	err = s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO plot_logs(id,farm_id,plot_id,type,date,data,notes,created_by,created_at) VALUES (?,?,?,?,?,?,?,?,?)`,
			l.ID, farmID, l.PlotID, l.Type, l.Date, string(raw), strings.TrimSpace(l.Notes), userID, s.stamp()); err != nil {
			return err
		}
		src := l.ID
		addMoney := func(kind, cat string, amount int64, desc string) error {
			if amount <= 0 {
				return nil
			}
			_, err := s.insertMoney(ctx, tx, farmID, userID, MoneyEntry{ID: NewID(), Kind: kind, Category: cat, AmountMinor: amount, Currency: currency,
				Date: l.Date, Description: desc, LinkType: "plot", LinkID: l.PlotID, SourceEventID: &src})
			return err
		}
		switch l.Type {
		case "harvest":
			if err := addMoney("income", "crop_sale", int64(num(l.Data, "price_minor")), fmt.Sprintf("%s harvest, %s", plot.CropName, plot.Code)); err != nil {
				return err
			}
			if v, _ := l.Data["end_season"].(bool); v {
				q, id := `UPDATE plots SET status='harvested' WHERE id=?`, l.PlotID
				if extra != "" {
					q, id = `UPDATE plot_crops SET status='harvested' WHERE id=?`, extra
				}
				if _, err := tx.ExecContext(ctx, q, id); err != nil {
					return err
				}
			}
		case "fertilizer":
			if err := addMoney("running", "fertilizer", int64(num(l.Data, "cost_minor")), fmt.Sprintf("Fertilizer for %s: %s", plot.Code, dataStr(l.Data, "product"))); err != nil {
				return err
			}
		case "spray":
			if err := addMoney("running", "crop_protection", int64(num(l.Data, "cost_minor")), fmt.Sprintf("Spray for %s: %s", plot.Code, dataStr(l.Data, "product"))); err != nil {
				return err
			}
		case "labour":
			if err := addMoney("running", "labour", int64(num(l.Data, "cost_minor")), strings.TrimSuffix(fmt.Sprintf("Labour for %s: %s", plot.Code, dataStr(l.Data, "work")), ": ")); err != nil {
				return err
			}
		case "weeding", "pruning":
			if err := addMoney("running", "labour", int64(num(l.Data, "cost_minor")), strings.ToUpper(l.Type[:1])+l.Type[1:]+" for "+plot.Code); err != nil {
				return err
			}
		case "ploughing":
			if err := addMoney("running", "labour", int64(num(l.Data, "cost_minor")), "Ploughing for "+plot.Code); err != nil {
				return err
			}
		case "sowing":
			if err := addMoney("running", "seeds", int64(num(l.Data, "cost_minor")), fmt.Sprintf("Seed / seedlings for %s", plot.Code)); err != nil {
				return err
			}
		}
		return s.Audit(ctx, tx, farmID, userID, "plot.log", "plot", l.PlotID, l.Type)
	})
	if err != nil {
		return l, err
	}
	return s.getPlotLog(ctx, farmID, l.ID)
}

const plotLogCols = `l.id, l.plot_id, l.type, l.date, l.data, l.notes, l.created_by, COALESCE(u.name,''), l.created_at, l.voided_at, l.void_reason`

func scanPlotLog(sc interface{ Scan(...any) error }) (PlotLog, error) {
	var l PlotLog
	var raw string
	if err := sc.Scan(&l.ID, &l.PlotID, &l.Type, &l.Date, &raw, &l.Notes, &l.CreatedBy, &l.CreatedByName, &l.CreatedAt, &l.VoidedAt, &l.VoidReason); err != nil {
		return l, err
	}
	l.Data = map[string]any{}
	_ = json.Unmarshal([]byte(raw), &l.Data)
	return l, nil
}

func (s *Store) getPlotLog(ctx context.Context, farmID, id string) (PlotLog, error) {
	l, err := scanPlotLog(s.DB.QueryRowContext(ctx, `SELECT `+plotLogCols+` FROM plot_logs l LEFT JOIN users u ON u.id=l.created_by WHERE l.id=? AND l.farm_id=?`, id, farmID))
	if errors.Is(err, sql.ErrNoRows) {
		return l, ErrNotFound
	}
	return l, err
}

// ListPlotLogs returns a plot's work, newest first.
func (s *Store) ListPlotLogs(ctx context.Context, farmID, plotID string, limit int) ([]PlotLog, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+plotLogCols+` FROM plot_logs l LEFT JOIN users u ON u.id=l.created_by
		WHERE l.farm_id=? AND l.plot_id=? ORDER BY l.date DESC, l.created_at DESC LIMIT ?`, farmID, plotID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PlotLog{}
	for rows.Next() {
		l, err := scanPlotLog(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// VoidPlotLog marks a wrong entry as void, with any money it created.
func (s *Store) VoidPlotLog(ctx context.Context, farmID, userID, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return Invalid("give a reason")
	}
	l, err := s.getPlotLog(ctx, farmID, id)
	if err != nil {
		return err
	}
	if l.VoidedAt != nil {
		return Invalid("already void")
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		now := s.stamp()
		if _, err := tx.ExecContext(ctx, `UPDATE plot_logs SET voided_at=?, void_reason=? WHERE id=?`, now, reason, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE money_entries SET voided_at=?, void_reason=? WHERE farm_id=? AND source_event_id=? AND voided_at IS NULL`, now, reason, farmID, id); err != nil {
			return err
		}
		return s.Audit(ctx, tx, farmID, userID, "plot.void", "plot", l.PlotID, reason)
	})
}

// ---------- Plan ----------

// PlotPlan builds the care plan for a plot. With network false only cached weather is used.
func (s *Store) PlotPlan(ctx context.Context, farmID, plotID, method string, network bool) (advisor.Plan, error) {
	p, err := s.GetPlot(ctx, farmID, plotID)
	if err != nil {
		return advisor.Plan{}, err
	}
	land, err := s.GetLand(ctx, farmID)
	if err != nil {
		return advisor.Plan{}, err
	}
	return s.planFor(ctx, farmID, p, land, method, network)
}

func (s *Store) planFor(ctx context.Context, farmID string, p Plot, land Land, method string, network bool) (advisor.Plan, error) {
	if method == "" || !plotMethods[method] {
		method = p.Method
	}
	part := 1.0 // its part of the field, for water logged for the whole of it
	if p.AreaM2 > 0 && p.ShareM2 > 0 {
		part = p.ShareM2 / p.AreaM2
	}
	in := advisor.Input{AreaM2: p.AreaM2 * part, Today: s.today(farmID), Irrigation: p.Irrigation, Soil: p.Soil, Method: method,
		Kit:  advisor.Kit{EmitterLPH: p.EmitterLPH, Emitters: int(math.Ceil(float64(p.Emitters) * part)), SprinklerMMH: p.Sprinkler},
		Herd: map[string]int{}, HerdCat: map[string]string{}, DoneDoses: map[string]bool{}}
	if in.Soil == "" {
		in.Soil = land.Soil
	}
	switch p.CropID {
	case "", "custom":
		in.Custom = true
		in.CropName = p.CropName
		if p.CropID == "" {
			in.CropName = "Fallow land"
		} else if p.CropInfo != nil {
			in.Crop, _ = p.CropInfo.Crop()
			in.Crop.Name = p.CropName
		}
	default:
		in.Crop, _ = catalog.GetCrop(p.CropID)
	}
	if in.Custom {
		in.Grass = catalog.GrassUse(p.CropName)
	}
	if p.PlantedOn != nil && (p.Status == "growing" || p.Status == "planned") {
		in.PlantedOn = *p.PlantedOn
	}
	if in.Custom && p.CropID != "" && p.CropInfo != nil && p.TreeCrop {
		info := factsOf(*p.CropInfo)
		in.Tree, in.Timber, in.FirstYield = true, info.Kind == "timber", info.FirstHarvest
		if len(info.RotationYears) == 2 {
			in.FirstYield = info.RotationYears[0] * 365
		}
		if c, ok := info.Crop(); ok {
			in.Crop = c
			in.Crop.Name = p.CropName
		}
		if p.Trees != nil {
			in.Trees = *p.Trees
		}
	}
	counts, err := s.HeadCounts(ctx, farmID)
	if err != nil {
		return advisor.Plan{}, err
	}
	for sp, c := range counts {
		in.Herd[sp] = c.Total
		if base, ok := catalog.Get(sp); ok {
			in.HerdCat[sp] = base.Category
		}
	}
	logs, err := s.ListPlotLogs(ctx, farmID, p.ID, 300)
	if err != nil {
		return advisor.Plan{}, err
	}
	for _, l := range logs {
		if l.VoidedAt != nil {
			continue
		}
		if l.Type == "fertilizer" && dataStr(l.Data, "plot_crop_id") == p.extra {
			if k := dataStr(l.Data, "dose"); k != "" {
				in.DoneDoses[k] = true
			}
		}
		if l.Type == "harvest" && dataStr(l.Data, "plot_crop_id") == p.extra && l.Date > in.LastHarvest {
			in.LastHarvest = l.Date
		}
		if l.Type == "watering" {
			if in.LastWatered == "" {
				in.LastWatered = l.Date
			}
			if l.Date >= addDays(in.Today, -30) {
				litres, _ := l.Data["litres"].(float64)
				in.Waterings = append(in.Waterings, advisor.Watering{Date: l.Date, Litres: litres * part})
			}
		}
	}
	if land.Latitude != nil && s.Weather != nil {
		if network {
			if w, err := s.Weather.Get(ctx, *land.Latitude, *land.Longitude); err == nil {
				in.Weather = w
			}
		} else {
			in.Weather = s.Weather.Cached(*land.Latitude, *land.Longitude)
		}
	}
	return advisor.Build(in), nil
}

// KeepWeatherFresh fetches the forecast for every farm with a location now and then every interval,
// so plans built from the cache (dashboards, lists, the assistant) always have recent weather.
func (s *Store) KeepWeatherFresh(ctx context.Context, every time.Duration, log *slog.Logger) {
	for {
		rows, err := s.DB.QueryContext(ctx, `SELECT latitude, longitude FROM land WHERE latitude IS NOT NULL AND longitude IS NOT NULL`)
		if err == nil {
			var places [][2]float64
			for rows.Next() {
				var p [2]float64
				if rows.Scan(&p[0], &p[1]) == nil {
					places = append(places, p)
				}
			}
			rows.Close()
			for _, p := range places {
				if _, err := s.Weather.Get(ctx, p[0], p[1]); err != nil && ctx.Err() == nil {
					log.Warn("weather refresh", "err", err)
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}

// ---------- Advice from the local agent ----------

// Advice is one request to the local agent and its answer.
type Advice struct {
	ID         string          `json:"id"`
	PlotID     string          `json:"plot_id"`
	Status     string          `json:"status"` // pending | done | failed
	Question   string          `json:"question"`
	Result     json.RawMessage `json:"result"`
	Error      string          `json:"error"`
	CreatedBy  string          `json:"created_by"`
	CreatedAt  string          `json:"created_at"`
	FinishedAt *string         `json:"finished_at"`
}

const adviceCols = `id, plot_id, status, question, result, error, created_by, created_at, finished_at`

func scanAdvice(sc interface{ Scan(...any) error }) (Advice, error) {
	var a Advice
	var res string
	err := sc.Scan(&a.ID, &a.PlotID, &a.Status, &a.Question, &res, &a.Error, &a.CreatedBy, &a.CreatedAt, &a.FinishedAt)
	a.Result = json.RawMessage(res)
	return a, err
}

// CreateAdvice opens a pending request. Only one request per plot runs at a time.
func (s *Store) CreateAdvice(ctx context.Context, farmID, plotID, userID, question string) (Advice, error) {
	question = strings.TrimSpace(question)
	if len(question) > 1000 {
		return Advice{}, Invalid("the question is too long (1000 characters at most)")
	}
	if _, err := s.GetPlot(ctx, farmID, plotID); err != nil {
		return Advice{}, err
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM advice WHERE plot_id=? AND status='pending'`, plotID).Scan(&n); err != nil {
		return Advice{}, err
	}
	if n > 0 {
		return Advice{}, fmt.Errorf("%w: the agent is already working on this plot", ErrConflict)
	}
	a := Advice{ID: NewID(), PlotID: plotID, Status: "pending", Question: question, Result: json.RawMessage("{}"), CreatedBy: userID, CreatedAt: s.stamp()}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO advice(id,farm_id,plot_id,status,question,created_by,created_at) VALUES (?,?,?,?,?,?,?)`,
		a.ID, farmID, plotID, a.Status, a.Question, userID, a.CreatedAt)
	return a, err
}

// FinishAdvice stores the agent's answer or the reason it failed.
func (s *Store) FinishAdvice(ctx context.Context, id string, result json.RawMessage, failure string) error {
	status := "done"
	if failure != "" {
		status = "failed"
		result = json.RawMessage("{}")
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE advice SET status=?, result=?, error=?, finished_at=? WHERE id=? AND status='pending'`,
		status, string(result), failure, s.stamp(), id)
	return err
}

// GetAdvice returns one advice record.
func (s *Store) GetAdvice(ctx context.Context, farmID, id string) (Advice, error) {
	a, err := scanAdvice(s.DB.QueryRowContext(ctx, `SELECT `+adviceCols+` FROM advice WHERE id=? AND farm_id=?`, id, farmID))
	if errors.Is(err, sql.ErrNoRows) {
		return a, ErrNotFound
	}
	return a, err
}

// ListAdvice returns a plot's advice, newest first.
func (s *Store) ListAdvice(ctx context.Context, farmID, plotID string) ([]Advice, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+adviceCols+` FROM advice WHERE farm_id=? AND plot_id=? ORDER BY created_at DESC LIMIT 20`, farmID, plotID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Advice{}
	for rows.Next() {
		a, err := scanAdvice(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// FailStaleAdvice marks requests left pending by a restart as failed.
func (s *Store) FailStaleAdvice(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE advice SET status='failed', error='the server restarted before the agent answered; ask again', finished_at=? WHERE status='pending'`, s.stamp())
	return err
}
