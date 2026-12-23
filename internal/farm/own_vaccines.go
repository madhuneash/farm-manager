package farm

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

// Each batch and each animal with its own ID can have its own vaccine schedule. It starts as the farm's list for
// its kind; what is changed, turned off or added there counts only for that batch or animal.

// ownTable is where a subject type's own changes are kept, and the column with the subject's id.
func ownTable(typ string) (table, col string, err error) {
	switch typ {
	case "batch":
		return "batch_vaccines", "batch_id", nil
	case "animal":
		return "animal_vaccines", "animal_id", nil
	}
	return "", "", Invalid("only a batch or an animal has a vaccine schedule")
}

// ownSubject is whose schedule it is.
type ownSubject struct {
	Tag, SpeciesID string
}

func (s *Store) ownSubject(ctx context.Context, farmID, typ, id string) (ownSubject, error) {
	if typ == "animal" {
		a, err := s.GetAnimal(ctx, farmID, id)
		return ownSubject{a.Tag, a.SpeciesID}, err
	}
	b, err := s.GetBatch(ctx, farmID, id)
	return ownSubject{b.Tag, b.SpeciesID}, err
}

type ownChange struct {
	id      string
	enabled sql.NullBool
	own     catalog.Vaccine // empty name: the farm's entry
}

// ownChanges returns every batch's and animal's own changes, by "type|id".
func (s *Store) ownChanges(ctx context.Context, farmID string) (map[string][]ownChange, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT 'batch|'||batch_id, vaccine_id, enabled, data, updated_at FROM batch_vaccines WHERE farm_id=?
		UNION ALL SELECT 'animal|'||animal_id, vaccine_id, enabled, data, updated_at FROM animal_vaccines WHERE farm_id=? ORDER BY 5, 2`, farmID, farmID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]ownChange{}
	for rows.Next() {
		var subject, data, at string
		var c ownChange
		if err := rows.Scan(&subject, &c.id, &c.enabled, &data, &at); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(data), &c.own); err != nil {
			return nil, fmt.Errorf("vaccine %s of %s: %w", c.id, subject, err)
		}
		out[subject] = append(out[subject], c)
	}
	return out, rows.Err()
}

// ownList is the farm's list for one kind of animal with one batch's or animal's own changes on top.
func ownList(list []FarmVaccine, species string, changes []ownChange) []FarmVaccine {
	var out []FarmVaccine
	at := map[string]int{}
	for _, v := range list {
		if v.ForSpecies(species) {
			at[v.ID] = len(out)
			out = append(out, v)
		}
	}
	for _, c := range changes {
		i, farms := at[c.id]
		if !farms {
			if c.own.Name == "" {
				continue // the farm's vaccine it changed is gone
			}
			v := c.own
			v.ID, v.Custom = c.id, true
			out = append(out, FarmVaccine{Vaccine: v, Enabled: !c.enabled.Valid || c.enabled.Bool, Origin: "custom", Status: "active", Own: "only"})
			continue
		}
		if c.own.Name != "" {
			c.own.ID = c.id
			out[i].Vaccine = c.own
		}
		if c.enabled.Valid {
			out[i].Enabled = c.enabled.Bool
		}
		out[i].Own = "changed"
	}
	return out
}

// OwnVaccines returns the schedule one batch or animal follows.
func (s *Store) OwnVaccines(ctx context.Context, farmID, typ, id string) (ownSubject, []FarmVaccine, error) {
	b, err := s.ownSubject(ctx, farmID, typ, id)
	if err != nil {
		return b, nil, err
	}
	_, list, err := s.FarmVaccines(ctx, farmID)
	if err != nil {
		return b, nil, err
	}
	changes, err := s.ownChanges(ctx, farmID)
	if err != nil {
		return b, nil, err
	}
	return b, ownList(list, b.SpeciesID, changes[typ+"|"+id]), nil
}

func (s *Store) ownVaccine(ctx context.Context, farmID, typ, id, vaccineID string) (ownSubject, FarmVaccine, error) {
	b, list, err := s.OwnVaccines(ctx, farmID, typ, id)
	if err != nil {
		return b, FarmVaccine{}, err
	}
	for _, v := range list {
		if v.ID == vaccineID {
			return b, v, nil
		}
	}
	return b, FarmVaccine{}, ErrNotFound
}

// SetOwnVaccine turns a vaccine on or off for one batch or animal only.
func (s *Store) SetOwnVaccine(ctx context.Context, farmID, userID, typ, id, vaccineID string, enabled bool) error {
	table, col, err := ownTable(typ)
	if err != nil {
		return err
	}
	b, v, err := s.ownVaccine(ctx, farmID, typ, id, vaccineID)
	if err != nil {
		return err
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO `+table+`(farm_id,`+col+`,vaccine_id,enabled,updated_by,updated_at) VALUES (?,?,?,?,?,?)
		ON CONFLICT(`+col+`,vaccine_id) DO UPDATE SET enabled=excluded.enabled, updated_by=excluded.updated_by, updated_at=excluded.updated_at`,
		farmID, id, vaccineID, enabled, userID, s.stamp()); err != nil {
		return err
	}
	return s.Audit(ctx, s.DB, farmID, userID, "vaccine.set", typ, id, fmt.Sprintf("%s: %s %t", b.Tag, v.Name, enabled))
}

