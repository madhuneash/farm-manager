package shop

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"image"
	"image/jpeg"
	_ "image/png" // photos may be PNG
	"sort"
	"strings"

	"github.com/madhuneash/farm-manager/internal/catalog"
	"github.com/madhuneash/farm-manager/internal/farm"
)

func (s *Service) cartOf(ctx context.Context, farmID, customerID, token string) (string, error) {
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM shop_carts WHERE farm_id=?1 AND (?2<>'' AND customer_id=?2 OR token_hash=?3 AND customer_id IS NULL) ORDER BY customer_id IS NULL LIMIT 1`, farmID, customerID, hash(token)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// Traced is what anyone with an order's QR code can see: where things came from, and nothing about who bought them.
type Traced struct {
	Farm   string       `json:"farm"`
	Number string       `json:"number"`
	Status string       `json:"status"`
	Date   int64        `json:"created_ms"`
	Items  []tracedItem `json:"items"`
}

type tracedItem struct {
	Title  string `json:"title"`
	Unit   string `json:"unit_label"`
	Qty    int64  `json:"qty"`
	Origin []Fact `json:"origin"`
}

func (s *Service) Trace(ctx context.Context, sh Shop, code string) (Traced, error) {
	list, err := s.orders(ctx, s.DB, false, `o.farm_id=? AND o.trace_code=? AND o.status<>'awaiting_payment'`, sh.FarmID, code)
	if err != nil {
		return Traced{}, err
	}
	if len(list) == 0 {
		return Traced{}, farm.ErrNotFound
	}
	t := Traced{Farm: sh.Name, Number: list[0].Number, Status: list[0].StatusLabel, Date: list[0].CreatedMS}
	for _, i := range list[0].Items {
		t.Items = append(t.Items, tracedItem{i.Title, i.UnitLabel, i.Qty, i.Origin})
	}
	return t, nil
}

// ---------- Photos ----------

const maxPhotos = 6

// Photo reads one listing's photo.
func (s *Service) Photo(ctx context.Context, farmID, id string) ([]byte, error) {
	var raw []byte
	err := s.DB.QueryRowContext(ctx, `SELECT p.data FROM shop_photos p JOIN shop_listings l ON l.id=p.listing_id WHERE p.id=? AND l.farm_id=? AND l.status<>'removed'`, id, farmID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		err = farm.ErrNotFound
	}
	return raw, err
}

// AddPhoto keeps a photo (base64), or a copy of one of the farm's own. It is drawn and saved again, so that the
// place and camera details phones put in photos never reach the website.
func (s *Service) AddPhoto(ctx context.Context, farmID, userID, listingID, data, farmPhoto string) error {
	if farmPhoto != "" {
		if err := s.DB.QueryRowContext(ctx, `SELECT data FROM photos WHERE id=? AND farm_id=?`, farmPhoto, farmID).Scan(&data); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				err = farm.ErrNotFound
			}
			return err
		}
	}
	if i := strings.Index(data, ","); strings.HasPrefix(data, "data:") && i > 0 {
		data = data[i+1:]
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(data))
	if err != nil {
		return farm.Invalid("the photo isn't readable")
	}
	conf, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return farm.Invalid("the photo must be a JPEG or PNG")
	}
	if conf.Width > 4000 || conf.Height > 4000 {
		return farm.Invalid("the photo is too large: make it smaller than 4000 pixels")
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return farm.Invalid("the photo isn't readable")
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 82}); err != nil {
		return err
	}
	return s.tx(ctx, farmID, func(tx *sql.Tx) error {
		l, err := s.listing(ctx, tx, farmID, listingID)
		if err != nil {
			return err
		}
		if len(l.Photos) >= maxPhotos {
			return farm.Invalid("a product can have at most %d photos", maxPhotos)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO shop_photos(id,listing_id,data,pos,created_at) VALUES (?,?,?,?,?)`, farm.NewID(), l.ID, b.Bytes(), len(l.Photos), s.Now().UTC().Format("2006-01-02T15:04:05.000Z")); err != nil {
			return err
		}
		return s.Farms.Audit(ctx, tx, farmID, userID, "shop.photo", "listing", l.ID, l.Title)
	})
}

