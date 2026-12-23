package farm

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

// Each batch can have its own vaccine schedule. It starts as the farm's list for its kind of animal; what is
// changed, turned off or added inside a batch counts only for that batch.

type batchChange struct {
	id      string
	enabled sql.NullBool
	own     catalog.Vaccine // empty name: the farm's entry
}

// batchChanges returns every batch's own changes, by batch.
func (s *Store) batchChanges(ctx context.Context, farmID string) (map[string][]batchChange, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT batch_id, vaccine_id, enabled, data FROM batch_vaccines WHERE farm_id=? ORDER BY updated_at, vaccine_id`, farmID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]batchChange{}
	for rows.Next() {
		var batch, data string
		var c batchChange
		if err := rows.Scan(&batch, &c.id, &c.enabled, &data); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(data), &c.own); err != nil {
			return nil, fmt.Errorf("vaccine %s of batch %s: %w", c.id, batch, err)
		}
		out[batch] = append(out[batch], c)
	}
	return out, rows.Err()
}

// batchList is the farm's list for one kind of animal with a batch's own changes on top.
func batchList(list []FarmVaccine, species string, changes []batchChange) []FarmVaccine {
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
			out = append(out, FarmVaccine{Vaccine: v, Enabled: !c.enabled.Valid || c.enabled.Bool, Origin: "custom", Status: "active", Batch: "only"})
			continue
		}
		if c.own.Name != "" {
			c.own.ID = c.id
			out[i].Vaccine = c.own
		}
		if c.enabled.Valid {
			out[i].Enabled = c.enabled.Bool
		}
		out[i].Batch = "changed"
	}
	return out
}

// BatchVaccines returns the schedule one batch follows.
func (s *Store) BatchVaccines(ctx context.Context, farmID, batchID string) (Batch, []FarmVaccine, error) {
	b, err := s.GetBatch(ctx, farmID, batchID)
	if err != nil {
		return b, nil, err
	}
	_, list, err := s.FarmVaccines(ctx, farmID)
	if err != nil {
		return b, nil, err
	}
	changes, err := s.batchChanges(ctx, farmID)
	if err != nil {
		return b, nil, err
	}
	return b, batchList(list, b.SpeciesID, changes[batchID]), nil
}

func (s *Store) batchVaccine(ctx context.Context, farmID, batchID, vaccineID string) (Batch, FarmVaccine, error) {
	b, list, err := s.BatchVaccines(ctx, farmID, batchID)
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

// SetBatchVaccine turns a vaccine on or off for one batch only.
func (s *Store) SetBatchVaccine(ctx context.Context, farmID, userID, batchID, vaccineID string, enabled bool) error {
	b, v, err := s.batchVaccine(ctx, farmID, batchID, vaccineID)
	if err != nil {
		return err
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO batch_vaccines(farm_id,batch_id,vaccine_id,enabled,updated_by,updated_at) VALUES (?,?,?,?,?,?)
		ON CONFLICT(batch_id,vaccine_id) DO UPDATE SET enabled=excluded.enabled, updated_by=excluded.updated_by, updated_at=excluded.updated_at`,
		farmID, batchID, vaccineID, enabled, userID, s.stamp()); err != nil {
		return err
	}
	return s.Audit(ctx, s.DB, farmID, userID, "vaccine.set", "batch", batchID, fmt.Sprintf("%s: %s %t", b.Tag, v.Name, enabled))
}

// UpdateBatchVaccine changes a vaccine's name, ages and intervals for one batch only.
func (s *Store) UpdateBatchVaccine(ctx context.Context, farmID, userID, batchID, vaccineID string, v catalog.Vaccine) error {
	b, cur, err := s.batchVaccine(ctx, farmID, batchID, vaccineID)
	if err != nil {
		return err
	}
	if len(v.Sources) == 0 {
		v.Sources = cur.Sources
	}
	v.Species = []string{b.SpeciesID}
	if v, err = cleanVaccine(v); err != nil {
		return err
	}
	v.ID, v.Verified, v.Custom, v.RiskBased, v.RegionNote = "", false, cur.Custom, cur.RiskBased, ""
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO batch_vaccines(farm_id,batch_id,vaccine_id,data,updated_by,updated_at) VALUES (?,?,?,?,?,?)
		ON CONFLICT(batch_id,vaccine_id) DO UPDATE SET data=excluded.data, updated_by=excluded.updated_by, updated_at=excluded.updated_at`,
		farmID, batchID, vaccineID, string(raw), userID, s.stamp()); err != nil {
		return err
	}
	return s.Audit(ctx, s.DB, farmID, userID, "vaccine.edit", "batch", batchID, b.Tag+": "+v.Name)
}

// AddBatchVaccine adds a vaccine that only one batch gets.
func (s *Store) AddBatchVaccine(ctx context.Context, farmID, userID, batchID string, v catalog.Vaccine) (FarmVaccine, error) {
	b, err := s.GetBatch(ctx, farmID, batchID)
	if err != nil {
		return FarmVaccine{}, err
	}
	v.Species = []string{b.SpeciesID}
	if v, err = cleanVaccine(v); err != nil {
		return FarmVaccine{}, err
	}
	v.ID, v.Custom, v.Verified = "", true, false
	raw, err := json.Marshal(v)
	if err != nil {
		return FarmVaccine{}, err
	}
	id := "own_" + NewID()[:10]
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO batch_vaccines(farm_id,batch_id,vaccine_id,enabled,data,updated_by,updated_at) VALUES (?,?,?,1,?,?,?)`,
		farmID, batchID, id, string(raw), userID, s.stamp()); err != nil {
		return FarmVaccine{}, err
	}
	v.ID = id
	return FarmVaccine{Vaccine: v, Enabled: true, Origin: "custom", Status: "active", Batch: "only"},
		s.Audit(ctx, s.DB, farmID, userID, "vaccine.add", "batch", batchID, b.Tag+": "+v.Name)
}

// ResetBatchVaccine removes a batch's own change, so it follows the farm's list again; one that only this
// batch had is gone. Doses already given stay in the batch's history.
func (s *Store) ResetBatchVaccine(ctx context.Context, farmID, userID, batchID, vaccineID string) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM batch_vaccines WHERE farm_id=? AND batch_id=? AND vaccine_id=?`, farmID, batchID, vaccineID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return s.Audit(ctx, s.DB, farmID, userID, "vaccine.reset", "batch", batchID, vaccineID)
}

// copyBatchVaccines gives a batch split off another the same schedule; from then on each has its own.
func (s *Store) copyBatchVaccines(ctx context.Context, tx *sql.Tx, farmID, userID, from, to string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO batch_vaccines(farm_id,batch_id,vaccine_id,enabled,data,updated_by,updated_at)
		SELECT farm_id, ?, vaccine_id, enabled, data, ?, ? FROM batch_vaccines WHERE farm_id=? AND batch_id=?`, to, userID, s.stamp(), farmID, from)
	return err
}
