package shop

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/madhuneash/farm-manager/internal/catalog"
	"github.com/madhuneash/farm-manager/internal/farm"
)

// Fact is one thing the farm's records say about a product. Customers see these, so only what is chosen here
// goes out: no notes, no places, no medicine names, no other customers.
type Fact struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

func niceDate(d string) string {
	t, err := time.Parse("2006-01-02", d)
	if err != nil {
		return d
	}
	return t.Format("2 Jan 2006")
}

func age(from, today string) string {
	a, err1 := time.Parse("2006-01-02", from)
	b, err2 := time.Parse("2006-01-02", today)
	if err1 != nil || err2 != nil || b.Before(a) {
		return ""
	}
	days := int(b.Sub(a).Hours() / 24)
	switch {
	case days < 14:
		return fmt.Sprintf("%d days", days)
	case days < 120:
		return fmt.Sprintf("%d weeks", days/7)
	case days < 730:
		return fmt.Sprintf("%d months", days*12/365)
	}
	return fmt.Sprintf("%.1f years", float64(days)/365)
}

// Facts reads what the farm knows about a listing. Not for use inside a transaction.
func (s *Service) Facts(ctx context.Context, sh Shop, l *Listing) ([]Fact, error) {
	out := []Fact{}
	add := func(label, value string) {
		if value = strings.TrimSpace(value); value != "" {
			out = append(out, Fact{label, value})
		}
	}
	for _, p := range l.Parts {
		if len(l.Parts) > 1 { // a box: what is in it
			name := ""
			if err := s.DB.QueryRowContext(ctx, `SELECT COALESCE((SELECT l.title FROM shop_listings l JOIN shop_listing_parts x ON x.listing_id=l.id WHERE x.pool_id=?1 AND (SELECT COUNT(*) FROM shop_listing_parts y WHERE y.listing_id=l.id)=1 ORDER BY l.created_at LIMIT 1),'')`, p.PoolID).Scan(&name); err != nil {
				return nil, err
			}
			add("In the box", strings.TrimSpace(amount(p.Qty, p.Unit)+" "+name))
			continue
		}
		var err error
		switch p.Kind {
		case "animal":
			err = s.animalFacts(ctx, sh, p.Source, add)
		case "batch":
			err = s.batchFacts(ctx, sh, p.Source, add)
		case "crop":
			err = s.cropFacts(ctx, sh, p, add)
		case "eggs", "milk":
			var last string
			err = s.DB.QueryRowContext(ctx, `SELECT COALESCE(MAX(e.date),'') FROM events e LEFT JOIN animals a ON e.subject_type='animal' AND a.id=e.subject_id LEFT JOIN batches b ON e.subject_type='batch' AND b.id=e.subject_id
				WHERE e.farm_id=? AND e.type='production' AND e.voided_at IS NULL AND json_extract(e.data,'$.product')=? AND COALESCE(a.species_id,b.species_id)=?`, sh.FarmID, p.Kind, p.Source).Scan(&last)
			if sp, ok := catalog.Get(p.Source); ok {
				add("From", "Our own "+strings.ToLower(sp.Name)+" on the farm")
			}
			add(map[string]string{"eggs": "Last collected", "milk": "Last milking"}[p.Kind], niceDate(last))
			add("Medicine check", "Nothing is sold during a medicine's waiting period")
		case "honey":
			var last string
			err = s.DB.QueryRowContext(ctx, `SELECT COALESCE(MAX(date),'') FROM hive_logs WHERE farm_id=? AND type='harvest' AND voided_at IS NULL`, sh.FarmID).Scan(&last)
			add("From", "Our own hives")
			add("Last harvest", niceDate(last))
		case "propagation":
			var name, started string
			g, e := s.Farms.GetPropagation(ctx, sh.FarmID, p.Source)
			if err = e; err == nil {
				name, started = g.Name, g.StartedOn
				add("Plant", name)
				add("Raised", "On the farm, started "+niceDate(started))
			}
		case "houseplant":
			g, e := s.Farms.GetHousePlant(ctx, sh.FarmID, p.Source)
			if err = e; err == nil {
				add("Plant", g.Name)
				add("Scientific name", g.Scientific)
				add("Fed", map[string]string{"organic": "Organic", "inorganic": "Inorganic"}[g.Feed])
			}
		case "store":
			g, e := s.Farms.GetStore(ctx, sh.FarmID, p.Source)
			if err = e; err == nil {
				add("Made from", g.Crop)
				add("Started", niceDate(g.StartedOn))
			}
		}
		if err != nil && err != farm.ErrNotFound {
			return nil, err
		}
	}
	if l.UnitG > 0 {
		add("Weight to expect", "About "+kgText(l.UnitG)+map[bool]string{true: "", false: " for " + l.UnitLabel}[l.UnitLabel == "each"])
	}
	add("Sold as", l.StageName)
	if l.Purpose == "" && (l.Stage == "baby" || l.Stage == "young") {
		add("Sold for", "Growing out")
	}
	add("Sold for", map[string]string{"meat": "Meat", "breeding": map[bool]string{true: "Hatching", false: "Breeding"}[l.Category == "eggs"]}[l.Purpose])
	if l.PreorderOn != "" {
		add("Expected", "Around "+niceDate(l.PreorderOn))
	}
	return out, nil
}

