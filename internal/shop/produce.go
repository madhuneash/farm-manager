package shop

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/madhuneash/farm-manager/internal/agent"
	"github.com/madhuneash/farm-manager/internal/catalog"
	"github.com/madhuneash/farm-manager/internal/farm"
)

// What a crop can be sold as: a coconut tree gives coconuts, but also coir; spinach goes as whole plants, orchids as flowers.
// The usual list is there at once. The agent looks each plant up once, and what it finds comes first from then on.

// Choice is one thing to sell from a crop, ready to put on the website.
type Choice struct {
	Name     string     `json:"name"`
	Title    string     `json:"title"` // what customers see at first
	Category string     `json:"category"`
	Made     bool       `json:"made"`
	Needs    string     `json:"needs"`
	ByHand   bool       `json:"by_hand"` // its stock isn't the logged harvest: the farmer counts it
	Found    bool       `json:"found"`   // by the agent, not from the usual list
	Usual    *Shelf     `json:"usual,omitempty"`
	Sold     []SoldUnit `json:"sold"` // the commonest first
}

// SoldUnit is one unit it is sold in.
type SoldUnit struct {
	Label string `json:"label"`
	Unit  string `json:"unit"`            // piece | g
	Qty   int64  `json:"qty"`             // pieces or grams in one
	Guess bool   `json:"guess,omitempty"` // the agent guessed what one weighs: the farmer says before it counts
}

// PlantSales is what a crop can be sold as, and how the agent's look-up stands.
type PlantSales struct {
	Crop    string         `json:"crop"`
	Choices []Choice       `json:"choices"`
	Status  string         `json:"status"` // "" = never asked | looking | done | failed
	Error   string         `json:"error,omitempty"`
	FoundOn string         `json:"found_on,omitempty"`
	Sources []agent.Source `json:"sources"`
	CanAsk  bool           `json:"can_ask"`
	Units   []SoldUnit     `json:"units"` // for something that isn't in the list
}

// lookFor is how long a look-up may take before it counts as broken off, for example by a restart.
const lookFor = time.Hour

type plant struct{ key, id, name, scientific, category string }

func (s *Service) plant(ctx context.Context, farmID, plotID, product string) (plant, error) {
	var p plant
	var info string
	query, args := `SELECT crop_id,crop_name,COALESCE(crop_info,'') FROM plots WHERE id=? AND farm_id=?`, []any{plotID, farmID}
	if product != "" {
		query, args = `SELECT c.crop_id,c.crop_name,COALESCE(c.crop_info,'') FROM plot_crops c JOIN plots p ON p.id=c.plot_id WHERE c.id=? AND p.id=? AND p.farm_id=?`, []any{product, plotID, farmID}
	}
	err := s.DB.QueryRowContext(ctx, query, args...).Scan(&p.id, &p.name, &info)
	if errors.Is(err, sql.ErrNoRows) {
		return p, farm.ErrNotFound
	}
	if err != nil {
		return p, err
	}
	if p.id == "" {
		return p, farm.Invalid("nothing grows in this plot now")
	}
	known, _ := catalog.GetCropInfo(p.id)
	if info != "" {
		var own catalog.CropInfo
		if json.Unmarshal([]byte(info), &own) == nil && own.Name != "" {
			known = own
		}
	}
	p.scientific, p.category = known.Scientific, known.Category
	if p.name == "" {
		p.name = known.Name
	}
	p.key = farm.FindKey(p.id, p.name)
	return p, nil
}

