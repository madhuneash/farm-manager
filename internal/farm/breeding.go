package farm

import (
	"context"
	"sort"
)

// Parents maps an animal id to its known dam and sire ids.
type Parents map[string][2]string // [dam, sire]

// Relation describes how two animals are related, or "" if no close relation is known.
// It looks two generations back, which catches the matings breeders most want to avoid.
func Relation(p Parents, a, b string) string {
	if a == "" || b == "" {
		return ""
	}
	if a == b {
		return "the same animal"
	}
	pa, pb := parentsOf(p, a), parentsOf(p, b)
	if contains(pa, b) || contains(pb, a) {
		return "parent and offspring"
	}
	ga, gb := grandparents(p, a), grandparents(p, b)
	if contains(ga, b) || contains(gb, a) {
		return "grandparent and grandchild"
	}
	shared := 0
	for _, x := range pa {
		if contains(pb, x) {
			shared++
		}
	}
	switch shared {
	case 2:
		return "full siblings"
	case 1:
		return "half siblings"
	}
	// Uncle/aunt: one animal's parent is the other's sibling.
	for _, x := range pa {
		if sib(p, x, b) {
			return "aunt/uncle and niece/nephew"
		}
	}
	for _, x := range pb {
		if sib(p, x, a) {
			return "aunt/uncle and niece/nephew"
		}
	}
	for _, x := range ga {
		if contains(gb, x) {
			return "cousins"
		}
	}
	return ""
}

func sib(p Parents, x, y string) bool {
	px, py := parentsOf(p, x), parentsOf(p, y)
	for _, v := range px {
		if contains(py, v) {
			return true
		}
	}
	return false
}

func parentsOf(p Parents, id string) []string {
	v, ok := p[id]
	if !ok {
		return nil
	}
	out := []string{}
	for _, x := range v {
		if x != "" {
			out = append(out, x)
		}
	}
	return out
}

