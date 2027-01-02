package farm

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Statuses an animal can have. The first group means "still on the farm".
var (
	ActiveStatuses = []string{"active", "served", "pregnant", "lactating", "dry", "sick", "quarantine"}
	ExitStatuses   = []string{"sold", "died", "slaughtered", "given_away", "removed"} // removed: taken off the list, history kept
)

const activeStatusesSQL = `'active','served','pregnant','lactating','dry','sick','quarantine'`

func isActiveStatus(s string) bool {
	for _, a := range ActiveStatuses {
		if a == s {
			return true
		}
	}
	return false
}

// Animal is one individually tracked animal.
type Animal struct {
	ID            string  `json:"id"`
	Tag           string  `json:"tag"`
	OwnTag        string  `json:"own_tag"`
	Nickname      string  `json:"nickname"`
	SpeciesID     string  `json:"species_id"`
	Breed         string  `json:"breed"`
	Sex           string  `json:"sex"`
	DOB           *string `json:"dob"`
	DOBEstimated  bool    `json:"dob_estimated"`
	Source        string  `json:"source"`
	LocationID    *string `json:"location_id"`
	LocationCode  string  `json:"location_code"`
	Status        string  `json:"status"`
	DamID         *string `json:"dam_id"`
	SireID        *string `json:"sire_id"`
	DamTag        string  `json:"dam_tag"`
	SireTag       string  `json:"sire_tag"`
	SireNote      string  `json:"sire_note"`
	OriginBatchID *string `json:"origin_batch_id"`
	Notes         string  `json:"notes"`
	CreatedAt     string  `json:"created_at"`

	// Worked out when listed: baby, young or adult, and the species' own word for it.
	AgeGroup string `json:"age_group,omitempty"`
	AgeName  string `json:"age_name,omitempty"`
}

// NewAnimal is the input for registering an animal.
type NewAnimal struct {
	Animal
	// Purchase, if set, records the purchase price as a money entry.
	PurchasePriceMinor int64  `json:"purchase_price_minor"`
	PurchaseKind       string `json:"purchase_kind"` // setup (initial stock) | running
	Date               string `json:"date"`          // registration / purchase date, default today
}

const animalCols = `a.id, a.tag, a.own_tag, a.nickname, a.species_id, a.breed, a.sex, a.dob, a.dob_estimated, a.source,
	a.location_id, COALESCE(l.code,''), a.status, a.dam_id, a.sire_id, COALESCE(d.tag,''), COALESCE(s.tag,''), a.sire_note,
	a.origin_batch_id, a.notes, a.created_at`

const animalFrom = ` FROM animals a
	LEFT JOIN locations l ON l.id=a.location_id
	LEFT JOIN animals d ON d.id=a.dam_id
	LEFT JOIN animals s ON s.id=a.sire_id `

func scanAnimal(sc interface{ Scan(...any) error }) (Animal, error) {
	var a Animal
	var est int
	err := sc.Scan(&a.ID, &a.Tag, &a.OwnTag, &a.Nickname, &a.SpeciesID, &a.Breed, &a.Sex, &a.DOB, &est, &a.Source,
		&a.LocationID, &a.LocationCode, &a.Status, &a.DamID, &a.SireID, &a.DamTag, &a.SireTag, &a.SireNote,
		&a.OriginBatchID, &a.Notes, &a.CreatedAt)
	a.DOBEstimated = est == 1
	return a, err
}

// CreateAnimal registers an animal and gives it the next ID for its species.
func (s *Store) CreateAnimal(ctx context.Context, farmID, userID, currency string, in NewAnimal) (Animal, error) {
	var out Animal
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		var err error
		out, err = s.createAnimalTx(ctx, tx, farmID, userID, in)
		if err != nil {
			return err
		}
		if in.PurchasePriceMinor > 0 {
			kind := in.PurchaseKind
			if kind != "running" {
				kind = "setup"
			}
			_, err = s.insertMoney(ctx, tx, farmID, userID, MoneyEntry{
				Kind: kind, Category: "livestock_purchase", AmountMinor: in.PurchasePriceMinor, Currency: currency,
				Date: in.Date, Description: "Purchase of " + out.Tag, LinkType: "animal", LinkID: out.ID,
			})
		}
		return err
	})
	if err != nil {
		return Animal{}, err
	}
	return s.GetAnimal(ctx, farmID, out.ID)
}