func amount(n int64, unit string) string {
	switch {
	case unit == "piece":
		return itoa(n) + " ×"
	case n >= 1000:
		return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.2f", float64(n)/1000), "0"), ".") + map[string]string{"g": " kg", "ml": " litres"}[unit]
	}
	return itoa(n) + " " + unit
}

func (s *Service) vaccines(ctx context.Context, farmID, typ, id string) (string, error) {
	evs, err := s.Farms.ListEvents(ctx, farmID, farm.EventFilter{SubjectType: typ, SubjectID: id, Types: []string{"vaccination"}})
	if err != nil {
		return "", err
	}
	var out []string
	seen := map[string]bool{}
	for _, e := range evs {
		if e.VoidedAt != nil {
			continue
		}
		name := ""
		for _, k := range []string{"vaccine", "product_name", "product", "disease"} {
			if v, _ := e.Data[k].(string); v != "" {
				name = v
				break
			}
		}
		if name == "" {
			name = "Vaccinated"
		}
		if !seen[name] {
			seen[name] = true
			out = append(out, name+" on "+niceDate(e.Date))
		}
		if len(out) == 6 {
			break
		}
	}
	if len(out) == 0 {
		return "None recorded yet", nil
	}
	return strings.Join(out, "; "), nil
}

// waits tells a buyer that an animal had medicine lately, and until when its food shouldn't be eaten.
func (s *Service) waits(ctx context.Context, sh Shop, typ, id string, add func(string, string)) error {
	var out []string
	for _, p := range []string{"milk", "eggs", "meat"} {
		until, err := farm.WaitUntil(ctx, s.DB, sh.FarmID, typ, id, p, s.Farms.Today(sh.FarmID))
		if err != nil {
			return err
		}
		if until != "" {
			out = append(out, map[string]string{"milk": "milk", "eggs": "eggs", "meat": "meat"}[p]+" until after "+niceDate(until))
		}
	}
	if len(out) > 0 {
		add("Had medicine lately", "Don't use its "+strings.Join(out, ", or its "))
	}
	return nil
}

func (s *Service) animalFacts(ctx context.Context, sh Shop, id string, add func(string, string)) error {
	a, err := s.Farms.GetAnimal(ctx, sh.FarmID, id)
	if err != nil {
		return err
	}
	if sp, ok := catalog.Get(a.SpeciesID); ok {
		add("Animal", sp.Name)
	}
	add("Breed", a.Breed)
	add("Sex", map[string]string{"female": "Female", "male": "Male"}[a.Sex])
	if a.DOB != nil {
		born := niceDate(*a.DOB)
		if a.DOBEstimated {
			born = "about " + born
		}
		add("Born", born)
		add("Age", age(*a.DOB, s.Farms.Today(sh.FarmID)))
	}
	parent := func(p *string, fallback string) string {
		if p == nil {
			return fallback
		}
		x, err := s.Farms.GetAnimal(ctx, sh.FarmID, *p)
		if err != nil {
			return fallback
		}
		name := x.Tag
		if x.Nickname != "" {
			name = x.Nickname + " (" + x.Tag + ")"
		}
		if x.Breed != "" {
			name += ", " + x.Breed
		}
		return name
	}
	add("Mother", parent(a.DamID, ""))
	add("Father", parent(a.SireID, a.SireNote))
	evs, err := s.Farms.ListEvents(ctx, sh.FarmID, farm.EventFilter{SubjectType: "animal", SubjectID: id, Types: []string{"weigh"}})
	if err != nil {
		return err
	}
	for _, e := range evs { // newest first
		if kg, _ := e.Data["weight_kg"].(float64); e.VoidedAt == nil && kg > 0 {
			add("Weight", fmt.Sprintf("%g kg on %s", kg, niceDate(e.Date)))
			break
		}
	}
	due, err := s.Farms.Pregnancies(ctx, sh.FarmID)
	if err != nil {
		return err
	}
	for _, p := range due {
		if p.AnimalID == id && p.ExpectedDue != "" {
			add(map[bool]string{true: "Pregnant", false: "Mated"}[p.Status == "pregnant"], "Due around "+niceDate(p.ExpectedDue))
		}
	}
	if err := s.waits(ctx, sh, "animal", id, add); err != nil {
		return err
	}
	v, err := s.vaccines(ctx, sh.FarmID, "animal", id)
	add("Vaccinations", v)
	add("Tag", a.Tag)
	return err
}