// PlantSales lists what a crop can be sold as.
func (s *Service) PlantSales(ctx context.Context, farmID, plotID, product string) (PlantSales, error) {
	p, err := s.plant(ctx, farmID, plotID, product)
	if err != nil {
		return PlantSales{}, err
	}
	out := PlantSales{Crop: p.name, Sources: []agent.Source{}, Units: []SoldUnit{{Label: "1 kg", Unit: "g", Qty: 1000}, {Label: "500 g", Unit: "g", Qty: 500}, {Label: "250 g", Unit: "g", Qty: 250}, {Label: "100 g", Unit: "g", Qty: 100}, {Label: "5 kg", Unit: "g", Qty: 5000}, {Label: "25 kg", Unit: "g", Qty: 25000},
		{Label: "each", Unit: "piece", Qty: 1}, {Label: "bunch", Unit: "piece", Qty: 1}, {Label: "bundle", Unit: "piece", Qty: 1}, {Label: "dozen", Unit: "piece", Qty: 1}, {Label: "1 litre", Unit: "piece", Qty: 1}, {Label: "500 ml", Unit: "piece", Qty: 1}, {Label: "pack", Unit: "piece", Qty: 1}, {Label: "bag", Unit: "piece", Qty: 1}}}
	var raw, started string
	err = s.DB.QueryRowContext(ctx, `SELECT status,result,error,started_at,finished_at FROM shop_produce WHERE farm_id=? AND crop_key=?`, farmID, p.key).Scan(&out.Status, &raw, &out.Error, &started, &out.FoundOn)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return out, err
	}
	if out.Status == "looking" && s.brokenOff(started) {
		out.Status, out.Error = "failed", "the search was broken off; try again"
	}
	var found agent.ProduceResult
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &found); err != nil {
			return out, err
		}
		out.Sources = append(out.Sources, found.Sources...)
	}
	for _, x := range catalog.MoreProduce(p.id, p.name, p.category, found.Items) {
		out.Choices = append(out.Choices, choice(p, x))
	}
	return out, nil
}

func (s *Service) brokenOff(started string) bool {
	t, err := time.Parse(time.RFC3339, started)
	return err != nil || s.Now().Sub(t) > lookFor
}

func choice(p plant, x catalog.Produce) Choice {
	c := Choice{Name: x.Name, Title: titleOf(p.name, x.Name), Category: x.Category, Made: x.Made, Needs: x.Needs, Found: x.Found}
	// The logged harvest is in kg, so only what is weighed, or whose weight is known, can be taken from it.
	c.ByHand = !x.Main || x.Units[0].Grams == 0
	for _, u := range x.Units {
		weighed := u.Grams > 0
		switch {
		case !c.ByHand && weighed:
			c.Sold = append(c.Sold, SoldUnit{Label: u.Label, Unit: "g", Qty: u.Grams, Guess: u.Guess})
		case c.ByHand && catalog.LabelGrams(u.Label) > 0:
			c.Sold = append(c.Sold, SoldUnit{Label: u.Label, Unit: "g", Qty: u.Grams})
		case c.ByHand:
			c.Sold = append(c.Sold, SoldUnit{Label: u.Label, Unit: "piece", Qty: 1})
		}
	}
	if !c.ByHand {
		if u := UsualShelf("crop", p.id, p.name+" "+c.Title, c.Category); u.Days > 0 {
			c.Usual = &u
		}
	} else {
		if u := UsualShelf("manual", "", c.Title, c.Category); u.Days > 0 && !(x.Made && c.Category == "produce" && u.Days < 30) {
			c.Usual = &u
		}
	}
	return c
}

// titleOf puts the plant in the name when it isn't there: "Whole plants" of spinach become "Spinach, whole plants".
func titleOf(crop, name string) string {
	low, first := strings.ToLower(name), ""
	for _, w := range strings.FieldsFunc(strings.ToLower(crop), func(r rune) bool { return strings.ContainsRune(" ,()/&-", r) }) {
		if len(w) > 3 && first == "" {
			first = strings.TrimSuffix(strings.TrimSuffix(w, "s"), "e")
		}
	}
	if name == "Harvest" {
		return crop
	}
	if first != "" && strings.Contains(low, first) {
		return name
	}
	return crop + ", " + low
}