func (s *Store) createAnimalTx(ctx context.Context, tx *sql.Tx, farmID, userID string, in NewAnimal) (Animal, error) {
	a := in.Animal
	sp, err := s.SpeciesFor(ctx, tx, farmID, a.SpeciesID)
	if err != nil {
		return a, err
	}
	if err := enableSpecies(ctx, tx, farmID, sp); err != nil {
		return a, err
	}
	switch a.Sex {
	case "female", "male", "unknown":
	case "":
		a.Sex = "unknown"
	default:
		return a, Invalid("sex must be female, male or unknown")
	}
	if a.Status == "" {
		a.Status = "active"
	}
	if !isActiveStatus(a.Status) {
		return a, Invalid("a new animal must have an active status")
	}
	if a.Source == "" {
		a.Source = "purchased"
	}
	if in.Date == "" {
		in.Date = s.today(farmID)
	}
	if _, err := ParseDate(in.Date); err != nil {
		return a, err
	}
	if a.DOB != nil && *a.DOB == "" {
		a.DOB = nil
	}
	if a.DOB != nil {
		if _, err := ParseDate(*a.DOB); err != nil {
			return a, err
		}
		if err := s.checkBirthDay(ctx, farmID, *a.DOB, in.Date); err != nil {
			return a, err
		}
	}
	if in.Date > addDays(s.today(farmID), 1) {
		return a, Invalid("the date can't be in the future")
	}
	if in.PurchasePriceMinor < 0 {
		return a, Invalid("the price can't be below zero")
	}
	if len([]rune(a.Nickname)) > 80 || len([]rune(a.OwnTag)) > 80 || len([]rune(a.Breed)) > 80 {
		return a, Invalid("the name, your tag or the breed is too long (80 letters at most)")
	}
	if len([]rune(a.Notes)) > 1000 {
		return a, Invalid("the note is too long (1000 letters at most)")
	}
	if a.DOB == nil && a.Sex == "unknown" && strings.TrimSpace(a.Nickname+a.OwnTag+a.Breed+a.Notes) == "" {
		if err := ask(ctx, "Only the kind of animal is filled in. Save it like this?"); err != nil {
			return a, err
		}
	}
	if err := s.locationBelongs(ctx, tx, farmID, a.LocationID); err != nil {
		return a, err
	}
	for _, p := range []*string{a.DamID, a.SireID} {
		if p != nil && *p != "" {
			if _, err := s.getAnimalTx(ctx, tx, farmID, *p); err != nil {
				return a, Invalid("parent animal not found")
			}
		}
	}
	a.DamID, a.SireID = nilIfEmpty(a.DamID), nilIfEmpty(a.SireID)
	a.LocationID = nilIfEmpty(a.LocationID)
	if err := tagIsFree(ctx, tx, farmID, "", a.OwnTag); err != nil {
		return a, err
	}

	year := yearOf(in.Date)
	_, tag, err := freeNumber(ctx, tx, farmID, sp.Code, year, "animals", "tag", func(n int) string { return AnimalTag(sp.Code, year, n) })
	if err != nil {
		return a, err
	}
	a.ID, a.Tag = NewID(), tag
	est := 0
	if a.DOBEstimated {
		est = 1
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO animals(id,farm_id,tag,own_tag,nickname,species_id,breed,sex,dob,dob_estimated,source,
		location_id,status,dam_id,sire_id,sire_note,origin_batch_id,notes,created_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		a.ID, farmID, a.Tag, strings.TrimSpace(a.OwnTag), strings.TrimSpace(a.Nickname), a.SpeciesID, a.Breed, a.Sex, a.DOB, est, a.Source,
		a.LocationID, a.Status, a.DamID, a.SireID, a.SireNote, a.OriginBatchID, a.Notes, s.stamp())
	if err != nil {
		return a, err
	}
	if err := s.Audit(ctx, tx, farmID, userID, "animal.create", "animal", a.ID, a.Tag); err != nil {
		return a, err
	}
	return a, nil
}

// tagIsFree asks when another animal on the farm has the same ear tag: an official number belongs to one animal only.
func tagIsFree(ctx context.Context, q queryer, farmID, id, own string) error {
	if own = strings.TrimSpace(own); own == "" {
		return nil
	}
	rows, err := q.QueryContext(ctx, `SELECT tag, nickname, status FROM animals WHERE farm_id=? AND id<>? AND LOWER(TRIM(own_tag))=LOWER(?)`, farmID, id, own)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var tag, nick, status string
		if err := rows.Scan(&tag, &nick, &status); err != nil {
			return err
		}
		if isActiveStatus(status) {
			return ask(ctx, "%s already has the ear tag %s. Save it for this animal too?", called(nick, tag), own)
		}
	}
	return rows.Err()
}

