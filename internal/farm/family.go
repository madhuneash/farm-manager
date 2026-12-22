package farm

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
)

// Families of birds. A flock can have parents: one male and one or more hens with their own IDs, or a whole
// breeding flock when nobody knows which hen laid the egg. A bird picked out of a flock as a breeder keeps the
// flock's parents, so relatives can be told apart when choosing the next generation.

func jsonList(ids []string) string {
	if len(ids) == 0 {
		return "[]"
	}
	b, _ := json.Marshal(ids)
	return string(b)
}

func bornOf(b Batch, notAfter string) *string {
	born := b.StartDate
	if b.BornOn != nil && *b.BornOn != "" {
		born = *b.BornOn
	}
	if born > notAfter {
		return nil
	}
	return &born
}

// checkParent makes sure a parent is an animal of the same kind and the right sex.
func (s *Store) checkParent(ctx context.Context, q queryer, farmID, species, id, sex, what string) error {
	a, err := s.getAnimalTx(ctx, q, farmID, id)
	if errors.Is(err, ErrNotFound) {
		return Invalid("the %s wasn't found", what)
	}
	if err != nil {
		return err
	}
	if a.SpeciesID != species {
		return Invalid("the %s must be the same kind of animal", what)
	}
	if a.Sex != sex {
		return Invalid("the %s must be %s: %s is recorded as %s", what, sex, a.Tag, a.Sex)
	}
	return nil
}

func (s *Store) checkBatchParents(ctx context.Context, q queryer, farmID, selfID string, b *Batch) error {
	b.SireID, b.ParentBatchID, b.SplitFrom = nilIfEmpty(b.SireID), nilIfEmpty(b.ParentBatchID), nilIfEmpty(b.SplitFrom)
	b.SireNote = clipRunes(strings.TrimSpace(b.SireNote), 120)
	if b.SireID != nil {
		if err := s.checkParent(ctx, q, farmID, b.SpeciesID, *b.SireID, "male", "father"); err != nil {
			return err
		}
	}
	if len(b.DamIDs) > 100 {
		return Invalid("choose at most 100 mothers, or a breeding flock instead")
	}
	seen, dams := map[string]bool{}, []string{}
	for _, d := range b.DamIDs {
		if d == "" || seen[d] {
			continue
		}
		seen[d] = true
		if err := s.checkParent(ctx, q, farmID, b.SpeciesID, d, "female", "mother"); err != nil {
			return err
		}
		dams = append(dams, d)
	}
	b.DamIDs = dams
	if b.ParentBatchID != nil {
		p, err := s.getBatchTx(ctx, q, farmID, *b.ParentBatchID)
		if errors.Is(err, ErrNotFound) {
			return Invalid("the breeding flock wasn't found")
		}
		if err != nil {
			return err
		}
		if p.SpeciesID != b.SpeciesID {
			return Invalid("the breeding flock must be the same kind of animal")
		}
	}
	if selfID != "" { // changing an existing flock: its parents can't come from it
		all := append([]string{}, dams...)
		if b.SireID != nil {
			all = append(all, *b.SireID)
		}
		if b.ParentBatchID != nil {
			all = append(all, *b.ParentBatchID)
		}
		for _, p := range all {
			if loop, err := s.descends(ctx, farmID, p, selfID); err != nil {
				return err
			} else if loop {
				return Invalid("%s can't be its own ancestor", b.Tag)
			}
		}
	}
	return nil
}

// kinship is the farm's family graph: parents of each animal and flock, and the flock each came out of.
type kinship struct {
	parents Parents
	origin  map[string]string
}

