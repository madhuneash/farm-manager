package farm

import (
	"context"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

// Lists split the animals by age: calves, heifers, adults. The group is worked out each time from the birth date, so
// nobody has to move an animal on by hand.

// ageAt is how many days lie between a birth date and today, -1 when it isn't known.
func (s *Store) ageAt(farmID string, born *string) int {
	if born == nil || *born == "" {
		return -1
	}
	b, err := ParseDate(*born)
	if err != nil {
		return -1
	}
	now, err := ParseDate(s.today(farmID))
	if err != nil {
		return -1
	}
	return int(now.Sub(b).Hours() / 24)
}

func ageName(sp catalog.Species, group string) string {
	for i, id := range catalog.AgeIDs {
		if id == group {
			return catalog.AgeNames(sp)[i]
		}
	}
	return ""
}

// ageAnimals fills in each animal's age group. One that is a parent, in milk, dry or carrying is grown, whatever its age.
func (s *Store) ageAnimals(ctx context.Context, farmID string, list []Animal) error {
	parents := map[string]bool{}
	rows, err := s.DB.QueryContext(ctx, `SELECT dam_id FROM animals WHERE farm_id=?1 AND dam_id IS NOT NULL
		UNION SELECT sire_id FROM animals WHERE farm_id=?1 AND sire_id IS NOT NULL
		UNION SELECT dam_id FROM batches WHERE farm_id=?1 AND dam_id IS NOT NULL
		UNION SELECT sire_id FROM batches WHERE farm_id=?1 AND sire_id IS NOT NULL`, farmID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		parents[id] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range list {
		a := &list[i]
		sp, ok := catalog.Get(a.SpeciesID)
		if !ok {
			sp = catalog.Species{ID: a.SpeciesID}
		}
		a.AgeGroup = catalog.AgeGroup(sp, "", s.ageAt(farmID, a.DOB))
		if parents[a.ID] || a.Status == "lactating" || a.Status == "dry" || a.Status == "pregnant" && a.AgeGroup == "" {
			a.AgeGroup = "adult"
		}
		a.AgeName = ageName(sp, a.AgeGroup)
	}
	return nil
}

// batchStages are the least age group a flock's or a fish lot's own stage stands for. A flock moved on by hand, or one
// bought grown, is not called chicks for the day it came.
var batchStages = map[string]int{"spawn": 0, "fry": 0, "fingerling": 0, "brooding": 0, "growing": 1, "grow_out": 1, "laying": 2, "breeding": 2}

func (s *Store) ageBatches(farmID string, list []Batch) {
	for i := range list {
		b := &list[i]
		sp, ok := catalog.Get(b.SpeciesID)
		if !ok {
			sp = catalog.Species{ID: b.SpeciesID}
		}
		born := b.BornOn
		if born == nil {
			born = &b.StartDate
		}
		b.AgeGroup = catalog.AgeGroup(sp, b.Purpose, s.ageAt(farmID, born))
		if n, ok := batchStages[b.Stage]; ok && (b.AgeGroup == "" || b.AgeGroup == "baby" && n > 0 || b.AgeGroup == "young" && n > 1) {
			b.AgeGroup = catalog.AgeIDs[n]
		}
		b.AgeName = ageName(sp, b.AgeGroup)
	}
}
