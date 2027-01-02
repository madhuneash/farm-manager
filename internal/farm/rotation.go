package farm

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

// PastCrop is one crop that grew on a plot.
type PastCrop struct {
	ID        string `json:"id,omitempty"` // set when it can be removed
	PlotID    string `json:"plot_id"`
	CropID    string `json:"crop_id"`
	Name      string `json:"name"`
	Icon      string `json:"icon"`
	Family    string `json:"family"`
	Legume    bool   `json:"legume"`
	PlantedOn string `json:"planted_on"`
	EndedOn   string `json:"ended_on"` // "" while it grows
}

// NextCrop is a crop to grow next, or to avoid, with the reasons.
type NextCrop struct {
	CropID  string   `json:"crop_id"`
	Name    string   `json:"name"`
	Icon    string   `json:"icon"`
	Family  string   `json:"family"`
	Days    int      `json:"days"` // to the harvest
	Score   int      `json:"score"`
	Reasons []string `json:"reasons"`
}

// Rotation is the advice for one plot.
type Rotation struct {
	PlotID  string     `json:"plot_id"`
	Code    string     `json:"code"`
	Name    string     `json:"name"`
	Trees   bool       `json:"trees"` // a lasting crop: nothing follows it, but something can grow between
	Grass   bool       `json:"grass"` // pasture or hay: it stays for as long as it feeds the animals
	Growing string     `json:"growing"`
	FreeOn  string     `json:"free_on"` // when the ground is expected to be free; "" = now
	Past    []PastCrop `json:"past"`
	Good    []NextCrop `json:"good"`
	Avoid   []NextCrop `json:"avoid"`
	Tip     string     `json:"tip"`
}

// keepCrop writes down the crop that leaves a plot.
func (s *Store) keepCrop(ctx context.Context, farmID, userID, plotID, cropID, name string, planted *string) error {
	if cropID == "" || planted == nil || *planted == "" {
		return nil // nothing was in the ground
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO crop_history(id,farm_id,plot_id,crop_id,crop_name,planted_on,ended_on,created_by,created_at) VALUES (?,?,?,?,?,?,?,?,?)`,
		NewID(), farmID, plotID, cropID, name, *planted, s.today(farmID), userID, s.stamp())
	return err
}

// cropLeft is true when a crop that was in the ground gives way to another, or to a new sowing of the same.
func cropLeft(id, name, status string, planted *string, newID, newName string, newPlanted *string) bool {
	if id == "" || planted == nil || status == "planned" {
		return false
	}
	if CropKey(id, name) != CropKey(newID, newName) {
		return true
	}
	return newPlanted != nil && daysBetween(*planted, *newPlanted) > 45
}

// AddPastCrop writes down what grew on a plot before the app was used.
func (s *Store) AddPastCrop(ctx context.Context, farmID, userID string, c PastCrop) (PastCrop, error) {
	if _, err := s.GetPlot(ctx, farmID, c.PlotID); err != nil {
		return c, err
	}
	c.Name = clipRunes(strings.TrimSpace(c.Name), 80)
	if _, ok := catalog.GetCropInfo(c.CropID); !ok {
		if c.CropID = "custom"; c.Name == "" {
			return c, Invalid("choose or type the crop")
		}
	}
	if _, err := ParseDate(c.EndedOn); err != nil {
		return c, Invalid("choose when it was harvested")
	}
	if c.EndedOn > s.today(farmID) {
		return c, Invalid("the date can't be in the future")
	}
	c.ID = NewID()
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO crop_history(id,farm_id,plot_id,crop_id,crop_name,planted_on,ended_on,created_by,created_at) VALUES (?,?,?,?,?,?,?,?,?)`,
		c.ID, farmID, c.PlotID, c.CropID, c.Name, c.PlantedOn, c.EndedOn, userID, s.stamp()); err != nil {
		return c, err
	}
	return c, s.Audit(ctx, s.DB, farmID, userID, "plot.past_crop", "plot", c.PlotID, c.ID)
}

// RemovePastCrop takes one back.
func (s *Store) RemovePastCrop(ctx context.Context, farmID, userID, id string) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE crop_history SET deleted_at=? WHERE id=? AND farm_id=? AND deleted_at IS NULL`, s.stamp(), id, farmID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return s.Audit(ctx, s.DB, farmID, userID, "plot.past_crop_remove", "plot", id, "")
}

func (s *Store) pastCrops(ctx context.Context, farmID string) (map[string][]PastCrop, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, plot_id, crop_id, crop_name, planted_on, ended_on FROM crop_history WHERE farm_id=? AND deleted_at IS NULL ORDER BY ended_on DESC, created_at DESC`, farmID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]PastCrop{}
	for rows.Next() {
		var c PastCrop
		if err := rows.Scan(&c.ID, &c.PlotID, &c.CropID, &c.Name, &c.PlantedOn, &c.EndedOn); err != nil {
			return nil, err
		}
		describe(&c, nil)
		out[c.PlotID] = append(out[c.PlotID], c)
	}
	return out, rows.Err()
}

