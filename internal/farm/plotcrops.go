package farm

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/madhuneash/farm-manager/internal/advisor"
	"github.com/madhuneash/farm-manager/internal/catalog"
)

// Several crops in one field. The plot keeps its own crop; each further crop is a PlotCrop with its own
// planting date, share of the field, plan and harvests.

// PlotCrop is one more crop growing in a plot.
type PlotCrop struct {
	ID        string            `json:"id"`
	PlotID    string            `json:"plot_id"`
	CropID    string            `json:"crop_id"` // in the crop guide, or "custom"
	CropName  string            `json:"crop_name"`
	CropInfo  *catalog.CropInfo `json:"crop_info,omitempty"`
	Variety   string            `json:"variety"`
	Status    string            `json:"status"` // planned | growing | harvested
	PlantedOn *string           `json:"planted_on"`
	AreaM2    float64           `json:"area_m2"` // 0 = an even share
	Notes     string            `json:"notes"`
	CreatedAt string            `json:"created_at"`
	Icon      string            `json:"icon"`
	Category  string            `json:"category"`
	ShareM2   float64           `json:"share_m2"` // the ground its plan is worked out for

	TreeCrop      bool `json:"tree_crop"` // counted one by one
	Trees         *int `json:"trees"`     // standing now; null until counted
	TreesLost     int  `json:"trees_lost"`
	TreesReplaced int  `json:"trees_replaced"`

	TreeStage *string `json:"tree_stage"` // the stage the farmer chose; "" goes by age
	TreeAge
}

func infoJSON(i *catalog.CropInfo) string {
	if i == nil {
		return ""
	}
	b, _ := json.Marshal(catalog.CleanCropInfo(*i))
	return string(b)
}

func readInfo(raw string) *catalog.CropInfo {
	if raw == "" {
		return nil
	}
	var i catalog.CropInfo
	if json.Unmarshal([]byte(raw), &i) != nil {
		return nil
	}
	return &i
}

// infoFor is what is known about a crop: its own looked-up details, or the built-in list.
func infoFor(cropID, name string, own *catalog.CropInfo) catalog.CropInfo {
	if cropID == "custom" || cropID == "" {
		if own != nil {
			i := *own
			i.Name = name
			return i
		}
		if catalog.GrassUse(name) != "" {
			return catalog.CropInfo{Name: name, Icon: "🌿", Category: "fodder", Kind: "perennial", Family: "Poaceae"}
		}
		return catalog.CropInfo{Name: name}
	}
	i, _ := catalog.GetCropInfo(cropID)
	return i
}

func (c *PlotCrop) growing() bool { return c.Status == "growing" || c.Status == "planned" }

const plotCropCols = `id, plot_id, crop_id, crop_name, crop_info, variety, status, planted_on, area_m2, notes, created_at, tree_stage`