// RemovePhoto deletes one.
func (s *Service) RemovePhoto(ctx context.Context, farmID, id string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM shop_photos WHERE id=? AND listing_id IN (SELECT id FROM shop_listings WHERE farm_id=?)`, id, farmID)
	return err
}

// ---------- What can be put on the website ----------

// Candidate is something on the farm that could be sold, with a listing half filled in.
type Candidate struct {
	Group      string  `json:"group"`
	SpeciesID  string  `json:"species_id,omitempty"`
	Icon       string  `json:"icon,omitempty"`
	Label      string  `json:"label"`
	Title      string  `json:"title"`
	Category   string  `json:"category"`
	UnitLabel  string  `json:"unit_label"`
	Source     Source  `json:"source"`
	ListingID  string  `json:"listing_id"` // already on the website
	PreorderOn string  `json:"preorder_on,omitempty"`
	FarmPhoto  string  `json:"farm_photo,omitempty"`
	SubjectTyp string  `json:"subject_type,omitempty"`
	SubjectID  string  `json:"subject_id,omitempty"`
	Price      *int64  `json:"market_minor,omitempty"` // the farm's selling price for one kg, litre or egg
	OnFarm     int64   `json:"on_farm"`                // how much the farm's records have, in pieces, grams or millilitres
	Usual      *Shelf  `json:"usual,omitempty"`        // how long it usually keeps
	Why        string  `json:"why,omitempty"`          // why there is none
	Ways       []Way   `json:"ways,omitempty"`         // how such things are usually sold, the commonest first
	WeightG    int64   `json:"weight_g,omitempty"`     // what one animal weighed last, in grams
	Stages     []Stage `json:"stages,omitempty"`       // chicks, growers, adults ...
	Purpose    string  `json:"purpose,omitempty"`      // breeding when the farm keeps them as breeders
	Stage      string  `json:"stage,omitempty"`        // which it is now, by its age
	WeanedOn   string  `json:"weaned_on,omitempty"`    // still with its mother until about then, which is when most are first sold
	WeighedOn  string  `json:"weighed_on,omitempty"`
	HSN        string  `json:"hsn,omitempty"`  // the usual code for tax papers
	Most       int64   `json:"most,omitempty"` // a sensible limit for one customer
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func liveCategory(sp catalog.Species) string {
	switch {
	case sp.ID == "dog":
		return "puppies"
	case sp.Category == "fish_ornamental" || strings.Contains(sp.Category, "ornamental") || strings.Contains(sp.Category, "aquarium"):
		return "ornamental"
	case strings.HasPrefix(sp.Category, "fish"):
		return "fish"
	case sp.Category == "poultry" || sp.Category == "bird" || sp.Category == "birds":
		return "poultry"
	}
	return "livestock"
}

// bulk is the sizes a field crop is sold in, in grams, the usual one first; nil for what is sold by the kilo.
func bulk(id string, timber bool) []int64 {
	const kg, tonne = 1000, 1000000
	if timber {
		return []int64{tonne, 100 * kg, 5 * tonne}
	}
	c, ok := catalog.GetCrop(id)
	switch {
	case !ok:
	case id == "sugarcane", c.Category == "fodder":
		return []int64{tonne, 100 * kg, 5 * tonne, 10 * tonne}
	case c.Category == "cereal", c.Category == "oilseed", id == "cotton":
		return []int64{100 * kg, 50 * kg, 25 * kg, 5 * kg, kg, tonne}
	}
	return nil
}

// Candidates lists what the farm's records have to sell.
func (s *Service) Candidates(ctx context.Context, sh Shop) ([]Candidate, error) {
	out := []Candidate{}
	photos := map[string]string{}
	if err := each(ctx, s.DB, func(scan func(...any) error) error {
		var id, key string
		err := scan(&id, &key)
		photos[key] = id // the newest wins
		return err
	}, `SELECT id, subject_type||'|'||subject_id FROM photos WHERE farm_id=? AND mime<>'image/webp' ORDER BY created_at`, sh.FarmID); err != nil {
		return nil, err
	}
	listed := map[string]string{}
	if err := each(ctx, s.DB, func(scan func(...any) error) error {
		var kind, id, product, listing string
		err := scan(&kind, &id, &product, &listing)
		listed[kind+"|"+id+"|"+product] = listing
		return err
	}, `SELECT p.kind,p.source_id,p.product,l.id FROM shop_pools p JOIN shop_listing_parts x ON x.pool_id=p.id JOIN shop_listings l ON l.id=x.listing_id
		WHERE p.farm_id=? AND l.status<>'removed' AND (SELECT COUNT(*) FROM shop_listing_parts y WHERE y.listing_id=l.id)=1`, sh.FarmID); err != nil {
		return nil, err
	}
	add := func(c Candidate) {
		c.ListingID = listed[c.Source.Kind+"|"+c.Source.ID+"|"+c.Source.Product]
		if c.SubjectTyp != "" {
			c.FarmPhoto = photos[c.SubjectTyp+"|"+c.SubjectID]
		}
		if c.UnitLabel == "" {
			c.UnitLabel = "each"
		}
		if c.Source.Qty == 0 {
			c.Source.Qty = 1
		}
		out = append(out, c)
	}
	animals, err := s.Farms.ListAnimals(ctx, sh.FarmID, farm.AnimalFilter{})
	if err != nil {
		return nil, err
	}
	weights, err := s.Farms.LastWeights(ctx, sh.FarmID)
	if err != nil {
		return nil, err
	}
	market, err := s.Farms.SellingPrices(ctx, sh.FarmID, sh.Currency)
	if err != nil {
		return nil, err
	}
	price := func(key string) *int64 {
		if m, ok := market[key]; ok {
			return &m.PriceMinor
		}
		return nil
	}
	// live fills in how an animal or flock is usually sold, by its weight on record and the farm's price for a kg.
	live := func(c Candidate, sp catalog.Species, purpose, born string) Candidate {
		w := weights[c.Source.Kind+"|"+c.Source.ID]
		c.WeightG, c.WeighedOn = int64(w.Kg*1000+0.5), w.Date
		c.SpeciesID = sp.ID
		c.Ways, c.Price = ways(c.Source.Kind, sp, c.WeightG), price("live:"+sp.ID)
		c.Stages = stages(sp)
		if purpose == "breeder" {
			c.Purpose = "breeding"
		}
		if t, err := farm.ParseDate(born); err == nil {
			today, _ := farm.ParseDate(s.Farms.Today(sh.FarmID))
			c.Stage = stageAt(sp, purpose, int(today.Sub(t).Hours()/24))
			if on := addDays(born, sp.WeaningDays); sp.WeaningDays > 0 && on > s.Farms.Today(sh.FarmID) {
				c.WeanedOn = on
			}
		}
		return c
	}
	laying, milking := map[string]bool{}, map[string]bool{}
	for _, a := range animals {
		sp, _ := catalog.Get(a.SpeciesID)
		if statusWhy[a.Status] != "" && a.Status != "sick" && a.Status != "quarantine" {
			continue
		}
		if a.DOB != nil && sp.Category == "livestock" && *a.DOB > addDays(s.Farms.Today(sh.FarmID), -15) {
			continue // newborn: not sold in its first two weeks
		}
		name := a.Tag
		if a.Nickname != "" {
			name = a.Nickname + " (" + a.Tag + ")"
		}
		title := strings.TrimSpace(a.Breed + " " + strings.ToLower(sp.Name))
		if a.Breed == "" {
			title = sp.Name
		}
		cat := liveCategory(sp)
		if cat == "puppies" && a.DOB != nil && *a.DOB < addDays(s.Farms.Today(sh.FarmID), -365) {
			cat = "livestock"
		}
		add(live(Candidate{Group: "Animals", Icon: sp.Icon, Label: name + " · " + sp.Name, Title: title, Category: cat, Source: Source{Kind: "animal", ID: a.ID}, SubjectTyp: "animal", SubjectID: a.ID}, sp, "", deref(a.DOB)))
	}
	batches, err := s.Farms.ListBatches(ctx, sh.FarmID, "", "", "")
	if err != nil {
		return nil, err
	}
	for _, b := range batches {
		sp, _ := catalog.Get(b.SpeciesID)
		if b.Status != "active" {
			continue
		}
		name := b.Tag
		if b.Name != "" {
			name = b.Name + " (" + b.Tag + ")"
		}
		c := Candidate{Group: "Flocks and batches", Icon: sp.Icon, Label: name + " · " + sp.Name, Title: sp.Name, Category: liveCategory(sp), Source: Source{Kind: "batch", ID: b.ID}, SubjectTyp: "batch", SubjectID: b.ID}
		if b.Stage == "incubating" && sp.IncubationDays > 0 {
			c.PreorderOn = addDays(b.StartDate, sp.IncubationDays+7)
		}
		born := b.StartDate
		if b.BornOn != nil {
			born = *b.BornOn
		}
		add(live(c, sp, b.Purpose, born))
	}
	if err := each(ctx, s.DB, func(scan func(...any) error) error {
		var product, sp string
		err := scan(&product, &sp)
		if product == "eggs" {
			laying[sp] = true
		} else if product == "milk" {
			milking[sp] = true
		}
		return err
	}, `SELECT DISTINCT json_extract(e.data,'$.product'), COALESCE(a.species_id,b.species_id,'') FROM events e LEFT JOIN animals a ON e.subject_type='animal' AND a.id=e.subject_id LEFT JOIN batches b ON e.subject_type='batch' AND b.id=e.subject_id
		WHERE e.farm_id=? AND e.type='production' AND e.voided_at IS NULL AND e.date>=?`, sh.FarmID, addDays(s.Farms.Today(sh.FarmID), -60)); err != nil {
		return nil, err
	}
	for _, id := range keys(laying) {
		if sp, ok := catalog.Get(id); ok {
			add(Candidate{Group: "Eggs, milk and honey", Label: sp.Name + " eggs", Title: sp.Name + " eggs", Category: "eggs", UnitLabel: "6 eggs", Source: Source{Kind: "eggs", ID: id, Qty: 6}, Price: price("eggs:" + id)})
		}
	}
	for _, id := range keys(milking) {
		if sp, ok := catalog.Get(id); ok {
			add(Candidate{Group: "Eggs, milk and honey", Label: sp.Name + " milk", Title: "Fresh " + strings.ToLower(sp.Name) + " milk", Category: "dairy", UnitLabel: "1 litre", Source: Source{Kind: "milk", ID: id, Qty: 1000}, Price: price("milk:" + id)})
		}
	}
	var hives int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM hives WHERE farm_id=?`, sh.FarmID).Scan(&hives); err != nil {
		return nil, err
	}
	if hives > 0 {
		add(Candidate{Group: "Eggs, milk and honey", Label: "Honey", Title: "Farm honey", Category: "honey", UnitLabel: "500 g", Source: Source{Kind: "honey", Qty: 500}})
	}
	plots, err := s.Farms.ListPlots(ctx, sh.FarmID)
	if err != nil {
		return nil, err
	}
	for _, p := range plots {
		if p.CropID == "" && p.CropName == "Nothing planted" {
			continue
		}
		name := p.Name
		if name == "" {
			name = p.Code
		}
		crop := func(id, crop, product, icon string, timber bool) {
			if crop != "" {
				c := Candidate{Group: "Crops", Icon: icon, Label: crop + " · " + name, Title: crop, Category: "produce", UnitLabel: "1 kg", Source: Source{Kind: "crop", ID: p.ID, Product: product, Qty: 1000}, Price: price(farm.CropKey(id, crop))}
				if strings.EqualFold(crop, name) {
					c.Label = crop
				}
				if sizes := bulk(id, timber); sizes != nil { // sold by the quintal or tonne, not in kitchen packs
					c.Category, c.Ways = "field", packs(1000, "g", "kg", sizes...)
					for i := range c.Ways {
						if t := c.Ways[i].Qty / 1000000; t > 0 {
							c.Ways[i].Name = itoa(t) + " tonne"
							if t > 1 {
								c.Ways[i].Name += "s"
							}
							c.Ways[i].UnitLabel = c.Ways[i].Name
						}
					}
					c.UnitLabel, c.Source.Qty = c.Ways[0].UnitLabel, c.Ways[0].Qty
				}
				add(c)
			}
		}
		crop(p.CropID, p.CropName, "", p.Icon, farm.IsTimber(p.CropInfo))
		for _, c := range p.Crops {
			crop(c.CropID, c.CropName, c.ID, c.Icon, farm.IsTimber(c.CropInfo))
		}
	}
	if err := each(ctx, s.DB, func(scan func(...any) error) error {
		var id string
		err := scan(&id)
		out = append(out, Candidate{Group: "?", Source: Source{ID: id}})
		return err
	}, `SELECT 'p'||id FROM propagations WHERE farm_id=?1 AND stage<>'closed' UNION ALL SELECT 'h'||id FROM houseplants WHERE farm_id=?1 AND status='active' UNION ALL SELECT 's'||id FROM stores WHERE farm_id=?1 AND status='active'`, sh.FarmID); err != nil {
		return nil, err
	}
	rest := out
	out = []Candidate{}
	for _, c := range rest {
		if c.Group != "?" {
			out = append(out, c)
			continue
		}
		id := c.Source.ID[1:]
		switch c.Source.ID[0] {
		case 'p':
			if g, err := s.Farms.GetPropagation(ctx, sh.FarmID, id); err == nil {
				add(Candidate{Group: "Plants and compost", Label: g.Name + " · young plants", Title: g.Name + " (young plant)", Category: "plants", Source: Source{Kind: "propagation", ID: id}})
			}
		case 'h':
			if g, err := s.Farms.GetHousePlant(ctx, sh.FarmID, id); err == nil {
				add(Candidate{Group: "Plants and compost", Label: g.Name, Title: g.Name, Category: "plants", Source: Source{Kind: "houseplant", ID: id}, SubjectTyp: "houseplant", SubjectID: id})
			}
		case 's':
			if g, err := s.Farms.GetStore(ctx, sh.FarmID, id); err == nil {
				name := g.Name
				if name == "" {
					name = g.Kind
				}
				add(Candidate{Group: "Plants and compost", Label: name, Title: strings.ToUpper(g.Kind[:1]) + strings.ReplaceAll(g.Kind[1:], "_", " "), Category: "compost", UnitLabel: "5 kg", Source: Source{Kind: "store", ID: id, Qty: 5000}})
			}
		}
	}
	// What is on its way: births, hatches and harvests, to offer before they come.
	soon, err := s.Farms.ComingUp(ctx, sh.FarmID, 90)
	if err != nil {
		return nil, err
	}
	for _, r := range soon {
		cat, unit, base, title, icon := "", "each", "piece", r.Title, ""
		var per int64 = 1
		switch r.Kind {
		case "birth_due":
			cat = "livestock"
			for _, a := range animals {
				if a.ID == r.SubjectID {
					sp, _ := catalog.Get(a.SpeciesID)
					icon = sp.Icon
					if title = "Young " + strings.ToLower(sp.Name); a.SpeciesID == "dog" {
						cat, title = "puppies", "Puppy"
					}
				}
			}
		case "hatch_due":
			cat = "poultry"
			for _, b := range batches {
				if b.ID == r.SubjectID {
					sp, _ := catalog.Get(b.SpeciesID)
					icon, title = sp.Icon, sp.Name+" (just hatched)"
				}
			}
		case "harvest_due":
			cat, unit, base, per = "produce", "1 kg", "g", 1000
			if _, crop, ok := strings.Cut(r.Title, ": "); ok {
				title = crop
				if _, only, ok := strings.Cut(crop, ", "); ok {
					title = only // "Well side, Tomato": customers want the crop, not the plot
				}
			}
		default:
			continue
		}
		out = append(out, Candidate{Group: "Coming up (pre-order)", Icon: icon, Label: r.Title + " · " + niceDate(r.Date), Title: title, Category: cat, UnitLabel: unit, Source: Source{Kind: "manual", Unit: base, Qty: per}, PreorderOn: r.Date, SubjectTyp: r.SubjectType, SubjectID: r.SubjectID, Stage: map[bool]string{true: "baby"}[r.Kind != "harvest_due"]})
	}
	if hives > 0 {
		out = append(out, Candidate{Group: "Coming up (pre-order)", Label: "The next honey harvest", Title: "Farm honey (next harvest)", Category: "honey", UnitLabel: "500 g", Source: Source{Kind: "manual", Unit: "g", Qty: 500}, PreorderOn: addDays(s.Farms.Today(sh.FarmID), 30)})
	}
	for i := range out {
		c := &out[i]
		c.HSN = usualHSN(c.Category, c.Title, c.SpeciesID)
		if c.Ways == nil {
			c.Ways = ways(c.Source.Kind, catalog.Species{}, 0)
		}
		if u := UsualShelfIn(sh.Country, c.Source.Kind, s.cropID(ctx, s.DB, &Pool{SourceID: c.Source.ID, Product: c.Source.Product}), c.Title, c.Category); u.Days > 0 {
			c.Usual = &u
		}
		if c.Source.Kind == "manual" {
			continue
		}
		// As the pool would be, were it put on sale now.
		p := Pool{Kind: c.Source.Kind, SourceID: c.Source.ID, Product: c.Source.Product, Unit: kindUnit[c.Source.Kind]}
		if c.Usual != nil {
			p.ShelfDays = c.Usual.Days
		}
		p.Since = addDays(s.Farms.Today(sh.FarmID), -p.ShelfDays)
		err := s.DB.QueryRowContext(ctx, `SELECT id,shelf_days,since FROM shop_pools WHERE farm_id=? AND kind=? AND source_id=? AND product=?`, sh.FarmID, p.Kind, p.SourceID, p.Product).Scan(&p.ID, &p.ShelfDays, &p.Since)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		if err := s.countAll(ctx, s.DB, sh.FarmID, &p); err != nil {
			return nil, err
		}
		c.OnFarm, c.Why = p.OnFarm, p.Why
		if c.Most = 1; c.Source.Kind != "animal" && c.Source.Kind != "houseplant" { // half of it, so that one basket can't hold everything
			c.Most = max(10, min(200, p.OnFarm/max(1, c.Source.Qty)/2))
		}
		if p.counted() {
			c.OnFarm = p.OnHand // less what the website sold and hasn't handed over
		}
	}
	return out, nil
}