func describe(c *PastCrop, own *catalog.CropInfo) {
	i := infoFor(c.CropID, c.Name, own)
	if i.Name != "" {
		c.Name = i.Name
	}
	c.Icon, c.Family, c.Legume = i.Icon, i.Family, i.Legume
}

// heavyFeeders take much nitrogen out of the soil.
var heavyFeeders = map[string]bool{"Poaceae": true, "Solanaceae": true, "Brassicaceae": true, "Musaceae": true, "Malvaceae": true, "Zingiberaceae": true}

// restDays is how long a plant family should stay off a plot: about two years for the ones whose diseases live on in the soil.
func restDays(family string) int {
	switch family {
	case "Solanaceae", "Cucurbitaceae", "Brassicaceae", "Zingiberaceae", "Amaryllidaceae", "Malvaceae":
		return 730
	case "Poaceae":
		return 120 // rice after rice is common; still better with something between
	}
	return 300
}

// Rotations advises what to plant next on every plot, or on one.
func (s *Store) Rotations(ctx context.Context, farmID, plotID string) ([]Rotation, error) {
	plots, err := s.ListPlots(ctx, farmID)
	if err != nil {
		return nil, err
	}
	land, err := s.GetLand(ctx, farmID)
	if err != nil {
		return nil, err
	}
	past, err := s.pastCrops(ctx, farmID)
	if err != nil {
		return nil, err
	}
	warm := 0.0 // the last weeks' average, when the forecast is known
	if land.Latitude != nil && land.Longitude != nil {
		if w := s.Weather.Cached(*land.Latitude, *land.Longitude); w != nil && len(w.Past) > 0 {
			for _, d := range w.Past {
				warm += (d.TMaxC + d.TMinC) / 2
			}
			warm /= float64(len(w.Past))
		}
	}
	today := s.today(farmID)
	country, _, _, err := s.FarmPlace(ctx, farmID)
	if err != nil {
		return nil, err
	}
	out := []Rotation{}
	for _, p := range plots {
		if plotID != "" && p.ID != plotID {
			continue
		}
		r := Rotation{PlotID: p.ID, Code: p.Code, Name: p.Name, Past: []PastCrop{}, Good: []NextCrop{}, Avoid: []NextCrop{}}
		names := []string{}
		for _, c := range append([]Plot{p}, cropsOf(p)...) {
			if c.CropID == "" || c.PlantedOn == nil || c.Status == "planned" {
				continue
			}
			x := PastCrop{PlotID: p.ID, CropID: c.CropID, Name: c.CropName, PlantedOn: *c.PlantedOn}
			describe(&x, c.CropInfo)
			info := infoFor(c.CropID, c.CropName, c.CropInfo)
			if c.Status == "growing" {
				if !strings.Contains(", "+strings.Join(names, ", ")+",", ", "+x.Name+",") {
					names = append(names, x.Name)
				}
				if catalog.GrassUse(x.Name) != "" {
					r.Grass = true // it stays until the farmer ploughs it
				} else if info.Kind == "perennial" || info.Kind == "timber" {
					r.Trees = true
				} else if info.FirstHarvest > 0 {
					r.FreeOn = max(r.FreeOn, addDays(*c.PlantedOn, info.FirstHarvest))
				}
			} else {
				x.EndedOn = min(today, addDays(*c.PlantedOn, max(1, info.FirstHarvest)))
			}
			r.Past = append(r.Past, x)
		}
		r.Growing = strings.Join(names, ", ")
		if r.FreeOn != "" && r.FreeOn < today {
			r.FreeOn = "" // the harvest is due
		}
		r.Past = append(r.Past, past[p.ID]...)
		s.rank(&r, p, land, warm, today, country)
		out = append(out, r)
	}
	if plotID != "" && len(out) == 0 {
		return nil, ErrNotFound
	}
	return out, nil
}

