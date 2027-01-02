package farm

import (
	"context"
	"database/sql"
	"math"
	"strings"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

// Location is a shed, pen, pond, tank, cage, incubator or field.
type Location struct {
	ID       string `json:"id"`
	Code     string `json:"code"`
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	Capacity *int   `json:"capacity"` // the farmer's own limit; without one, Fits counts
	Notes    string `json:"notes"`
	Count    int    `json:"count"` // animals + batch heads currently there

	SpeciesID string  `json:"species_id"` // what it is for; "" for anything
	System    string  `json:"system"`     // how they are kept: a catalog housing way
	LengthM   float64 `json:"length_m"`
	WidthM    float64 `json:"width_m"`
	Tiers     int     `json:"tiers"`   // cages one above another; 0 = as is usual
	OpenM2    float64 `json:"open_m2"` // fenced yard beside it
	BuiltOn   string  `json:"built_on"`
	ClosedOn  string  `json:"closed_on"` // no longer used

	Fits     int        `json:"fits"`     // full-grown animals its size has room for; 0 when not known
	OpenFits int        `json:"openfits"` // what the yard has room for; 0 when no yard is needed or known
	Need     int        `json:"need"`     // the room those living here take now, in full-grown animals: young ones need less
	Limit    int        `json:"limit"`    // Capacity, or else Fits
	State    string     `json:"state"`    // "", room, full, over
	Living   []Resident `json:"living"`
	Invested *int64     `json:"invested_minor,omitempty"` // setup costs linked to it
	Running  *int64     `json:"running_minor,omitempty"`  // repairs and other running costs linked to it
}

// Resident is a group of animals living in a place.
type Resident struct {
	Type      string `json:"type"` // animal | batch
	ID        string `json:"id"`
	Tag       string `json:"tag"`
	Name      string `json:"name"`
	SpeciesID string `json:"species_id"`
	Count     int    `json:"count"`
	Young     string `json:"young,omitempty"` // baby | young
}

// room works out how many full-grown animals the place has room for, from its size and what lives in it.
func (l *Location) room() {
	sp := l.SpeciesID
	if sp == "" { // not said: what lives there tells, when it is all one kind
		for _, r := range l.Living {
			if sp != "" && sp != r.SpeciesID {
				sp = ""
				break
			}
			sp = r.SpeciesID
		}
	}
	if way, ok := catalog.GetHousing(sp, l.System); ok {
		each := way.CoveredM2
		if l.Tiers > 0 && way.Tiers > 0 { // the floor for each is worked out for the usual number of tiers
			each *= float64(way.Tiers) / float64(l.Tiers)
		}
		l.Fits = fitIn(l.LengthM*l.WidthM, each)
		if way.OpenM2 > 0 && l.OpenM2 > 0 {
			l.OpenFits = fitIn(l.OpenM2, way.OpenM2)
		}
	}
	var need float64
	for _, r := range l.Living {
		need += float64(r.Count) * map[string]float64{"": 1, "baby": 0.25, "young": 0.6}[r.Young]
	}
	l.Need = int(math.Ceil(need - 1e-6))
	l.Limit = l.Fits
	takes := l.Need
	if l.Capacity != nil { // the farmer's own limit counts heads
		l.Limit, takes = *l.Capacity, l.Count
	}
	switch {
	case l.Limit <= 0:
	case takes > l.Limit:
		l.State = "over"
	case takes == l.Limit:
		l.State = "full"
	default:
		l.State = "room"
	}
}

func fitIn(area, each float64) int {
	if each <= 0 {
		return 0
	}
	return int(area/each + 1e-6)
}

func (s *Store) checkPlace(ctx context.Context, farmID string, l *Location) error {
	if _, ok := LocationKinds[l.Kind]; !ok {
		return Invalid("unknown location kind %q", l.Kind)
	}
	l.Name, l.Notes = clipRunes(strings.TrimSpace(l.Name), 60), clipRunes(strings.TrimSpace(l.Notes), 1000)
	for _, v := range []float64{l.LengthM, l.WidthM} {
		if v < 0 || v > 2000 || math.IsNaN(v) {
			return Invalid("length and width must be between 0 and 2,000 metres")
		}
	}
	if (l.LengthM == 0) != (l.WidthM == 0) {
		return Invalid("give both the length and the width, or neither")
	}
	if l.OpenM2 < 0 || l.OpenM2 > 1e7 || math.IsNaN(l.OpenM2) {
		return Invalid("the open yard's area must be a positive number")
	}
	if l.Tiers < 0 || l.Tiers > 10 {
		return Invalid("cages can be from 1 to 10 tiers high")
	}
	if l.Capacity != nil && *l.Capacity < 1 {
		return Invalid("the most animals must be at least 1")
	}
	if l.BuiltOn != "" {
		if _, err := ParseDate(l.BuiltOn); err != nil {
			return err
		}
	}
	if l.SpeciesID == "" {
		l.System, l.Tiers = "", 0
		return nil
	}
	if _, ok := catalog.Get(l.SpeciesID); !ok {
		return Invalid("unknown animal %q", l.SpeciesID)
	}
	way, ok := catalog.GetHousing(l.SpeciesID, l.System)
	if l.System != "" && (!ok || way.ID != l.System) {
		return Invalid("unknown way of keeping %q", l.System)
	}
	if l.System = way.ID; way.CageM2 == 0 {
		l.Tiers = 0
	}
	return nil
}

// NewPlace is a place to add and, when known, what it cost to build.
type NewPlace struct {
	Location
	CostMinor int64 `json:"cost_minor"`
}

// CreateLocation adds a location with the next code for its kind.
func (s *Store) CreateLocation(ctx context.Context, farmID, userID string, l Location) (Location, error) {
	return s.AddPlace(ctx, farmID, userID, "", NewPlace{Location: l})
}

// AddPlace adds a location and records what it cost as money invested in it.
func (s *Store) AddPlace(ctx context.Context, farmID, userID, currency string, in NewPlace) (Location, error) {
	l := in.Location
	if err := s.checkPlace(ctx, farmID, &l); err != nil {
		return l, err
	}
	if in.CostMinor < 0 {
		return l, Invalid("the cost must be a positive number")
	}
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		var err error
		l, err = s.insertPlace(ctx, tx, farmID, userID, l)
		if err != nil || in.CostMinor == 0 {
			return err
		}
		category := "housing"
		if l.Kind == "pond" || l.Kind == "tank" {
			category = "ponds_tanks"
		}
		date := l.BuiltOn
		if date == "" {
			date = s.today(farmID)
		}
		_, err = s.insertMoney(ctx, tx, farmID, userID, MoneyEntry{Kind: "setup", Category: category, AmountMinor: in.CostMinor, Currency: currency,
			Date: date, Description: "Building " + called(l.Name, l.Code), LinkType: "location", LinkID: l.ID})
		return err
	})
	return l, err
}