func (s *Service) batchFacts(ctx context.Context, sh Shop, id string, add func(string, string)) error {
	b, err := s.Farms.GetBatch(ctx, sh.FarmID, id)
	if err != nil {
		return err
	}
	sp, _ := catalog.Get(b.SpeciesID)
	add("Kind", sp.Name)
	born := b.StartDate
	if b.BornOn != nil {
		born = *b.BornOn
	}
	add("Age", age(born, s.Farms.Today(sh.FarmID)))
	if !strings.HasPrefix(sp.Category, "fish") {
		parents := strings.Trim(b.DamTags+", "+b.SireTag, ", ")
		if b.ParentBatchTag != "" {
			parents = "Breeding flock " + b.ParentBatchTag
		}
		add("Parents", parents)
		if err := s.waits(ctx, sh, "batch", id, add); err != nil {
			return err
		}
		v, err := s.vaccines(ctx, sh.FarmID, "batch", id)
		add("Vaccinations", v)
		return err
	}
	if b.LocationID == nil {
		return nil
	}
	w, err := s.Farms.ListWaterLogs(ctx, sh.FarmID, *b.LocationID, 1)
	if err != nil || len(w) == 0 {
		return err
	}
	var parts []string
	val := func(name string, v *float64, unit string) {
		if v != nil {
			parts = append(parts, fmt.Sprintf("%s %g%s", name, *v, unit))
		}
	}
	val("temperature", w[0].TempC, "°C")
	val("pH", w[0].PH, "")
	val("ammonia", w[0].Ammonia, " mg/l")
	val("nitrite", w[0].Nitrite, " mg/l")
	val("oxygen", w[0].DOmgL, " mg/l")
	if len(parts) > 0 {
		add("Tank water", strings.Join(parts, ", ")+" ("+niceDate(w[0].Date)+")")
	}
	return nil
}

func (s *Service) cropFacts(ctx context.Context, sh Shop, p Part, add func(string, string)) error {
	pl, err := s.Farms.GetPlot(ctx, sh.FarmID, p.Source)
	if err != nil {
		return err
	}
	crop, product := pl.CropName, ""
	if err := s.DB.QueryRowContext(ctx, `SELECT product FROM shop_pools WHERE id=?`, p.PoolID).Scan(&product); err != nil {
		return err
	}
	for _, c := range pl.Crops {
		if c.ID == product {
			crop = c.CropName
		}
	}
	add("Crop", crop)
	if pl.CropID != "" && product == "" {
		add("Variety", pl.Variety)
	}
	name := pl.Name
	if name == "" {
		name = pl.Code
	}
	add("Grown in", name)
	add("How it's grown", map[string]string{"organic": "Organic (as recorded by the farm, not certified)", "inorganic": "Inorganic", "mixed": "Mixed"}[pl.Method])
	var last string
	err = s.DB.QueryRowContext(ctx, `SELECT COALESCE(MAX(date),'') FROM plot_logs WHERE plot_id=? AND type='harvest' AND voided_at IS NULL AND COALESCE(json_extract(data,'$.plot_crop_id'),'')=?`, p.Source, product).Scan(&last)
	add("Last picked", niceDate(last))
	return err
}

// minHandover is the first day an animal may leave: puppies stay with their mother for 8 weeks.
func (s *Service) minHandover(ctx context.Context, q queryer, farmID string, l *Listing) (string, error) {
	if l.Category != "puppies" {
		return "", nil
	}
	for _, p := range l.Parts {
		var born string
		query := map[string]string{"animal": `SELECT COALESCE(dob,'') FROM animals WHERE id=? AND farm_id=?`, "batch": `SELECT COALESCE(born_on,start_date) FROM batches WHERE id=? AND farm_id=?`}[p.Kind]
		if query == "" {
			continue
		}
		if err := q.QueryRowContext(ctx, query, p.Source, farmID).Scan(&born); err != nil {
			return "", err
		}
		if born == "" {
			return "", farm.Invalid("%s has no birth date on record, so its age can't be checked", l.Title)
		}
		return addDays(born, 56), nil
	}
	return "", nil
}