// attachCrops adds the further crops to the plots and shares out the ground.
func (s *Store) attachCrops(ctx context.Context, farmID string, plots []*Plot) error {
	byID := map[string]*Plot{}
	for _, p := range plots {
		p.Crops, p.ShareM2 = []PlotCrop{}, p.AreaM2
		byID[p.ID] = p
	}
	if len(plots) == 0 {
		return nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+plotCropCols+` FROM plot_crops WHERE farm_id=? ORDER BY created_at, id`, farmID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var c PlotCrop
		var info string
		if err := rows.Scan(&c.ID, &c.PlotID, &c.CropID, &c.CropName, &info, &c.Variety, &c.Status, &c.PlantedOn, &c.AreaM2, &c.Notes, &c.CreatedAt, &c.TreeStage); err != nil {
			return err
		}
		c.CropInfo = readInfo(info)
		c.Icon, c.Category = "🌱", "other"
		if k, ok := catalog.GetCrop(c.CropID); ok {
			c.CropName, c.Icon, c.Category = k.Name, k.Icon, k.Category
		} else if c.CropInfo != nil {
			if c.CropInfo.Icon != "" {
				c.Icon = c.CropInfo.Icon
			}
			if c.CropInfo.Category != "" {
				c.Category = c.CropInfo.Category
			}
		}
		if p := byID[c.PlotID]; p != nil {
			p.Crops = append(p.Crops, c)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, p := range plots {
		left, even := p.AreaM2, 0
		if p.CropID != "" && (p.Status == "growing" || p.Status == "planned") {
			even++
		}
		for _, c := range p.Crops {
			if !c.growing() {
				continue
			}
			if c.AreaM2 > 0 {
				left -= c.AreaM2
			} else {
				even++
			}
		}
		if left < 0 {
			left = 0
		}
		each := left
		if even > 1 {
			each = left / float64(even)
		}
		p.ShareM2 = each
		for i := range p.Crops {
			if p.Crops[i].ShareM2 = p.Crops[i].AreaM2; p.Crops[i].ShareM2 == 0 {
				p.Crops[i].ShareM2 = each
			}
		}
	}
	rows.Close()
	return s.attachTrees(ctx, farmID, plots)
}

func (s *Store) checkPlotCrop(farmID string, p Plot, c *PlotCrop) error {
	if err := checkTrees(c.Trees); err != nil {
		return err
	}
	c.CropName, c.Variety = strings.TrimSpace(c.CropName), clipRunes(strings.TrimSpace(c.Variety), 60)
	c.Notes = clipRunes(strings.TrimSpace(c.Notes), 1000)
	if c.CropID == "custom" {
		if c.CropName == "" || len([]rune(c.CropName)) > 60 {
			return Invalid("give the crop's name (60 letters at most)")
		}
	} else {
		if _, ok := catalog.GetCrop(c.CropID); !ok {
			return Invalid("unknown crop %q", c.CropID)
		}
		c.CropName, c.CropInfo = "", nil
	}
	if c.PlantedOn = nilIfEmpty(c.PlantedOn); c.PlantedOn != nil {
		if _, err := ParseDate(*c.PlantedOn); err != nil {
			return err
		}
	}
	switch c.Status {
	case "", "growing", "planned":
		c.Status = "growing"
		if c.PlantedOn == nil {
			c.Status = "planned"
		} else if *c.PlantedOn > s.today(farmID) {
			c.Status = "planned"
		}
	case "harvested":
	default:
		return Invalid("a crop is planned, growing or harvested")
	}
	if c.AreaM2 < 0 {
		return Invalid("the area can't be negative")
	}
	if c.AreaM2 > 0 && c.growing() {
		used := c.AreaM2
		for _, o := range p.Crops {
			if o.ID != c.ID && o.growing() {
				used += o.AreaM2
			}
		}
		if used >= p.AreaM2 {
			return Invalid("the crops can't cover more than the plot: %.0f m² in all", p.AreaM2)
		}
	}
	return nil
}

// AddPlotCrop plants another crop in a plot.
func (s *Store) AddPlotCrop(ctx context.Context, farmID, userID, plotID string, c PlotCrop) (PlotCrop, error) {
	p, err := s.GetPlot(ctx, farmID, plotID)
	if err != nil {
		return c, err
	}
	if p.CropID == "" {
		return c, Invalid("choose the plot's first crop before adding another")
	}
	if len(p.Crops) >= 12 {
		return c, Invalid("a plot can have at most 12 more crops; remove a finished one first")
	}
	c.ID, c.PlotID = NewID(), plotID
	if c.TreeStage, err = keepStage(c.TreeStage, nil, false); err != nil {
		return c, err
	}
	if err := s.checkPlotCrop(farmID, p, &c); err != nil {
		return c, err
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO plot_crops(farm_id, `+plotCropCols+`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		farmID, c.ID, plotID, c.CropID, c.CropName, infoJSON(c.CropInfo), c.Variety, c.Status, c.PlantedOn, c.AreaM2, c.Notes, s.stamp(), *c.TreeStage); err != nil {
		return c, err
	}
	if err := s.setTrees(ctx, farmID, userID, plotID, c.ID, c.Trees, c.PlantedOn); err != nil {
		return c, err
	}
	return c, s.Audit(ctx, s.DB, farmID, userID, "plot.add_crop", "plot", plotID, c.CropID+" "+c.CropName)
}

func (s *Store) plotOfCrop(ctx context.Context, farmID, id string) (Plot, *PlotCrop, error) {
	var plotID string
	err := s.DB.QueryRowContext(ctx, `SELECT plot_id FROM plot_crops WHERE id=? AND farm_id=?`, id, farmID).Scan(&plotID)
	if errors.Is(err, sql.ErrNoRows) {
		return Plot{}, nil, ErrNotFound
	}
	if err != nil {
		return Plot{}, nil, err
	}
	p, err := s.GetPlot(ctx, farmID, plotID)
	if err != nil {
		return p, nil, err
	}
	for i := range p.Crops {
		if p.Crops[i].ID == id {
			return p, &p.Crops[i], nil
		}
	}
	return p, nil, ErrNotFound
}

// UpdatePlotCrop changes one of a plot's further crops.
func (s *Store) UpdatePlotCrop(ctx context.Context, farmID, userID, id string, c PlotCrop) error {
	p, cur, err := s.plotOfCrop(ctx, farmID, id)
	if err != nil {
		return err
	}
	c.ID = id
	if c.CropInfo == nil && c.CropID == cur.CropID && strings.TrimSpace(c.CropName) == cur.CropName {
		c.CropInfo = cur.CropInfo
	}
	if err := s.checkPlotCrop(farmID, p, &c); err != nil {
		return err
	}
	if c.TreeStage, err = keepStage(c.TreeStage, cur.TreeStage, CropKey(c.CropID, c.CropName) == CropKey(cur.CropID, cur.CropName)); err != nil {
		return err
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE plot_crops SET crop_id=?, crop_name=?, crop_info=?, variety=?, status=?, planted_on=?, area_m2=?, notes=?, tree_stage=? WHERE id=? AND farm_id=?`,
		c.CropID, c.CropName, infoJSON(c.CropInfo), c.Variety, c.Status, c.PlantedOn, c.AreaM2, c.Notes, *c.TreeStage, id, farmID); err != nil {
		return err
	}
	if cropLeft(cur.CropID, cur.CropName, cur.Status, cur.PlantedOn, c.CropID, c.CropName, c.PlantedOn) {
		if err := s.keepCrop(ctx, farmID, userID, p.ID, cur.CropID, cur.CropName, cur.PlantedOn); err != nil {
			return err
		}
	}
	if c.treeKey() != cur.treeKey() {
		if err := s.setTrees(ctx, farmID, userID, p.ID, id, c.Trees, c.PlantedOn); err != nil {
			return err
		}
	}
	return s.Audit(ctx, s.DB, farmID, userID, "plot.edit_crop", "plot", p.ID, id)
}

// RemovePlotCrop takes a crop added by mistake off the plot. One with a harvest is finished instead, so its yield stays.
func (s *Store) RemovePlotCrop(ctx context.Context, farmID, userID, id string) error {
	p, _, err := s.plotOfCrop(ctx, farmID, id)
	if err != nil {
		return err
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM plot_logs WHERE farm_id=? AND plot_id=? AND voided_at IS NULL AND json_extract(data,'$.plot_crop_id')=?
		AND NOT (type='trees' AND json_extract(data,'$.change') IN ('count','planted'))`, farmID, p.ID, id).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return Invalid("this crop has entries in the work log; mark it as harvested instead of removing it")
	}
	// How many trees it was said to have goes with it.
	if _, err := s.DB.ExecContext(ctx, `UPDATE plot_logs SET voided_at=?, void_reason='crop removed' WHERE farm_id=? AND plot_id=? AND type='trees' AND voided_at IS NULL
		AND json_extract(data,'$.plot_crop_id')=?`, s.stamp(), farmID, p.ID, id); err != nil {
		return err
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM plot_crops WHERE id=? AND farm_id=?`, id, farmID); err != nil {
		return err
	}
	return s.Audit(ctx, s.DB, farmID, userID, "plot.remove_crop", "plot", p.ID, id)
}

// asPlot is the plot seen as if this crop alone grew on its share, so the same plan can be made for it.
func (p Plot) asPlot(c PlotCrop) Plot {
	q := p
	q.CropID, q.CropName, q.CropInfo, q.Variety, q.Status, q.PlantedOn = c.CropID, c.CropName, c.CropInfo, c.Variety, c.Status, c.PlantedOn
	q.Icon, q.Category, q.ShareM2, q.extra = c.Icon, c.Category, c.ShareM2, c.ID
	q.TreeCrop, q.Trees = c.TreeCrop, c.Trees
	return q
}

// CropPlan is one further crop with its plan.
type CropPlan struct {
	Crop PlotCrop     `json:"crop"`
	Plan advisor.Plan `json:"plan"`
}

// PlotCropPlans makes the plan of each further crop in a plot.
func (s *Store) PlotCropPlans(ctx context.Context, farmID string, p Plot, method string) ([]CropPlan, error) {
	out := []CropPlan{}
	if len(p.Crops) == 0 {
		return out, nil
	}
	land, err := s.GetLand(ctx, farmID)
	if err != nil {
		return out, err
	}
	for _, c := range p.Crops {
		plan, err := s.planFor(ctx, farmID, p.asPlot(c), land, method, false)
		if err != nil {
			return out, err
		}
		out = append(out, CropPlan{c, plan})
	}
	return out, nil
}

// growingInfos lists what grows (or is planned) in a plot, leaving one crop out.
func (p Plot) growingInfos(except string) []catalog.CropInfo {
	var out []catalog.CropInfo
	seen := map[string]bool{} // trees of one kind and different ages are one crop here
	add := func(id, name string, own *catalog.CropInfo) {
		if k := CropKey(id, name); !seen[k] {
			seen[k] = true
			out = append(out, infoFor(id, name, own))
		}
	}
	if p.CropID != "" && except != "main" && (p.Status == "growing" || p.Status == "planned") {
		add(p.CropID, p.CropName, p.CropInfo)
	}
	for _, c := range p.Crops {
		if c.growing() && c.ID != except {
			add(c.CropID, c.CropName, c.CropInfo)
		}
	}
	return out
}

// PlotMix compares every pair of crops growing in a plot.
func PlotMix(p Plot) []catalog.Mix {
	out, list := []catalog.Mix{}, p.growingInfos("")
	for i := range list {
		for j := i + 1; j < len(list); j++ {
			out = append(out, catalog.CheckMix(list[i], list[j]))
		}
	}
	return out
}

// CheckCropFor compares a crop with everything already growing in a plot, before it is planted.
func (s *Store) CheckCropFor(ctx context.Context, farmID, plotID, cropID, name string, info *catalog.CropInfo) ([]catalog.Mix, error) {
	p, err := s.GetPlot(ctx, farmID, plotID)
	if err != nil {
		return nil, err
	}
	if info != nil {
		c := catalog.CleanCropInfo(*info)
		if g, ok := catalog.GetCropInfo(c.ID); ok && c.Origin == "guide" {
			c = g
		} else {
			c.ID = ""
		}
		info = &c
	}
	out, add := []catalog.Mix{}, infoFor(cropID, strings.TrimSpace(name), info)
	for _, have := range p.growingInfos("") {
		if strings.EqualFold(have.Name, add.Name) {
			continue // more of the same
		}
		out = append(out, catalog.CheckMix(have, add))
	}
	return out, nil
}