func (s *Store) insertPlace(ctx context.Context, tx *sql.Tx, farmID, userID string, l Location) (Location, error) {
	prefix := LocationKinds[l.Kind]
	_, code, err := freeNumber(ctx, tx, farmID, "LOC-"+prefix, 0, "locations", "code", func(n int) string { return LocationCode(prefix, n) })
	if err != nil {
		return l, err
	}
	l.ID, l.Code = NewID(), code
	if l.Name == "" {
		l.Name = l.Code
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO locations(id,farm_id,code,kind,name,capacity,notes,created_at,species_id,system,length_m,width_m,open_m2,built_on,tiers)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		l.ID, farmID, l.Code, l.Kind, l.Name, l.Capacity, l.Notes, s.stamp(), l.SpeciesID, l.System, l.LengthM, l.WidthM, l.OpenM2, l.BuiltOn, l.Tiers); err != nil {
		return l, err
	}
	l.room()
	return l, s.Audit(ctx, tx, farmID, userID, "location.create", "location", l.ID, l.Code)
}

// UpdateLocation changes a place's name, size and use. Its kind and code stay. Setting ClosedOn takes it out of use.
func (s *Store) UpdateLocation(ctx context.Context, farmID, userID, id string, l Location) (Location, error) {
	cur, err := s.GetLocation(ctx, farmID, id)
	if err != nil {
		return l, err
	}
	l.Kind = cur.Kind
	if err := s.checkPlace(ctx, farmID, &l); err != nil {
		return l, err
	}
	if l.Name == "" {
		l.Name = cur.Code
	}
	if l.ClosedOn != "" {
		if _, err := ParseDate(l.ClosedOn); err != nil {
			return l, err
		}
		if cur.Count > 0 {
			return l, Invalid("%d animals still live there; move them first", cur.Count)
		}
	}
	err = s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE locations SET name=?, capacity=?, notes=?, species_id=?, system=?, length_m=?, width_m=?, open_m2=?, built_on=?, closed_on=?, tiers=? WHERE id=? AND farm_id=?`,
			l.Name, l.Capacity, l.Notes, l.SpeciesID, l.System, l.LengthM, l.WidthM, l.OpenM2, l.BuiltOn, l.ClosedOn, l.Tiers, id, farmID); err != nil {
			return err
		}
		return s.Audit(ctx, tx, farmID, userID, "location.update", "location", id, cur.Code)
	})
	if err != nil {
		return l, err
	}
	return s.GetLocation(ctx, farmID, id)
}

// ListLocations returns the locations in use with who lives in each and how many fit.
func (s *Store) ListLocations(ctx context.Context, farmID string) ([]Location, error) {
	return s.places(ctx, farmID, ` AND l.closed_on='' ORDER BY l.code`)
}

// GetLocation returns one location, closed or not.
func (s *Store) GetLocation(ctx context.Context, farmID, id string) (Location, error) {
	l, err := s.places(ctx, farmID, ` AND l.id=?`, id)
	if err != nil {
		return Location{}, err
	}
	if len(l) == 0 {
		return Location{}, ErrNotFound
	}
	return l[0], nil
}

func (s *Store) places(ctx context.Context, farmID, where string, args ...any) ([]Location, error) {
	living, err := s.residents(ctx, farmID)
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT l.id, l.code, l.kind, l.name, l.capacity, l.notes, l.species_id, l.system, l.length_m, l.width_m, l.open_m2, l.built_on, l.closed_on, l.tiers
		FROM locations l WHERE l.farm_id=?`+where, append([]any{farmID}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Location{}
	for rows.Next() {
		var l Location
		if err := rows.Scan(&l.ID, &l.Code, &l.Kind, &l.Name, &l.Capacity, &l.Notes, &l.SpeciesID, &l.System, &l.LengthM, &l.WidthM, &l.OpenM2, &l.BuiltOn, &l.ClosedOn, &l.Tiers); err != nil {
			return nil, err
		}
		l.Living = living[l.ID]
		if l.Living == nil {
			l.Living = []Resident{}
		}
		for _, r := range l.Living {
			l.Count += r.Count
		}
		l.room()
		out = append(out, l)
	}
	return out, rows.Err()
}

// residents lists who lives where.
func (s *Store) residents(ctx context.Context, farmID string) (map[string][]Resident, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT location_id, 'animal', id, tag, nickname, species_id, 1, dob, CASE WHEN status IN ('lactating','dry','pregnant') THEN 'grown' ELSE '' END FROM animals
			WHERE farm_id=? AND location_id<>'' AND status IN (`+activeStatusesSQL+`)
		UNION ALL SELECT location_id, 'batch', id, tag, name, species_id, live_count, COALESCE(born_on,start_date), CASE WHEN stage='laying' THEN 'grown' ELSE purpose END FROM batches
			WHERE farm_id=? AND location_id<>'' AND status='active' AND stage<>'incubating' ORDER BY 2 DESC, 4`, farmID, farmID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]Resident{}
	for rows.Next() {
		var at string
		var r Resident
		var born *string
		var purpose string
		if err := rows.Scan(&at, &r.Type, &r.ID, &r.Tag, &r.Name, &r.SpeciesID, &r.Count, &born, &purpose); err != nil {
			return nil, err
		}
		if sp, ok := catalog.Get(r.SpeciesID); ok && purpose != "grown" && !strings.HasPrefix(sp.Category, "fish") {
			if g := catalog.AgeGroup(sp, purpose, s.ageAt(farmID, born)); g == "baby" || g == "young" {
				r.Young = g
			}
		}
		out[at] = append(out[at], r)
	}
	return out, rows.Err()
}

// AddPlaceMoney fills in what was invested in each place and spent on running it.
func (s *Store) AddPlaceMoney(ctx context.Context, farmID, currency string, places []Location) error {
	rows, err := s.DB.QueryContext(ctx, `SELECT link_id, kind, SUM(amount_minor) FROM money_entries
		WHERE farm_id=? AND link_type='location' AND kind IN ('setup','running') AND currency=? AND voided_at IS NULL GROUP BY 1, 2`, farmID, currency)
	if err != nil {
		return err
	}
	defer rows.Close()
	sums := map[string]int64{}
	for rows.Next() {
		var id, kind string
		var v int64
		if err := rows.Scan(&id, &kind, &v); err != nil {
			return err
		}
		sums[id+kind] = v
	}
	for i := range places {
		in, run := sums[places[i].ID+"setup"], sums[places[i].ID+"running"]
		places[i].Invested, places[i].Running = &in, &run
	}
	return rows.Err()
}

// PlaceMoney lists what was paid for one place, newest first.
func (s *Store) PlaceMoney(ctx context.Context, farmID, id string) ([]MoneyEntry, error) {
	return s.ListMoney(ctx, farmID, MoneyFilter{LinkType: "location", LinkID: id})
}