func (s *Store) kinship(ctx context.Context, q queryer, farmID string) (kinship, error) {
	k := kinship{Parents{}, map[string]string{}}
	rows, err := q.QueryContext(ctx, `SELECT id, COALESCE(dam_id,''), COALESCE(sire_id,''), dam_ids, COALESCE(parent_batch_id,''), COALESCE(split_from,'') FROM batches WHERE farm_id=?`, farmID)
	if err != nil {
		return k, err
	}
	for rows.Next() {
		var id, d, sire, dams, pb, split string
		if err := rows.Scan(&id, &d, &sire, &dams, &pb, &split); err != nil {
			rows.Close()
			return k, err
		}
		var list []string
		_ = json.Unmarshal([]byte(dams), &list)
		k.parents[id] = uniqueIDs(append([]string{d, sire, pb}, list...))
		if split != "" {
			k.origin[id] = split
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return k, err
	}
	rows, err = q.QueryContext(ctx, `SELECT id, COALESCE(dam_id,''), COALESCE(sire_id,''), COALESCE(origin_batch_id,'') FROM animals WHERE farm_id=?`, farmID)
	if err != nil {
		return k, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, d, sire, from string
		if err := rows.Scan(&id, &d, &sire, &from); err != nil {
			return k, err
		}
		own := []string{d, sire}
		if from != "" {
			k.origin[id] = from
			if d == "" { // the mother is one of the flock's
				own = append(own, k.parents[from]...)
			}
		}
		k.parents[id] = uniqueIDs(own)
	}
	return k, rows.Err()
}

func uniqueIDs(ids []string) []string {
	out := []string{}
	for _, x := range ids {
		if x != "" && !contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}

// line is an animal or flock with the flocks it came out of: a bird, its flock, the flock that was split from.
func (k kinship) line(id string) []string {
	out := []string{}
	for id != "" && !contains(out, id) {
		out = append(out, id)
		id = k.origin[id]
	}
	return out
}

func (k kinship) relation(a, b string) string {
	if a == "" || b == "" {
		return ""
	}
	if a == b {
		return "the same animal"
	}
	la, lb := k.line(a), k.line(b)
	for _, x := range la {
		if contains(lb, x) {
			return "from the same flock"
		}
	}
	for _, x := range la {
		for _, y := range lb {
			if r := Relation(k.parents, x, y); r != "" {
				return r
			}
		}
	}
	return ""
}

func (s *Store) relation(ctx context.Context, q queryer, farmID, a, b string) (string, error) {
	k, err := s.kinship(ctx, q, farmID)
	if err != nil {
		return "", err
	}
	return k.relation(a, b), nil
}

// descends says whether id comes from ancestor (or is it), however many generations back.
func (s *Store) descends(ctx context.Context, farmID, id, ancestor string) (bool, error) {
	k, err := s.kinship(ctx, s.DB, farmID)
	if err != nil {
		return false, err
	}
	seen, todo := map[string]bool{}, []string{id}
	for len(todo) > 0 {
		x := todo[0]
		todo = todo[1:]
		if x == ancestor {
			return true, nil
		}
		if seen[x] || x == "" {
			continue
		}
		seen[x] = true
		todo = append(todo, k.parents[x]...)
		todo = append(todo, k.origin[x])
	}
	return false, nil
}

// known makes sure an id is one of the farm's animals or flocks.
func (s *Store) known(ctx context.Context, farmID, id string) error {
	if _, err := s.GetAnimal(ctx, farmID, id); !errors.Is(err, ErrNotFound) {
		return err
	}
	_, err := s.GetBatch(ctx, farmID, id)
	return err
}

// CheckPairing tells the user whether a planned mating is related. Either side can be a flock.
func (s *Store) CheckPairing(ctx context.Context, farmID, damID, sireID string) (string, error) {
	for _, id := range []string{damID, sireID} {
		if err := s.known(ctx, farmID, id); err != nil {
			return "", err
		}
	}
	return s.relation(ctx, s.DB, farmID, damID, sireID)
}

// Kin is one relative or possible mate.
type Kin struct {
	Type     string `json:"type"` // animal | batch
	ID       string `json:"id"`
	Tag      string `json:"tag"`
	Name     string `json:"name"`
	Sex      string `json:"sex,omitempty"`
	Count    int    `json:"count,omitempty"`
	Status   string `json:"status"`
	Relation string `json:"relation,omitempty"`
}

// Family is what an animal's or flock's family page shows beyond its own parents.
type Family struct {
	Origin   *Kin   `json:"origin,omitempty"`  // the flock it came out of
	Flocks   []Kin  `json:"flocks"`            // flocks bred from it
	Breeders []Kin  `json:"breeders"`          // birds picked from this flock and given their own IDs
	Mates    []Kin  `json:"mates"`             // possible mates on the farm, unrelated first
	Warning  string `json:"warning,omitempty"` // its own parents are related
}

// FamilyOf lists the flocks bred from an animal or flock, the breeders picked from it, and possible mates.
func (s *Store) FamilyOf(ctx context.Context, farmID, typ, id string) (Family, error) {
	f := Family{Flocks: []Kin{}, Breeders: []Kin{}, Mates: []Kin{}}
	k, err := s.kinship(ctx, s.DB, farmID)
	if err != nil {
		return f, err
	}
	species, sex, active := "", "", false
	if typ == "batch" {
		b, err := s.GetBatch(ctx, farmID, id)
		if err != nil {
			return f, err
		}
		species, active = b.SpeciesID, b.Status == "active"
		moms := append([]string{}, b.DamIDs...)
		if b.ParentBatchID != nil {
			moms = append(moms, *b.ParentBatchID)
		}
		if b.SireID != nil {
			for _, m := range moms {
				if r := k.relation(*b.SireID, m); r != "" {
					f.Warning = r
					break
				}
			}
		}
	} else {
		a, err := s.GetAnimal(ctx, farmID, id)
		if err != nil {
			return f, err
		}
		species, sex, active = a.SpeciesID, a.Sex, isActiveStatus(a.Status)
		if a.DamID != nil && a.SireID != nil {
			f.Warning = k.relation(*a.DamID, *a.SireID)
		}
	}
	batches, err := s.ListBatches(ctx, farmID, species, "all", "")
	if err != nil {
		return f, err
	}
	animals, err := s.ListAnimals(ctx, farmID, AnimalFilter{SpeciesID: species, Status: "all"})
	if err != nil {
		return f, err
	}
	kinB := func(b Batch) Kin {
		return Kin{Type: "batch", ID: b.ID, Tag: b.Tag, Name: b.Name, Count: b.LiveCount, Status: b.Status}
	}
	kinA := func(a Animal) Kin {
		return Kin{Type: "animal", ID: a.ID, Tag: a.Tag, Name: a.Nickname, Sex: a.Sex, Status: a.Status}
	}
	for _, b := range batches {
		if b.ID == k.origin[id] {
			o := kinB(b)
			f.Origin = &o
		}
		if contains(k.parents[b.ID], id) {
			f.Flocks = append(f.Flocks, kinB(b))
		}
		if active && b.Status == "active" && b.ID != id && b.Stage != "incubating" && sex == "male" {
			x := kinB(b)
			x.Relation = k.relation(id, b.ID)
			f.Mates = append(f.Mates, x)
		}
	}
	for _, a := range animals {
		if typ == "batch" && a.OriginBatchID != nil && *a.OriginBatchID == id {
			f.Breeders = append(f.Breeders, kinA(a))
		}
		fits := (sex == "male" && a.Sex == "female") || ((sex == "female" || typ == "batch") && a.Sex == "male")
		if active && a.ID != id && fits && isActiveStatus(a.Status) {
			x := kinA(a)
			x.Relation = k.relation(id, a.ID)
			f.Mates = append(f.Mates, x)
		}
	}
	sort.SliceStable(f.Mates, func(i, j int) bool { return f.Mates[i].Relation == "" && f.Mates[j].Relation != "" })
	if len(f.Mates) > 60 {
		f.Mates = f.Mates[:60]
	}
	return f, nil
}