func nilIfEmpty(p *string) *string {
	if p == nil || *p == "" {
		return nil
	}
	return p
}

// GetAnimal loads one animal.
func (s *Store) GetAnimal(ctx context.Context, farmID, id string) (Animal, error) {
	return s.getAnimalTx(ctx, s.DB, farmID, id)
}

func (s *Store) getAnimalTx(ctx context.Context, q queryer, farmID, id string) (Animal, error) {
	a, err := scanAnimal(q.QueryRowContext(ctx, `SELECT `+animalCols+animalFrom+` WHERE a.farm_id=? AND a.id=?`, farmID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return a, ErrNotFound
	}
	return a, err
}

// AnimalFilter narrows ListAnimals.
type AnimalFilter struct {
	SpeciesID string
	Status    string // "" = on farm, "past" = no longer on the farm, "all", or one status
	Sex       string
	Query     string
}

// ListAnimals returns animals matching the filter, newest first.
func (s *Store) ListAnimals(ctx context.Context, farmID string, f AnimalFilter) ([]Animal, error) {
	q := `SELECT ` + animalCols + animalFrom + ` WHERE a.farm_id=?`
	args := []any{farmID}
	if f.SpeciesID != "" {
		q += ` AND a.species_id=?`
		args = append(args, f.SpeciesID)
	}
	switch f.Status {
	case "":
		q += ` AND a.status IN (` + activeStatusesSQL + `)`
	case "past":
		q += ` AND a.status NOT IN (` + activeStatusesSQL + `)`
	case "all":
	default:
		q += ` AND a.status=?`
		args = append(args, f.Status)
	}
	if f.Sex != "" {
		q += ` AND a.sex=?`
		args = append(args, f.Sex)
	}
	if f.Query != "" {
		like := "%" + f.Query + "%"
		q += ` AND (a.tag LIKE ? OR a.own_tag LIKE ? OR a.nickname LIKE ? OR a.breed LIKE ?)`
		args = append(args, like, like, like, like)
	}
	q += ` ORDER BY a.created_at DESC, a.tag DESC LIMIT 1000`
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Animal{}
	for rows.Next() {
		a, err := scanAnimal(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	return out, s.ageAnimals(ctx, farmID, out)
}

// AnimalPatch holds editable fields; nil means unchanged.
type AnimalPatch struct {
	Nickname *string `json:"nickname"`
	OwnTag   *string `json:"own_tag"`
	Breed    *string `json:"breed"`
	Notes    *string `json:"notes"`
	DOB      *string `json:"dob"`
	Sex      *string `json:"sex"`
	DamID    *string `json:"dam_id"`  // "" clears it
	SireID   *string `json:"sire_id"` // "" clears it
	SireNote *string `json:"sire_note"`
	Status   *string `json:"status"` // only active statuses; exits go through events
}

// UpdateAnimal edits descriptive fields. Location and exits are changed by events, so history is kept.
func (s *Store) UpdateAnimal(ctx context.Context, farmID, userID, id string, p AnimalPatch) (Animal, error) {
	a, err := s.GetAnimal(ctx, farmID, id)
	if err != nil {
		return a, err
	}
	set := []string{}
	args := []any{}
	add := func(col string, v any) { set = append(set, col+"=?"); args = append(args, v) }
	for _, f := range []*string{p.Nickname, p.OwnTag, p.Breed} {
		if f != nil && len([]rune(strings.TrimSpace(*f))) > 80 {
			return a, Invalid("the name, your tag or the breed is too long (80 letters at most)")
		}
	}
	if p.Notes != nil && len([]rune(*p.Notes)) > 1000 {
		return a, Invalid("the note is too long (1000 letters at most)")
	}
	if p.Nickname != nil {
		add("nickname", strings.TrimSpace(*p.Nickname))
	}
	if p.OwnTag != nil {
		if !strings.EqualFold(strings.TrimSpace(*p.OwnTag), a.OwnTag) {
			if err := tagIsFree(ctx, s.DB, farmID, id, *p.OwnTag); err != nil {
				return a, err
			}
		}
		add("own_tag", strings.TrimSpace(*p.OwnTag))
	}
	if p.Breed != nil {
		add("breed", strings.TrimSpace(*p.Breed))
	}
	if p.Notes != nil {
		add("notes", *p.Notes)
	}
	if p.DOB != nil {
		if *p.DOB == "" {
			add("dob", nil)
		} else {
			if _, err := ParseDate(*p.DOB); err != nil {
				return a, err
			}
			add("dob", *p.DOB)
		}
	}
	if p.Sex != nil {
		if *p.Sex != "female" && *p.Sex != "male" && *p.Sex != "unknown" {
			return a, Invalid("sex must be female, male or unknown")
		}
		add("sex", *p.Sex)
	}
	for _, x := range []struct {
		col, sex, what string
		id             *string
	}{{"dam_id", "female", "mother", p.DamID}, {"sire_id", "male", "father", p.SireID}} {
		if x.id == nil {
			continue
		}
		if *x.id == "" {
			add(x.col, nil)
			continue
		}
		if err := s.checkParent(ctx, s.DB, farmID, a.SpeciesID, *x.id, x.sex, x.what); err != nil {
			return a, err
		}
		if loop, err := s.descends(ctx, farmID, *x.id, a.ID); err != nil {
			return a, err
		} else if loop {
			return a, Invalid("%s can't be its own ancestor", a.Tag)
		}
		add(x.col, *x.id)
	}
	if p.SireNote != nil {
		add("sire_note", strings.TrimSpace(*p.SireNote))
	}
	if p.Status != nil {
		if !isActiveStatus(a.Status) {
			return a, Invalid("this animal has left the farm; void the exit event to change it")
		}
		if !isActiveStatus(*p.Status) {
			return a, Invalid("use a sale, death or slaughter entry to record an animal leaving")
		}
		add("status", *p.Status)
	}
	if len(set) == 0 {
		return a, nil
	}
	args = append(args, farmID, id)
	if _, err := s.DB.ExecContext(ctx, `UPDATE animals SET `+strings.Join(set, ",")+` WHERE farm_id=? AND id=?`, args...); err != nil {
		return a, err
	}
	if err := s.Audit(ctx, s.DB, farmID, userID, "animal.update", "animal", id, strings.Join(set, ",")); err != nil {
		return a, err
	}
	return s.GetAnimal(ctx, farmID, id)
}

// ---------- Batches ----------

// Batch is a group tracked together: a flock, a fish lot, a rabbit litter.
type Batch struct {
	ID           string  `json:"id"`
	Tag          string  `json:"tag"`
	SpeciesID    string  `json:"species_id"`
	Name         string  `json:"name"`
	Purpose      string  `json:"purpose"`
	Stage        string  `json:"stage"`
	LocationID   *string `json:"location_id"`
	LocationCode string  `json:"location_code"`
	LiveCount    int     `json:"live_count"`
	StartDate    string  `json:"start_date"`
	BornOn       *string `json:"born_on"` // when the animals were born or hatched; nil = the start date
	Status       string  `json:"status"`
	DamID        *string `json:"dam_id"`
	DamTag       string  `json:"dam_tag"`
	Notes        string  `json:"notes"`
	CreatedAt    string  `json:"created_at"`

	// Its parents, for birds hatched on the farm: the male, the hens, or the breeding flock.
	SireID         *string  `json:"sire_id"`
	SireTag        string   `json:"sire_tag"`
	SireNote       string   `json:"sire_note"` // a male from elsewhere
	DamIDs         []string `json:"dam_ids"`
	DamTags        string   `json:"dam_tags"`
	ParentBatchID  *string  `json:"parent_batch_id"`
	ParentBatchTag string   `json:"parent_batch_tag"`
	SplitFrom      *string  `json:"split_from"`

	AgeGroup string `json:"age_group,omitempty"` // worked out when listed, as for an animal
	AgeName  string `json:"age_name,omitempty"`
}

// NewBatch is the input for starting a batch.
type NewBatch struct {
	Batch
	CostMinor int64  `json:"cost_minor"` // price paid for chicks / fingerlings / eggs
	CostKind  string `json:"cost_kind"`  // setup | running
}

const batchCols = `b.id, b.tag, b.species_id, b.name, b.purpose, b.stage, b.location_id, COALESCE(l.code,''), b.live_count,
	b.start_date, b.status, b.dam_id, COALESCE(d.tag,''), b.notes, b.created_at, b.born_on,
	b.sire_id, COALESCE(sr.tag,''), b.sire_note, b.dam_ids,
	COALESCE((SELECT group_concat(x.tag, ', ') FROM json_each(b.dam_ids) j JOIN animals x ON x.id=j.value),''),
	b.parent_batch_id, COALESCE(pb.tag,''), b.split_from`
const batchFrom = ` FROM batches b LEFT JOIN locations l ON l.id=b.location_id LEFT JOIN animals d ON d.id=b.dam_id
	LEFT JOIN animals sr ON sr.id=b.sire_id LEFT JOIN batches pb ON pb.id=b.parent_batch_id `

func scanBatch(sc interface{ Scan(...any) error }) (Batch, error) {
	var b Batch
	var dams string
	err := sc.Scan(&b.ID, &b.Tag, &b.SpeciesID, &b.Name, &b.Purpose, &b.Stage, &b.LocationID, &b.LocationCode, &b.LiveCount,
		&b.StartDate, &b.Status, &b.DamID, &b.DamTag, &b.Notes, &b.CreatedAt, &b.BornOn,
		&b.SireID, &b.SireTag, &b.SireNote, &dams, &b.DamTags, &b.ParentBatchID, &b.ParentBatchTag, &b.SplitFrom)
	b.DamIDs = []string{}
	_ = json.Unmarshal([]byte(dams), &b.DamIDs)
	return b, err
}

// CreateBatch starts a batch with the next batch ID for its species.
func (s *Store) CreateBatch(ctx context.Context, farmID, userID, currency string, in NewBatch) (Batch, error) {
	var id string
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		b, err := s.createBatchTx(ctx, tx, farmID, userID, in.Batch)
		if err != nil {
			return err
		}
		id = b.ID
		if in.CostMinor > 0 {
			kind := in.CostKind
			if kind != "setup" {
				kind = "running"
			}
			_, err = s.insertMoney(ctx, tx, farmID, userID, MoneyEntry{
				Kind: kind, Category: "livestock_purchase", AmountMinor: in.CostMinor, Currency: currency,
				Date: b.StartDate, Description: "Stock for " + b.Tag, LinkType: "batch", LinkID: b.ID,
			})
		}
		return err
	})
	if err != nil {
		return Batch{}, err
	}
	return s.GetBatch(ctx, farmID, id)
}

func (s *Store) createBatchTx(ctx context.Context, tx *sql.Tx, farmID, userID string, b Batch) (Batch, error) {
	sp, err := s.SpeciesFor(ctx, tx, farmID, b.SpeciesID)
	if err != nil {
		return b, err
	}
	if err := enableSpecies(ctx, tx, farmID, sp); err != nil {
		return b, err
	}
	if b.LiveCount < 0 {
		return b, Invalid("count cannot be negative")
	}
	if b.LiveCount > 10_000_000 {
		return b, Invalid("that number is too large")
	}
	if b.LiveCount > 100_000 {
		if err := ask(ctx, "%d is a very large number. Is that right?", b.LiveCount); err != nil {
			return b, err
		}
	}
	if b.LiveCount == 0 {
		if err := ask(ctx, "No number is filled in. Save an empty group?"); err != nil {
			return b, err
		}
	}
	if b.StartDate == "" {
		b.StartDate = s.today(farmID)
	}
	if _, err := ParseDate(b.StartDate); err != nil {
		return b, err
	}
	if b.StartDate > addDays(s.today(farmID), 1) {
		return b, Invalid("the date can't be in the future")
	}
	if b.BornOn != nil && *b.BornOn == "" {
		b.BornOn = nil
	}
	if b.BornOn != nil {
		if err := checkBornOn(*b.BornOn, b.StartDate); err != nil {
			return b, err
		}
	}
	if b.Stage == "" && len(sp.Stages) > 0 {
		b.Stage = sp.Stages[0]
	}
	b.LocationID = nilIfEmpty(b.LocationID)
	if err := s.locationBelongs(ctx, tx, farmID, b.LocationID); err != nil {
		return b, err
	}
	if err := s.checkBatchParents(ctx, tx, farmID, "", &b); err != nil {
		return b, err
	}
	year := yearOf(b.StartDate)
	_, tag, err := freeNumber(ctx, tx, farmID, sp.Code+"-B", year, "batches", "tag", func(n int) string { return BatchTag(sp.Code, year, n) })
	if err != nil {
		return b, err
	}
	b.ID, b.Tag, b.Status = NewID(), tag, "active"
	_, err = tx.ExecContext(ctx, `INSERT INTO batches(id,farm_id,tag,species_id,name,purpose,stage,location_id,live_count,start_date,status,dam_id,notes,created_at,born_on,
		sire_id,sire_note,dam_ids,parent_batch_id,split_from) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		b.ID, farmID, b.Tag, b.SpeciesID, b.Name, b.Purpose, b.Stage, b.LocationID, b.LiveCount, b.StartDate, b.Status, nilIfEmpty(b.DamID), b.Notes, s.stamp(), b.BornOn,
		b.SireID, b.SireNote, jsonList(b.DamIDs), b.ParentBatchID, b.SplitFrom)
	if err != nil {
		return b, err
	}
	// The opening count is itself an event, so the batch timeline is complete.
	if _, err := tx.ExecContext(ctx, `INSERT INTO events(id,farm_id,subject_type,subject_id,type,date,data,created_by,created_at) VALUES (?,?,?,?,?,?,?,?,?)`,
		NewID(), farmID, "batch", b.ID, "stock", b.StartDate, fmt.Sprintf(`{"count":%d,"opening":true}`, b.LiveCount), userID, s.stamp()); err != nil {
		return b, err
	}
	return b, s.Audit(ctx, tx, farmID, userID, "batch.create", "batch", b.ID, b.Tag)
}

// GetBatch loads one batch.
func (s *Store) GetBatch(ctx context.Context, farmID, id string) (Batch, error) {
	return s.getBatchTx(ctx, s.DB, farmID, id)
}

func (s *Store) getBatchTx(ctx context.Context, q queryer, farmID, id string) (Batch, error) {
	b, err := scanBatch(q.QueryRowContext(ctx, `SELECT `+batchCols+batchFrom+` WHERE b.farm_id=? AND b.id=?`, farmID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return b, ErrNotFound
	}
	return b, err
}

// ListBatches returns batches, active ones unless status is "all" or "closed".
func (s *Store) ListBatches(ctx context.Context, farmID, speciesID, status, query string) ([]Batch, error) {
	q := `SELECT ` + batchCols + batchFrom + ` WHERE b.farm_id=?`
	args := []any{farmID}
	if speciesID != "" {
		q += ` AND b.species_id=?`
		args = append(args, speciesID)
	}
	switch status {
	case "":
		q += ` AND b.status='active'`
	case "past":
		q += ` AND b.status<>'active'`
	case "all":
	default:
		q += ` AND b.status=?`
		args = append(args, status)
	}
	if query != "" {
		like := "%" + query + "%"
		q += ` AND (b.tag LIKE ? OR b.name LIKE ?)`
		args = append(args, like, like)
	}
	q += ` ORDER BY b.created_at DESC LIMIT 1000`
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Batch{}
	for rows.Next() {
		b, err := scanBatch(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	s.ageBatches(farmID, out)
	return out, rows.Err()
}

// BatchPatch holds editable batch fields.
type BatchPatch struct {
	Name    *string `json:"name"`
	Purpose *string `json:"purpose"`
	Notes   *string `json:"notes"`
	BornOn  *string `json:"born_on"` // "" clears it

	SireID        *string   `json:"sire_id"`
	SireNote      *string   `json:"sire_note"`
	DamIDs        *[]string `json:"dam_ids"`
	ParentBatchID *string   `json:"parent_batch_id"`
}

// UpdateBatch edits descriptive fields. Counts, stage and location change through events.
func (s *Store) UpdateBatch(ctx context.Context, farmID, userID, id string, p BatchPatch) (Batch, error) {
	cur, err := s.GetBatch(ctx, farmID, id)
	if err != nil {
		return Batch{}, err
	}
	set, args := []string{}, []any{}
	if p.Name != nil {
		set, args = append(set, "name=?"), append(args, *p.Name)
	}
	if p.Purpose != nil {
		set, args = append(set, "purpose=?"), append(args, *p.Purpose)
	}
	if p.Notes != nil {
		set, args = append(set, "notes=?"), append(args, *p.Notes)
	}
	if p.BornOn != nil {
		if *p.BornOn == "" {
			set, args = append(set, "born_on=?"), append(args, nil)
		} else if err := checkBornOn(*p.BornOn, cur.StartDate); err != nil {
			return Batch{}, err
		} else {
			set, args = append(set, "born_on=?"), append(args, *p.BornOn)
		}
	}
	if p.SireID != nil || p.SireNote != nil || p.DamIDs != nil || p.ParentBatchID != nil {
		if p.SireID != nil {
			cur.SireID = p.SireID
		}
		if p.SireNote != nil {
			cur.SireNote = *p.SireNote
		}
		if p.DamIDs != nil {
			cur.DamIDs = *p.DamIDs
		}
		if p.ParentBatchID != nil {
			cur.ParentBatchID = p.ParentBatchID
		}
		if err := s.checkBatchParents(ctx, s.DB, farmID, id, &cur); err != nil {
			return Batch{}, err
		}
		set = append(set, "sire_id=?", "sire_note=?", "dam_ids=?", "parent_batch_id=?")
		args = append(args, cur.SireID, cur.SireNote, jsonList(cur.DamIDs), cur.ParentBatchID)
	}
	if len(set) > 0 {
		args = append(args, farmID, id)
		if _, err := s.DB.ExecContext(ctx, `UPDATE batches SET `+strings.Join(set, ",")+` WHERE farm_id=? AND id=?`, args...); err != nil {
			return Batch{}, err
		}
		if err := s.Audit(ctx, s.DB, farmID, userID, "batch.update", "batch", id, strings.Join(set, ",")); err != nil {
			return Batch{}, err
		}
	}
	return s.GetBatch(ctx, farmID, id)
}

// ---------- Head counts and lookup ----------

// HeadCount is the number of animals of one species on the farm.
type HeadCount struct {
	SpeciesID   string `json:"species_id"`
	Individuals int    `json:"individuals"`
	InBatches   int    `json:"in_batches"`
	Batches     int    `json:"batches"`
	Total       int    `json:"total"`
	Females     int    `json:"females"`
	Males       int    `json:"males"`
}

// HeadCounts returns current counts per species, derived from records (never typed in).
func (s *Store) HeadCounts(ctx context.Context, farmID string) (map[string]*HeadCount, error) {
	out := map[string]*HeadCount{}
	get := func(sp string) *HeadCount {
		if out[sp] == nil {
			out[sp] = &HeadCount{SpeciesID: sp}
		}
		return out[sp]
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT species_id, sex, COUNT(*) FROM animals WHERE farm_id=? AND status IN (`+activeStatusesSQL+`) GROUP BY species_id, sex`, farmID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var sp, sex string
		var n int
		if err := rows.Scan(&sp, &sex, &n); err != nil {
			rows.Close()
			return nil, err
		}
		h := get(sp)
		h.Individuals += n
		switch sex {
		case "female":
			h.Females += n
		case "male":
			h.Males += n
		}
	}
	rows.Close()
	// Eggs in an incubator are not animals yet, so incubating batches are left out.
	rows, err = s.DB.QueryContext(ctx, `SELECT species_id, COUNT(*), COALESCE(SUM(live_count),0) FROM batches WHERE farm_id=? AND status='active' AND stage<>'incubating' GROUP BY species_id`, farmID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var sp string
		var nb, n int
		if err := rows.Scan(&sp, &nb, &n); err != nil {
			return nil, err
		}
		h := get(sp)
		h.Batches, h.InBatches = nb, n
	}
	for _, h := range out {
		h.Total = h.Individuals + h.InBatches
	}
	return out, rows.Err()
}

// LookupResult is what a search or QR scan finds.
type LookupResult struct {
	Type  string `json:"type"` // animal | batch | location
	ID    string `json:"id"`
	Tag   string `json:"tag"`
	Label string `json:"label"`
}

// Lookup finds animals, batches and locations by ID, own tag or nickname.
func (s *Store) Lookup(ctx context.Context, farmID, q string) ([]LookupResult, error) {
	q = strings.TrimSpace(q)
	out := []LookupResult{}
	if q == "" {
		return out, nil
	}
	like := "%" + q + "%"
	rows, err := s.DB.QueryContext(ctx, `
		SELECT 'animal', id, tag, nickname || CASE WHEN own_tag<>'' THEN ' · ' || own_tag ELSE '' END FROM animals
			WHERE farm_id=? AND (tag LIKE ? OR own_tag LIKE ? OR nickname LIKE ?)
		UNION ALL SELECT 'batch', id, tag, name FROM batches WHERE farm_id=? AND (tag LIKE ? OR name LIKE ?)
		UNION ALL SELECT 'location', id, code, name FROM locations WHERE farm_id=? AND (code LIKE ? OR name LIKE ?)
		UNION ALL SELECT 'plot', id, code, name FROM plots WHERE farm_id=? AND (code LIKE ? OR name LIKE ? OR crop_name LIKE ? OR crop_id LIKE ?)
		UNION ALL SELECT 'houseplant', id, code, CASE WHEN nickname<>'' THEN nickname ELSE custom_name END FROM houseplants WHERE farm_id=? AND (code LIKE ? OR nickname LIKE ? OR custom_name LIKE ? OR plant_id LIKE ? OR room LIKE ?)
		UNION ALL SELECT 'propagation', id, code, method FROM propagations WHERE farm_id=? AND (code LIKE ? OR custom_name LIKE ? OR plant_id LIKE ?)
		UNION ALL SELECT 'hive', id, code, name FROM hives WHERE farm_id=? AND (code LIKE ? OR name LIKE ? OR site LIKE ?)
		UNION ALL SELECT 'store', id, code, name FROM stores WHERE farm_id=? AND (code LIKE ? OR name LIKE ? OR crop LIKE ? OR kind LIKE ?)
		LIMIT 30`, farmID, like, like, like, farmID, like, like, farmID, like, like, farmID, like, like, like, like, farmID, like, like, like, like, like, farmID, like, like, like, farmID, like, like, like, farmID, like, like, like, like)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var r LookupResult
		if err := rows.Scan(&r.Type, &r.ID, &r.Tag, &r.Label); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// enableSpecies turns a species on for the farm when its first animal or batch is added, so it shows in the
// species lists and plans. Its settings, if it has any, are kept.
func enableSpecies(ctx context.Context, tx *sql.Tx, farmID string, sp SpeciesConfig) error {
	if sp.Enabled {
		return nil
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO species_configs(farm_id,species_id,mode,enabled,overrides) VALUES (?,?,?,1,'{}')
		ON CONFLICT(farm_id,species_id) DO UPDATE SET enabled=1`, farmID, sp.ID, sp.Mode)
	return err
}