// Sales sums up what the website sold in the last days, best sellers first. Refunded orders don't count.
func (s *Service) Sales(ctx context.Context, farmID string, days int) (Sales, error) {
	t := Sales{Days: days, Top: []Sold{}}
	since := s.ms() - int64(days)*24*3600*1000
	const real = `o.farm_id=? AND o.created_ms>=? AND o.status NOT IN ('awaiting_payment','cancelled','refunded')`
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*),COALESCE(SUM(o.paid_minor-(SELECT COALESCE(SUM(r.amount_minor),0) FROM shop_refunds r WHERE r.order_id=o.id)),0),COALESCE(SUM(o.test),0) FROM shop_orders o WHERE `+real, farmID, since).Scan(&t.Orders, &t.Paid, &t.Tests); err != nil {
		return t, err
	}
	return t, each(ctx, s.DB, func(scan func(...any) error) error {
		var x Sold
		err := scan(&x.Title, &x.Unit, &x.Qty, &x.Minor)
		t.Top = append(t.Top, x)
		return err
	}, `SELECT i.title,i.unit_label,SUM(i.qty) n,SUM(CASE WHEN i.weighed_g>0 AND i.rate_minor>0 THEN CAST(ROUND(i.rate_minor*i.weighed_g/1000.0) AS INTEGER) ELSE i.qty*i.price_minor END) m FROM shop_order_items i JOIN shop_orders o ON o.id=i.order_id WHERE `+real+` GROUP BY i.listing_id,i.title,i.unit_label ORDER BY m DESC LIMIT 5`, farmID, since)
}

// Sales is how the website did.
type Sales struct {
	Days   int    `json:"days"`
	Orders int64  `json:"orders"`
	Paid   int64  `json:"paid_minor"`
	Tests  int64  `json:"tests"` // of the orders, how many were test payments
	Top    []Sold `json:"top"`
}

// Sold is one product's sales.
type Sold struct {
	Title string `json:"title"`
	Unit  string `json:"unit_label"`
	Qty   int64  `json:"qty"`
	Minor int64  `json:"amount_minor"`
}

func keys(m map[string]bool) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