func grandparents(p Parents, id string) []string {
	out := []string{}
	for _, x := range parentsOf(p, id) {
		out = append(out, parentsOf(p, x)...)
	}
	return out
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func (s *Store) parents(ctx context.Context, q queryer, farmID string) (Parents, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, COALESCE(dam_id,''), COALESCE(sire_id,'') FROM animals WHERE farm_id=?`, farmID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	p := Parents{}
	for rows.Next() {
		var id, d, s string
		if err := rows.Scan(&id, &d, &s); err != nil {
			return nil, err
		}
		p[id] = [2]string{d, s}
	}
	return p, rows.Err()
}

func (s *Store) relation(ctx context.Context, q queryer, farmID, a, b string) (string, error) {
	p, err := s.parents(ctx, q, farmID)
	if err != nil {
		return "", err
	}
	return Relation(p, a, b), nil
}

// CheckPairing tells the user whether a planned mating is related.
func (s *Store) CheckPairing(ctx context.Context, farmID, damID, sireID string) (string, error) {
	if _, err := s.GetAnimal(ctx, farmID, damID); err != nil {
		return "", err
	}
	if _, err := s.GetAnimal(ctx, farmID, sireID); err != nil {
		return "", err
	}
	return s.relation(ctx, s.DB, farmID, damID, sireID)
}

// TreeNode is one animal in a family tree.
type TreeNode struct {
	ID       string    `json:"id"`
	Tag      string    `json:"tag"`
	Nickname string    `json:"nickname"`
	Sex      string    `json:"sex"`
	Status   string    `json:"status"`
	Dam      *TreeNode `json:"dam,omitempty"`
	Sire     *TreeNode `json:"sire,omitempty"`
}

// FamilyTree returns three generations of ancestors and the direct offspring of an animal.
func (s *Store) FamilyTree(ctx context.Context, farmID, id string) (*TreeNode, []Animal, error) {
	var build func(id string, depth int) (*TreeNode, error)
	build = func(id string, depth int) (*TreeNode, error) {
		if id == "" || depth > 3 {
			return nil, nil
		}
		a, err := s.GetAnimal(ctx, farmID, id)
		if err != nil {
			return nil, err
		}
		n := &TreeNode{ID: a.ID, Tag: a.Tag, Nickname: a.Nickname, Sex: a.Sex, Status: a.Status}
		if a.DamID != nil {
			if n.Dam, err = build(*a.DamID, depth+1); err != nil {
				return nil, err
			}
		}
		if a.SireID != nil {
			if n.Sire, err = build(*a.SireID, depth+1); err != nil {
				return nil, err
			}
		}
		return n, nil
	}
	root, err := build(id, 1)
	if err != nil {
		return nil, nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+animalCols+animalFrom+` WHERE a.farm_id=? AND (a.dam_id=? OR a.sire_id=?) ORDER BY a.dob DESC`, farmID, id, id)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	kids := []Animal{}
	for rows.Next() {
		k, err := scanAnimal(rows)
		if err != nil {
			return nil, nil, err
		}
		kids = append(kids, k)
	}
	return root, kids, rows.Err()
}

// Pregnancy is a served or pregnant female with her expected due date.
type Pregnancy struct {
	AnimalID    string `json:"animal_id"`
	Tag         string `json:"tag"`
	Nickname    string `json:"nickname"`
	SpeciesID   string `json:"species_id"`
	Status      string `json:"status"`
	ServiceDate string `json:"service_date"`
	SireTag     string `json:"sire_tag"`
	ExpectedDue string `json:"expected_due"`
	DaysLeft    int    `json:"days_left"`
	Inbreeding  string `json:"inbreeding,omitempty"`
}

// BreedingPerformance summarises a female's births.
type BreedingPerformance struct {
	Births          int     `json:"births"`
	BornAlive       int     `json:"born_alive"`
	BornDead        int     `json:"born_dead"`
	AvgLitter       float64 `json:"avg_litter"`
	AvgIntervalDays int     `json:"avg_interval_days"` // days between births
}

// Pregnancies lists every served or pregnant female, soonest due first.
func (s *Store) Pregnancies(ctx context.Context, farmID string) ([]Pregnancy, error) {
	animals, err := s.ListAnimals(ctx, farmID, AnimalFilter{})
	if err != nil {
		return nil, err
	}
	today := s.today()
	out := []Pregnancy{}
	for _, a := range animals {
		if a.Status != "served" && a.Status != "pregnant" {
			continue
		}
		svc, err := s.lastEvent(ctx, s.DB, farmID, a.ID, "service", today)
		if err != nil {
			return nil, err
		}
		p := Pregnancy{AnimalID: a.ID, Tag: a.Tag, Nickname: a.Nickname, SpeciesID: a.SpeciesID, Status: a.Status}
		if svc != nil {
			p.ServiceDate = svc.Date
			p.SireTag, _ = svc.Data["sire_tag"].(string)
			if p.SireTag == "" {
				p.SireTag, _ = svc.Data["sire_note"].(string)
			}
			p.Inbreeding, _ = svc.Data["inbreeding"].(string)
			sp, err := s.SpeciesFor(ctx, s.DB, farmID, a.SpeciesID)
			if err != nil {
				return nil, err
			}
			if g := sp.GestationOrIncubation(); g > 0 {
				p.ExpectedDue = addDays(svc.Date, g)
				p.DaysLeft = daysBetween(today, p.ExpectedDue)
			}
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ExpectedDue == "" {
			return false
		}
		if out[j].ExpectedDue == "" {
			return true
		}
		return out[i].ExpectedDue < out[j].ExpectedDue
	})
	return out, nil
}

// Performance computes a female's breeding record from her birth events.
func (s *Store) Performance(ctx context.Context, farmID, animalID string) (BreedingPerformance, error) {
	evs, err := s.ListEvents(ctx, farmID, EventFilter{SubjectType: "animal", SubjectID: animalID, Types: []string{"birth"}})
	if err != nil {
		return BreedingPerformance{}, err
	}
	var p BreedingPerformance
	dates := []string{}
	for _, e := range evs {
		if e.VoidedAt != nil {
			continue
		}
		p.Births++
		alive, _ := e.Data["alive"].(float64)
		dead, _ := e.Data["dead"].(float64)
		p.BornAlive += int(alive)
		p.BornDead += int(dead)
		dates = append(dates, e.Date)
	}
	if p.Births > 0 {
		p.AvgLitter = round1(float64(p.BornAlive+p.BornDead) / float64(p.Births))
	}
	if len(dates) > 1 {
		sort.Strings(dates)
		p.AvgIntervalDays = daysBetween(dates[0], dates[len(dates)-1]) / (len(dates) - 1)
	}
	return p, nil
}