// UpdateOwnVaccine changes a vaccine's name, ages and intervals for one batch or animal only.
func (s *Store) UpdateOwnVaccine(ctx context.Context, farmID, userID, typ, id, vaccineID string, v catalog.Vaccine) error {
	table, col, err := ownTable(typ)
	if err != nil {
		return err
	}
	b, cur, err := s.ownVaccine(ctx, farmID, typ, id, vaccineID)
	if err != nil {
		return err
	}
	if len(v.Sources) == 0 {
		v.Sources = cur.Sources
	}
	v.Species = []string{b.SpeciesID}
	if typ == "animal" {
		v.Sex = "" // it is for this one animal
	}
	if v, err = cleanVaccine(v); err != nil {
		return err
	}
	v.ID, v.Verified, v.Custom, v.RiskBased, v.RegionNote = "", false, cur.Custom, cur.RiskBased, ""
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO `+table+`(farm_id,`+col+`,vaccine_id,data,updated_by,updated_at) VALUES (?,?,?,?,?,?)
		ON CONFLICT(`+col+`,vaccine_id) DO UPDATE SET data=excluded.data, updated_by=excluded.updated_by, updated_at=excluded.updated_at`,
		farmID, id, vaccineID, string(raw), userID, s.stamp()); err != nil {
		return err
	}
	return s.Audit(ctx, s.DB, farmID, userID, "vaccine.edit", typ, id, b.Tag+": "+v.Name)
}

// AddOwnVaccine adds a vaccine that only one batch or animal gets.
func (s *Store) AddOwnVaccine(ctx context.Context, farmID, userID, typ, subjectID string, v catalog.Vaccine) (FarmVaccine, error) {
	table, col, err := ownTable(typ)
	if err != nil {
		return FarmVaccine{}, err
	}
	b, err := s.ownSubject(ctx, farmID, typ, subjectID)
	if err != nil {
		return FarmVaccine{}, err
	}
	v.Species = []string{b.SpeciesID}
	if typ == "animal" {
		v.Sex = "" // it is for this one animal
	}
	if v, err = cleanVaccine(v); err != nil {
		return FarmVaccine{}, err
	}
	v.ID, v.Custom, v.Verified = "", true, false
	raw, err := json.Marshal(v)
	if err != nil {
		return FarmVaccine{}, err
	}
	id := "own_" + NewID()[:10]
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO `+table+`(farm_id,`+col+`,vaccine_id,enabled,data,updated_by,updated_at) VALUES (?,?,?,1,?,?,?)`,
		farmID, subjectID, id, string(raw), userID, s.stamp()); err != nil {
		return FarmVaccine{}, err
	}
	v.ID = id
	return FarmVaccine{Vaccine: v, Enabled: true, Origin: "custom", Status: "active", Own: "only"},
		s.Audit(ctx, s.DB, farmID, userID, "vaccine.add", typ, subjectID, b.Tag+": "+v.Name)
}

// ResetOwnVaccine removes a batch's or animal's own change, so it follows the farm's list again; one that only it
// had is gone. Doses already given stay in its history.
func (s *Store) ResetOwnVaccine(ctx context.Context, farmID, userID, typ, id, vaccineID string) error {
	table, col, err := ownTable(typ)
	if err != nil {
		return err
	}
	res, err := s.DB.ExecContext(ctx, `DELETE FROM `+table+` WHERE farm_id=? AND `+col+`=? AND vaccine_id=?`, farmID, id, vaccineID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return s.Audit(ctx, s.DB, farmID, userID, "vaccine.reset", typ, id, vaccineID)
}

// copyOwnVaccines gives a batch split off another, or a bird kept from it as a breeder, the batch's schedule;
// from then on each has its own.
func (s *Store) copyOwnVaccines(ctx context.Context, tx *sql.Tx, farmID, userID, fromBatch, typ, id string) error {
	table, col, err := ownTable(typ)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO `+table+`(farm_id,`+col+`,vaccine_id,enabled,data,updated_by,updated_at)
		SELECT farm_id, ?, vaccine_id, enabled, data, ?, ? FROM batch_vaccines WHERE farm_id=? AND batch_id=?`, id, userID, s.stamp(), farmID, fromBatch)
	return err
}