// StartLook notes that the agent is looking a plant up. start is false when it already is, or when the answer is there and
// again wasn't asked for.
func (s *Service) StartLook(ctx context.Context, farmID, plotID, product string, again bool) (key string, req agent.ProduceRequest, start bool, err error) {
	p, err := s.plant(ctx, farmID, plotID, product)
	if err != nil {
		return "", req, false, err
	}
	now := s.Now().UTC()
	res, err := s.DB.ExecContext(ctx, `INSERT INTO shop_produce(farm_id,crop_key,status,started_at) VALUES (?1,?2,'looking',?3)
		ON CONFLICT DO UPDATE SET status='looking', error='', started_at=excluded.started_at WHERE (status='looking' AND started_at<?4) OR (status<>'looking' AND ?5)`,
		farmID, p.key, now.Format(time.RFC3339), now.Add(-lookFor).Format(time.RFC3339), again)
	if err != nil {
		return "", req, false, err
	}
	n, err := res.RowsAffected()
	return p.key, agent.ProduceRequest{Name: p.name, Scientific: p.scientific, Today: s.Farms.Today(farmID)}, n > 0, err
}

// FinishLook keeps the agent's answer. After a failure an earlier answer stays.
func (s *Service) FinishLook(ctx context.Context, farmID, key string, found agent.ProduceResult, failure string) error {
	now := s.Now().UTC().Format(time.RFC3339)
	if failure == "" && !found.Found {
		failure = "nothing was found for this plant"
	}
	if failure != "" {
		_, err := s.DB.ExecContext(ctx, `UPDATE shop_produce SET status='failed', error=?, finished_at=? WHERE farm_id=? AND crop_key=?`, clip(failure, 300), now, farmID, key)
		return err
	}
	if err := s.Farms.SaveCropFind(ctx, farmID, key, found.Harvest, found.Sources); err != nil {
		return err
	}
	raw, err := json.Marshal(found)
	if err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE shop_produce SET status='done', result=?, error='', finished_at=? WHERE farm_id=? AND crop_key=?`, string(raw), now, farmID, key)
	return err
}

// RestartLooks lets look-ups that were running when the server stopped be done again now, not after lookFor.
func (s *Service) RestartLooks(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE shop_produce SET started_at='' WHERE status='looking'`)
	return err
}

// NewPlant is a crop on a farm that the agent hasn't looked up yet.
type NewPlant struct{ FarmID, PlotID, Product string }

// lookAgain is how long to wait before a look-up that failed is tried again by itself.
const lookAgain = 24 * time.Hour

// NewPlants lists the crops, on any farm, that still have to be looked up: each plant once.
func (s *Service) NewPlants(ctx context.Context) ([]NewPlant, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT farm_id, id, '', crop_id, crop_name FROM plots WHERE status IN ('planned','growing') AND COALESCE(crop_id,'')<>''
		UNION ALL SELECT p.farm_id, p.id, c.id, c.crop_id, c.crop_name FROM plot_crops c JOIN plots p ON p.id=c.plot_id WHERE c.status IN ('planned','growing') AND COALESCE(c.crop_id,'')<>''`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type candidate struct {
		NewPlant
		key string
	}
	var all []candidate
	seen := map[string]bool{}
	for rows.Next() {
		var c candidate
		var id, name string
		if err := rows.Scan(&c.FarmID, &c.PlotID, &c.Product, &id, &name); err != nil {
			return nil, err
		}
		c.key = farm.FindKey(id, name)
		if k := c.FarmID + "|" + c.key; !seen[k] {
			seen[k] = true
			all = append(all, c)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := []NewPlant{}
	for _, c := range all {
		var known, wait int
		// A look-up from before harvests were asked for has no find, so it is done once more.
		if err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM crop_finds WHERE farm_id=?1 AND crop_key=?2),
			EXISTS (SELECT 1 FROM shop_produce WHERE farm_id=?1 AND crop_key=?2 AND (status='looking' AND started_at>=?3 OR status='failed' AND finished_at>=?4))`,
			c.FarmID, c.key, s.Now().UTC().Add(-lookFor).Format(time.RFC3339), s.Now().UTC().Add(-lookAgain).Format(time.RFC3339)).Scan(&known, &wait); err != nil {
			return nil, err
		}
		if known+wait == 0 {
			out = append(out, c.NewPlant)
		}
	}
	return out, nil
}