func (s *Store) rank(r *Rotation, p Plot, land Land, warm float64, today, country string) {
	var last PastCrop
	if len(r.Past) > 0 {
		last = r.Past[0]
	}
	dry := p.Irrigation == "rainfed"
	start := max(today, r.FreeOn)
	for _, c := range catalog.CropInfos() {
		if c.Kind != "annual" || c.Tree || c.ID == "sugarcane" || !catalog.GrowsIn(c, country) {
			continue
		}
		n := NextCrop{CropID: c.ID, Name: c.Name, Icon: c.Icon, Family: c.Family, Days: c.FirstHarvest, Score: 50, Reasons: []string{}}
		bad := ""
		if r.Trees {
			for _, x := range r.Past {
				if x.EndedOn != "" {
					continue
				}
				m := catalog.CheckMix(infoFor(x.CropID, x.Name, nil), c)
				switch m.Level {
				case "good":
					n.Score += 25
					n.Reasons = append(n.Reasons, "Grows well between "+x.Name)
				case "caution", "bad", "avoid":
					n.Score -= 30
				}
			}
			if c.Legume {
				n.Score += 15
				n.Reasons = append(n.Reasons, "Feeds the soil with nitrogen")
			}
		} else {
			for _, x := range r.Past {
				if x.Family == "" || x.Family != c.Family || catalog.GrassUse(x.Name) != "" { // cereals do well after grass
					continue
				}
				end := x.EndedOn
				if end == "" {
					end = start
				}
				if gap := daysBetween(end, start); gap < restDays(c.Family) {
					bad = fmt.Sprintf("Same plant family as %s: its pests and diseases stay in the soil", x.Name)
					if x.CropID == c.ID {
						bad = fmt.Sprintf("%s grew here lately: give the soil a rest from it", x.Name)
					}
					break
				}
			}
			switch {
			case last.CropID == "" || bad != "":
			case catalog.GrassUse(last.Name) != "":
				if heavyFeeders[c.Family] {
					n.Score += 25
					n.Reasons = append(n.Reasons, fmt.Sprintf("Uses the fertility that %s built up", last.Name))
				} else {
					n.Score += 10
					n.Reasons = append(n.Reasons, "A break crop after grass, which carries pests such as leatherjackets")
				}
			case c.Legume && heavyFeeders[last.Family]:
				n.Score += 30
				n.Reasons = append(n.Reasons, fmt.Sprintf("Puts back the nitrogen that %s took out", last.Name))
			case c.Legume && !last.Legume:
				n.Score += 20
				n.Reasons = append(n.Reasons, "Feeds the soil with nitrogen")
			case last.Legume && heavyFeeders[c.Family]:
				n.Score += 25
				n.Reasons = append(n.Reasons, fmt.Sprintf("Uses the nitrogen %s left in the soil", last.Name))
			case last.Family != c.Family:
				n.Score += 10
				n.Reasons = append(n.Reasons, fmt.Sprintf("Another plant family, so pests of %s die out", last.Name))
			}
		}
		switch {
		case dry && (c.Water == "high" || c.Water == "flooded"):
			n.Score -= 35
		case dry && c.Water == "low":
			n.Score += 12
			n.Reasons = append(n.Reasons, "Needs little water, which suits a rain-fed plot")
		case !dry && c.Water == "flooded" && p.Irrigation != "flood":
			n.Score -= 30
		}
		if warm > 0 && len(c.TempC) == 2 && math.Abs(float64(daysBetween(today, start))) < 45 {
			switch {
			case warm < float64(c.TempC[0])-1 || warm > float64(c.TempC[1])+2:
				n.Score -= 25
			default:
				n.Score += 5
				n.Reasons = append(n.Reasons, fmt.Sprintf("The weather now suits it (%d to %d °C)", c.TempC[0], c.TempC[1]))
			}
		}
		if bad != "" {
			n.Reasons = []string{bad}
			r.Avoid = append(r.Avoid, n)
			continue
		}
		if n.Score >= 55 {
			r.Good = append(r.Good, n)
		}
	}
	sort.SliceStable(r.Good, func(i, j int) bool { return r.Good[i].Score > r.Good[j].Score })
	if len(r.Good) > 6 {
		r.Good = r.Good[:6]
	}
	if len(r.Avoid) > 6 {
		r.Avoid = r.Avoid[:6]
	}
	switch {
	case r.Grass:
		r.Tip = "Grass stays for as long as it feeds your animals, so nothing needs to follow it. These are for if you plough it up. Old grassland may be protected: ask before you plough."
	case r.Trees:
		r.Tip = "Lasting crops stay, so these are crops to grow between the rows. Keep them a metre away from the trunks."
	case last.CropID == "":
		r.Tip = "Add what grew here before, and the advice will fit this plot."
	default:
		r.Tip = "Follow a crop that feeds on the soil with a pulse, and leave two years between crops of the same family."
	}
}
