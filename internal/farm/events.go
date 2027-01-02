package farm

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Event is one thing that happened to an animal, batch or location.
type Event struct {
	ID            string         `json:"id"`
	SubjectType   string         `json:"subject_type"`
	SubjectID     string         `json:"subject_id"`
	SubjectTag    string         `json:"subject_tag,omitempty"`
	Type          string         `json:"type"`
	Date          string         `json:"date"`
	Data          map[string]any `json:"data"`
	CreatedBy     string         `json:"created_by"`
	CreatedByName string         `json:"created_by_name,omitempty"`
	CreatedAt     string         `json:"created_at"`
	VoidedAt      *string        `json:"voided_at"`
	VoidReason    string         `json:"void_reason,omitempty"`
}

// EventResult is returned after recording an event: the event plus anything it created or warned about.
type EventResult struct {
	Event    Event    `json:"event"`
	Created  []string `json:"created,omitempty"` // tags of new animals/batches
	Warnings []string `json:"warnings,omitempty"`
}

// Event types allowed per subject.
var (
	animalEventTypes = map[string]bool{
		"heat": true, "service": true, "preg_check": true, "birth": true, "abortion": true, "dry_off": true,
		"move": true, "treatment": true, "vaccination": true, "deworming": true, "weigh": true, "production": true,
		"status": true, "death": true, "sale": true, "slaughter": true, "given_away": true, "removed": true, "note": true,
		"labour": true, "illness": true, "vet_visit": true, "cleaning": true,
	}
	batchEventTypes = map[string]bool{
		"stock": true, "hatch": true, "candling": true, "death": true, "cull": true, "sale": true, "harvest": true,
		"move": true, "stage": true, "production": true, "sample": true, "weigh": true, "treatment": true,
		"vaccination": true, "deworming": true, "split": true, "promote": true, "close": true, "removed": true, "note": true,
		"labour": true, "illness": true, "vet_visit": true, "cleaning": true,
	}
	locationEventTypes = map[string]bool{"note": true, "cleaning": true, "repair": true}
)

// RecordEvent validates an event, applies its effect (status, counts, new animals, income) and stores it.
// The event id may come from the client so a retried offline upload is not applied twice.
func (s *Store) RecordEvent(ctx context.Context, farmID, userID, currency string, e Event) (EventResult, error) {
	var res EventResult
	if e.Date == "" {
		e.Date = s.today(farmID)
	}
	if _, err := ParseDate(e.Date); err != nil {
		return res, err
	}
	if e.Date > addDays(s.today(farmID), 1) { // a day's grace for a phone in another time zone
		return res, Invalid("the date can't be in the future")
	}
	if e.Data == nil {
		e.Data = map[string]any{}
	}
	if e.Type == "sale" || e.Type == "harvest" || e.Type == "slaughter" {
		if err := cleanBuyer(e.Data); err != nil {
			return res, err
		}
	}
	if len(e.ID) > 64 {
		return res, Invalid("id too long")
	}
	if e.ID == "" {
		e.ID = NewID()
	} else {
		var n int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM events WHERE id=?`, e.ID).Scan(&n); err != nil {
			return res, err
		}
		if n > 0 { // already applied: idempotent replay
			ev, err := s.getEvent(ctx, s.DB, farmID, e.ID)
			return EventResult{Event: ev}, err
		}
	}
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		a := applier{s: s, ctx: ctx, tx: tx, farmID: farmID, userID: userID, currency: currency, e: &e, res: &res}
		var err error
		switch e.SubjectType {
		case "animal":
			if !animalEventTypes[e.Type] {
				return Invalid("event %q is not allowed for an animal", e.Type)
			}
			err = a.animal()
		case "batch":
			if !batchEventTypes[e.Type] {
				return Invalid("event %q is not allowed for a batch", e.Type)
			}
			err = a.batch()
		case "location":
			if !locationEventTypes[e.Type] {
				return Invalid("event %q is not allowed for a location", e.Type)
			}
			var n int
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM locations WHERE id=? AND farm_id=?`, e.SubjectID, farmID).Scan(&n); err != nil {
				return err
			}
			if n == 0 {
				return ErrNotFound
			}
		default:
			return Invalid("subject_type must be animal, batch or location")
		}
		if err != nil {
			return err
		}
		data, _ := json.Marshal(e.Data)
		if _, err := tx.ExecContext(ctx, `INSERT INTO events(id,farm_id,subject_type,subject_id,type,date,data,created_by,created_at) VALUES (?,?,?,?,?,?,?,?,?)`,
			e.ID, farmID, e.SubjectType, e.SubjectID, e.Type, e.Date, string(data), userID, s.stamp()); err != nil {
			return err
		}
		return s.Audit(ctx, tx, farmID, userID, "event."+e.Type, e.SubjectType, e.SubjectID, e.ID)
	})
	if err != nil {
		return res, err
	}
	ev, err := s.getEvent(ctx, s.DB, farmID, e.ID)
	res.Event = ev
	return res, err
}

type applier struct {
	s        *Store
	ctx      context.Context
	tx       *sql.Tx
	farmID   string
	userID   string
	currency string
	e        *Event
	res      *EventResult
}

// undo records what to restore if the event is voided.
func (a *applier) undo(key string, v any) {
	u, _ := a.e.Data["_undo"].(map[string]any)
	if u == nil {
		u = map[string]any{}
		a.e.Data["_undo"] = u
	}
	u[key] = v
}

func (a *applier) str(key string) string {
	v, _ := a.e.Data[key].(string)
	return strings.TrimSpace(v)
}

func (a *applier) num(key string) float64 {
	switch v := a.e.Data[key].(type) {
	case float64:
		return v
	case int:
		return float64(v)
	case int64:
		return float64(v)
	case json.Number:
		f, _ := v.Float64()
		return f
	}
	return 0
}

func (a *applier) count(key string) (int, error) {
	f := a.num(key)
	if f < 0 || f != float64(int(f)) {
		return 0, Invalid("%s must be a whole number of 0 or more", key)
	}
	return int(f), nil
}

func (a *applier) setStatus(table, id, from, to string) error {
	if from == to {
		return nil
	}
	if _, err := a.tx.ExecContext(a.ctx, `UPDATE `+table+` SET status=? WHERE id=? AND farm_id=?`, to, id, a.farmID); err != nil {
		return err
	}
	a.undo("status", from)
	return nil
}

func (a *applier) income(category, linkType, linkID, desc string) error {
	price := a.num("price_minor")
	if price <= 0 {
		return nil
	}
	if price != float64(int64(price)) {
		return Invalid("price_minor must be a whole number of minor units")
	}
	m, err := a.s.insertMoney(a.ctx, a.tx, a.farmID, a.userID, MoneyEntry{
		Kind: "income", Category: category, AmountMinor: int64(price), Currency: a.currency, Date: a.e.Date,
		Description: desc, LinkType: linkType, LinkID: linkID, SourceEventID: &a.e.ID,
	})
	if err != nil {
		return err
	}
	a.undo("money_id", m.ID)
	return nil
}

// withdrawal stores the dates until which milk, meat and eggs may not be sold after a treatment.
func (a *applier) withdrawal() error {
	pid := a.str("product_id")
	delete(a.e.Data, "withdrawal_until")
	delete(a.e.Data, "withdrawal_usual")
	if pid == "" {
		name := strings.TrimSpace(a.str("product_name"))
		if name == "" {
			if a.str("vaccine") != "" || a.str("vaccine_id") != "" {
				return nil
			}
			return ask(a.ctx, "You haven't said which medicine was given, so the app can't hold back milk, eggs or meat. Save it without a name?")
		}
		milk, meat, eggs, usual, err := a.typedWait(name)
		if err != nil {
			return err
		}
		a.waits(milk, meat, eggs)
		if usual {
			a.e.Data["withdrawal_usual"] = true
			a.res.Warnings = append(a.res.Warnings, fmt.Sprintf("No waiting time is known for %s, so the legal minimum is used: %d days for milk and eggs, %d for meat. If its label says longer, correct this entry.", name, LeastMilkWait, LeastMeatWait))
		}
		return a.nextDue()
	}
	var name string
	var milk, meat, eggs int
	err := a.tx.QueryRowContext(a.ctx, `SELECT name, withdrawal_milk_days, withdrawal_meat_days, withdrawal_eggs_days FROM health_products WHERE id=? AND farm_id=?`,
		pid, a.farmID).Scan(&name, &milk, &meat, &eggs)
	if errors.Is(err, sql.ErrNoRows) {
		return Invalid("medicine/vaccine not found")
	}
	if err != nil {
		return err
	}
	a.e.Data["product_name"] = name
	a.waits(milk, meat, eggs)
	return a.nextDue()
}

func (a *applier) waits(milk, meat, eggs int) {
	w := map[string]any{}
	if milk > 0 {
		w["milk"] = addDays(a.e.Date, milk)
	}
	if meat > 0 {
		w["meat"] = addDays(a.e.Date, meat)
	}
	if eggs > 0 {
		w["eggs"] = addDays(a.e.Date, eggs)
	}
	if len(w) > 0 {
		a.e.Data["withdrawal_until"] = w
	}
}

func (a *applier) nextDue() error {
	if nd := a.str("next_due"); nd != "" {
		if _, err := ParseDate(nd); err != nil {
			return err
		}
	}
	return nil
}

func (a *applier) move(table, id string, current *string) error {
	loc := a.str("location_id")
	if loc == "" {
		return Invalid("choose the new location")
	}
	if err := a.s.locationBelongs(a.ctx, a.tx, a.farmID, &loc); err != nil {
		return err
	}
	if _, err := a.tx.ExecContext(a.ctx, `UPDATE `+table+` SET location_id=? WHERE id=? AND farm_id=?`, loc, id, a.farmID); err != nil {
		return err
	}
	prev := ""
	if current != nil {
		prev = *current
	}
	a.undo("location_id", prev)
	return nil
}

func (a *applier) animal() error {
	an, err := a.s.getAnimalTx(a.ctx, a.tx, a.farmID, a.e.SubjectID)
	if err != nil {
		return err
	}
	a.e.SubjectTag = an.Tag
	sp, err := a.s.SpeciesFor(a.ctx, a.tx, a.farmID, an.SpeciesID)
	if err != nil {
		return err
	}
	active := isActiveStatus(an.Status)
	if !active && a.e.Type != "note" {
		return Invalid("%s is no longer on the farm (%s)", an.Tag, an.Status)
	}
	female := an.Sex == "female"
	born := ""
	if an.DOB != nil {
		born = *an.DOB
	}
	if err := a.sanity(sp, an.Sex, born, "", 1); err != nil {
		return err
	}
	if female && (a.e.Type == "preg_check" || a.e.Type == "birth") {
		if err := a.breedingSanity(an, sp); err != nil {
			return err
		}
	}
	switch a.e.Type {
	case "heat":
		if !female {
			return Invalid("heat can only be recorded for a female")
		}
	case "service":
		if !female {
			return Invalid("service can only be recorded for a female")
		}
		if sire := a.str("sire_id"); sire != "" {
			s, err := a.s.getAnimalTx(a.ctx, a.tx, a.farmID, sire)
			if err != nil {
				return Invalid("sire not found")
			}
			if s.SpeciesID != an.SpeciesID || s.Sex != "male" {
				return Invalid("the sire must be a male %s", strings.ToLower(sp.Name))
			}
			a.e.Data["sire_tag"] = s.Tag
			rel, err := a.s.relation(a.ctx, a.tx, a.farmID, an.ID, s.ID)
			if err != nil {
				return err
			}
			if rel != "" {
				a.res.Warnings = append(a.res.Warnings, fmt.Sprintf("Inbreeding risk: %s and %s are %s.", an.Tag, s.Tag, rel))
				a.e.Data["inbreeding"] = rel
			}
		}
		if g := sp.GestationOrIncubation(); g > 0 {
			a.e.Data["expected_due"] = addDays(a.e.Date, g)
		}
		return a.setStatus("animals", an.ID, an.Status, "served")
	case "preg_check":
		switch a.str("result") {
		case "positive":
			if g := sp.GestationOrIncubation(); g > 0 {
				if svc, err := a.s.lastEvent(a.ctx, a.tx, a.farmID, an.ID, "service", a.e.Date); err == nil && svc != nil {
					a.e.Data["expected_due"] = addDays(svc.Date, g)
				}
			}
			return a.setStatus("animals", an.ID, an.Status, "pregnant")
		case "negative":
			return a.setStatus("animals", an.ID, an.Status, "active")
		default:
			return Invalid("result must be positive or negative")
		}
	case "abortion":
		return a.setStatus("animals", an.ID, an.Status, "active")
	case "dry_off":
		return a.setStatus("animals", an.ID, an.Status, "dry")
	case "birth":
		return a.birth(an, sp)
	case "move":
		return a.move("animals", an.ID, an.LocationID)
	case "treatment", "vaccination", "deworming":
		if err := a.withdrawal(); err != nil {
			return err
		}
		return a.work()
	case "labour", "illness", "vet_visit", "cleaning":
		return a.work()
	case "weigh":
		if a.num("weight_kg") <= 0 {
			return Invalid("enter the weight in kg")
		}
	case "production":
		if a.str("product") == "" || a.num("qty") <= 0 {
			return Invalid("enter the product and quantity")
		}
	case "status":
		st := a.str("status")
		if !isActiveStatus(st) {
			return Invalid("use a sale, death or slaughter entry to record an animal leaving")
		}
		return a.setStatus("animals", an.ID, an.Status, st)
	case "death":
		return a.setStatus("animals", an.ID, an.Status, "died")
	case "sale":
		if err := a.notForMeatYet("animal", an.ID, called(an.Nickname, an.Tag), sp); err != nil {
			return err
		}
		if err := a.income("animal_sale", "animal", an.ID, "Sale of "+an.Tag); err != nil {
			return err
		}
		return a.setStatus("animals", an.ID, an.Status, "sold")
	case "slaughter":
		if err := a.notForMeatYet("animal", an.ID, called(an.Nickname, an.Tag), sp); err != nil {
			return err
		}
		if err := a.income("meat_sale", "animal", an.ID, "Meat from "+an.Tag); err != nil {
			return err
		}
		return a.setStatus("animals", an.ID, an.Status, "slaughtered")
	case "given_away":
		return a.setStatus("animals", an.ID, an.Status, "given_away")
	case "removed":
		// Off the list (entered by mistake, or gone for a reason not above); history stays and voiding the entry restores it.
		return a.setStatus("animals", an.ID, an.Status, "removed")
	}
	return nil
}

func (a *applier) birth(dam Animal, sp SpeciesConfig) error {
	if dam.Sex != "female" {
		return Invalid("births are recorded on the mother")
	}
	alive, err := a.count("alive")
	if err != nil {
		return err
	}
	if _, err := a.count("dead"); err != nil {
		return err
	}
	// Father: given, or from the last service before the birth.
	sireID := a.str("sire_id")
	sireNote := a.str("sire_note")
	if sireID == "" {
		if svc, err := a.s.lastEvent(a.ctx, a.tx, a.farmID, dam.ID, "service", a.e.Date); err == nil && svc != nil {
			sireID, _ = svc.Data["sire_id"].(string)
			if sireNote == "" {
				sireNote, _ = svc.Data["sire_note"].(string)
			}
		}
	}
	if sireID != "" {
		if _, err := a.s.getAnimalTx(a.ctx, a.tx, a.farmID, sireID); err != nil {
			sireID = ""
		}
	}
	if alive > 0 {
		if sp.YoungAsBatch {
			b, err := a.s.createBatchTx(a.ctx, a.tx, a.farmID, a.userID, Batch{
				SpeciesID: dam.SpeciesID, Name: fmt.Sprintf("Litter of %s", dam.Tag), Purpose: "litter",
				Stage: "nursing", LocationID: dam.LocationID, LiveCount: alive, StartDate: a.e.Date, DamID: &dam.ID,
			})
			if err != nil {
				return err
			}
			a.res.Created = append(a.res.Created, b.Tag)
		} else {
			type kid struct {
				Sex      string `json:"sex"`
				Nickname string `json:"nickname"`
				OwnTag   string `json:"own_tag"`
			}
			var kids []kid
			if raw, ok := a.e.Data["offspring"]; ok {
				b, _ := json.Marshal(raw)
				if err := json.Unmarshal(b, &kids); err != nil {
					return Invalid("offspring must be a list of {sex, nickname}")
				}
			}
			for len(kids) < alive {
				kids = append(kids, kid{Sex: "unknown"})
			}
			if len(kids) > alive {
				return Invalid("more offspring details than animals born alive")
			}
			date := a.e.Date
			for _, k := range kids {
				child, err := a.s.createAnimalTx(a.ctx, a.tx, a.farmID, a.userID, NewAnimal{
					Animal: Animal{
						SpeciesID: dam.SpeciesID, Breed: dam.Breed, Sex: k.Sex, Nickname: k.Nickname, OwnTag: k.OwnTag,
						DOB: &date, Source: "born", LocationID: dam.LocationID, DamID: &dam.ID,
						SireID: nilIfEmpty(&sireID), SireNote: sireNote,
					},
					Date: date,
				})
				if err != nil {
					return err
				}
				a.res.Created = append(a.res.Created, child.Tag)
			}
		}
	}
	a.e.Data["created"] = a.res.Created
	next := sp.AfterBirthStatus
	if next == "" {
		next = "active"
	}
	return a.setStatus("animals", dam.ID, dam.Status, next)
}

func (a *applier) changeCount(b Batch, delta int) error {
	n := b.LiveCount + delta
	if n < 0 {
		return Invalid("%s only has %d left", b.Tag, b.LiveCount)
	}
	if _, err := a.tx.ExecContext(a.ctx, `UPDATE batches SET live_count=? WHERE id=? AND farm_id=?`, n, b.ID, a.farmID); err != nil {
		return err
	}
	a.undo("count_delta", delta)
	a.e.Data["count_after"] = n
	return nil
}

func (a *applier) batch() error {
	b, err := a.s.getBatchTx(a.ctx, a.tx, a.farmID, a.e.SubjectID)
	if err != nil {
		return err
	}
	a.e.SubjectTag = b.Tag
	if b.Status != "active" && a.e.Type != "note" {
		return Invalid("%s is closed", b.Tag)
	}
	sp, err := a.s.SpeciesFor(a.ctx, a.tx, a.farmID, b.SpeciesID)
	if err != nil {
		return err
	}
	born := ""
	if b.BornOn != nil {
		born = *b.BornOn
	}
	if err := a.sanity(sp, "", born, b.StartDate, b.LiveCount); err != nil {
		return err
	}
	switch a.e.Type {
	case "stock":
		n, err := a.count("count")
		if err != nil || n == 0 {
			return Invalid("enter how many were added")
		}
		return a.changeCount(b, n)
	case "candling":
		set, err1 := a.count("eggs_set")
		fertile, err2 := a.count("fertile")
		if err1 != nil || err2 != nil || fertile > set {
			return Invalid("fertile eggs cannot be more than eggs set")
		}
		if set > 0 {
			a.e.Data["fertile_pct"] = round1(float64(fertile) * 100 / float64(set))
		}
	case "hatch":
		n, err := a.count("count")
		if err != nil {
			return err
		}
		if b.Stage == "incubating" {
			// Eggs become birds: the count is replaced, and the batch moves to brooding.
			if set := b.LiveCount; set > 0 {
				a.e.Data["hatch_pct"] = round1(float64(n) * 100 / float64(set))
			}
			if err := a.changeCount(b, n-b.LiveCount); err != nil {
				return err
			}
			return a.setStage(b, "brooding")
		}
		return a.changeCount(b, n)
	case "death", "cull":
		n, err := a.count("count")
		if err != nil || n == 0 {
			return Invalid("enter how many")
		}
		return a.closeIfEmpty(b, -n)
	case "sale", "harvest":
		n, err := a.count("count")
		if err != nil {
			return err
		}
		if err := a.notForMeatYet("batch", b.ID, called(b.Name, b.Tag), sp); err != nil {
			return err
		}
		cat := "animal_sale"
		if strings.HasPrefix(sp.Category, "fish") {
			cat = "fish_sale"
		} else if sp.Category == "poultry" {
			cat = "bird_sale"
		}
		verb := map[string]string{"sale": "Sale", "harvest": "Harvest"}[a.e.Type]
		if err := a.income(cat, "batch", b.ID, fmt.Sprintf("%s of %d from %s", verb, n, b.Tag)); err != nil {
			return err
		}
		if n == 0 {
			return nil
		}
		return a.closeIfEmpty(b, -n)
	case "move":
		return a.move("batches", b.ID, b.LocationID)
	case "stage":
		st := a.str("stage")
		if st == "" {
			return Invalid("choose the stage")
		}
		return a.setStage(b, st)
	case "production":
		if a.str("product") == "" || a.num("qty") < 0 {
			return Invalid("enter the product and quantity")
		}
	case "sample":
		n, err := a.count("sample_count")
		w := a.num("sample_weight_g")
		if err != nil || n == 0 || w <= 0 {
			return Invalid("enter the number of fish sampled and their total weight in grams")
		}
		avg := w / float64(n)
		a.e.Data["avg_weight_g"] = round1(avg)
		a.e.Data["est_biomass_kg"] = round1(avg * float64(b.LiveCount) / 1000)
	case "weigh":
		if a.num("avg_weight_g") <= 0 {
			return Invalid("enter the average weight in grams")
		}
		a.e.Data["est_biomass_kg"] = round1(a.num("avg_weight_g") * float64(b.LiveCount) / 1000)
	case "treatment", "vaccination", "deworming":
		if err := a.withdrawal(); err != nil {
			return err
		}
		return a.work()
	case "labour", "illness", "vet_visit", "cleaning":
		return a.work()
	case "split":
		n, err := a.count("count")
		if err != nil || n == 0 || n >= b.LiveCount {
			return Invalid("split count must be between 1 and %d", b.LiveCount-1)
		}
		loc := a.str("location_id")
		nb, err := a.s.createBatchTx(a.ctx, a.tx, a.farmID, a.userID, Batch{
			SpeciesID: b.SpeciesID, Name: "Split from " + b.Tag, Purpose: b.Purpose, Stage: b.Stage,
			LocationID: nilIfEmpty(&loc), LiveCount: n, StartDate: a.e.Date, BornOn: bornOf(b, a.e.Date), DamID: b.DamID,
			SireID: b.SireID, SireNote: b.SireNote, DamIDs: b.DamIDs, ParentBatchID: b.ParentBatchID, SplitFrom: &b.ID,
		})
		if err != nil {
			return err
		}
		if err := a.s.copyOwnVaccines(a.ctx, a.tx, a.farmID, a.userID, b.ID, "batch", nb.ID); err != nil {
			return err
		}
		a.res.Created = append(a.res.Created, nb.Tag)
		a.e.Data["created"] = a.res.Created
		return a.changeCount(b, -n)
	case "promote":
		if b.LiveCount < 1 {
			return Invalid("%s is empty", b.Tag)
		}
		sex := a.str("sex")
		dob := b.StartDate
		if b.BornOn != nil && *b.BornOn != "" {
			dob = *b.BornOn
		}
		dam := b.DamID
		if dam == nil && len(b.DamIDs) == 1 {
			dam = &b.DamIDs[0] // one hen: she is the mother; with several nobody knows which
		}
		child, err := a.s.createAnimalTx(a.ctx, a.tx, a.farmID, a.userID, NewAnimal{
			Animal: Animal{SpeciesID: b.SpeciesID, Sex: sex, Nickname: a.str("nickname"), DOB: &dob, Source: "promoted",
				LocationID: b.LocationID, DamID: dam, SireID: b.SireID, SireNote: b.SireNote, OriginBatchID: &b.ID},
			Date: a.e.Date,
		})
		if err != nil {
			return err
		}
		if err := a.s.copyOwnVaccines(a.ctx, a.tx, a.farmID, a.userID, b.ID, "animal", child.ID); err != nil {
			return err
		}
		a.res.Created = append(a.res.Created, child.Tag)
		a.e.Data["created"] = a.res.Created
		return a.closeIfEmpty(b, -1)
	case "close":
		return a.setStatus("batches", b.ID, b.Status, "closed")
	case "removed":
		return a.setStatus("batches", b.ID, b.Status, "removed")
	}
	return nil
}

func (a *applier) setStage(b Batch, st string) error {
	if _, err := a.tx.ExecContext(a.ctx, `UPDATE batches SET stage=? WHERE id=? AND farm_id=?`, st, b.ID, a.farmID); err != nil {
		return err
	}
	a.undo("stage", b.Stage)
	a.e.Data["stage"] = st
	return nil
}

func (a *applier) closeIfEmpty(b Batch, delta int) error {
	if err := a.changeCount(b, delta); err != nil {
		return err
	}
	if b.LiveCount+delta == 0 {
		return a.setStatus("batches", b.ID, b.Status, "closed")
	}
	return nil
}

func round1(f float64) float64 { return float64(int64(f*10+0.5)) / 10 }

// ---------- Reading and voiding events ----------

const eventCols = `e.id, e.subject_type, e.subject_id, e.type, e.date, e.data, e.created_by, COALESCE(u.name,''), e.created_at, e.voided_at, e.void_reason,
	COALESCE(a.tag, b.tag, l.code, '')`
const eventFrom = ` FROM events e LEFT JOIN users u ON u.id=e.created_by
	LEFT JOIN animals a ON e.subject_type='animal' AND a.id=e.subject_id
	LEFT JOIN batches b ON e.subject_type='batch' AND b.id=e.subject_id
	LEFT JOIN locations l ON e.subject_type='location' AND l.id=e.subject_id `

func scanEvent(sc interface{ Scan(...any) error }) (Event, error) {
	var e Event
	var data string
	err := sc.Scan(&e.ID, &e.SubjectType, &e.SubjectID, &e.Type, &e.Date, &data, &e.CreatedBy, &e.CreatedByName, &e.CreatedAt, &e.VoidedAt, &e.VoidReason, &e.SubjectTag)
	if err == nil {
		_ = json.Unmarshal([]byte(data), &e.Data)
		if e.Data == nil {
			e.Data = map[string]any{}
		}
	}
	return e, err
}

func (s *Store) getEvent(ctx context.Context, q queryer, farmID, id string) (Event, error) {
	e, err := scanEvent(q.QueryRowContext(ctx, `SELECT `+eventCols+eventFrom+` WHERE e.farm_id=? AND e.id=?`, farmID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return e, ErrNotFound
	}
	return e, err
}

// lastEvent returns the most recent non-voided event of a type on an animal, on or before a date.
func (s *Store) lastEvent(ctx context.Context, q queryer, farmID, animalID, typ, onOrBefore string) (*Event, error) {
	e, err := scanEvent(q.QueryRowContext(ctx, `SELECT `+eventCols+eventFrom+` WHERE e.farm_id=? AND e.subject_type='animal' AND e.subject_id=?
		AND e.type=? AND e.date<=? AND e.voided_at IS NULL ORDER BY e.date DESC, e.created_at DESC LIMIT 1`, farmID, animalID, typ, onOrBefore))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &e, nil
}

// EventFilter narrows ListEvents.
type EventFilter struct {
	SubjectType string
	SubjectID   string
	Types       []string
	From, To    string
	Limit       int
}

// ListEvents returns events newest first.
func (s *Store) ListEvents(ctx context.Context, farmID string, f EventFilter) ([]Event, error) {
	q := `SELECT ` + eventCols + eventFrom + ` WHERE e.farm_id=?`
	args := []any{farmID}
	if f.SubjectType != "" {
		q += ` AND e.subject_type=? AND e.subject_id=?`
		args = append(args, f.SubjectType, f.SubjectID)
	}
	if len(f.Types) > 0 {
		q += ` AND e.type IN (?` + strings.Repeat(",?", len(f.Types)-1) + `)`
		for _, t := range f.Types {
			args = append(args, t)
		}
	}
	if f.From != "" {
		q += ` AND e.date>=?`
		args = append(args, f.From)
	}
	if f.To != "" {
		q += ` AND e.date<=?`
		args = append(args, f.To)
	}
	if f.Limit <= 0 || f.Limit > 2000 {
		f.Limit = 500
	}
	q += fmt.Sprintf(` ORDER BY e.date DESC, e.created_at DESC LIMIT %d`, f.Limit)
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Event{}
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// VoidEvent cancels an event and restores what it changed. Births, splits and promotions that created
// new records can't be voided automatically, because the new animals may already have their own history.
func (s *Store) VoidEvent(ctx context.Context, farmID, userID, id, reason string) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		e, err := s.getEvent(ctx, tx, farmID, id)
		if err != nil {
			return err
		}
		if e.VoidedAt != nil {
			return Invalid("already voided")
		}
		if created, ok := e.Data["created"].([]any); ok && len(created) > 0 {
			return Invalid("this entry created new records (%v); record a correction instead", created)
		}
		if opening, _ := e.Data["opening"].(bool); opening {
			return Invalid("the opening count of a batch can't be voided")
		}
		table := map[string]string{"animal": "animals", "batch": "batches"}[e.SubjectType]
		if u, ok := e.Data["_undo"].(map[string]any); ok && table != "" {
			// Only undo if this is the latest event that touched the same thing, so we don't overwrite newer changes.
			var newer int
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM events WHERE farm_id=? AND subject_type=? AND subject_id=? AND voided_at IS NULL
				AND id<>? AND (date>? OR (date=? AND created_at>?)) AND data LIKE '%"_undo"%'`,
				farmID, e.SubjectType, e.SubjectID, e.ID, e.Date, e.Date, e.CreatedAt).Scan(&newer); err != nil {
				return err
			}
			_, hasStatus := u["status"]
			_, hasLoc := u["location_id"]
			_, hasStage := u["stage"]
			if newer > 0 && (hasStatus || hasLoc || hasStage) {
				return Invalid("newer entries changed this record since; void those first")
			}
			if v, ok := u["status"].(string); ok {
				if _, err := tx.ExecContext(ctx, `UPDATE `+table+` SET status=? WHERE id=? AND farm_id=?`, v, e.SubjectID, farmID); err != nil {
					return err
				}
			}
			if v, ok := u["location_id"].(string); ok {
				var loc any
				if v != "" {
					loc = v
				}
				if _, err := tx.ExecContext(ctx, `UPDATE `+table+` SET location_id=? WHERE id=? AND farm_id=?`, loc, e.SubjectID, farmID); err != nil {
					return err
				}
			}
			if v, ok := u["stage"].(string); ok {
				if _, err := tx.ExecContext(ctx, `UPDATE batches SET stage=? WHERE id=? AND farm_id=?`, v, e.SubjectID, farmID); err != nil {
					return err
				}
			}
			if d, ok := u["count_delta"].(float64); ok {
				res, err := tx.ExecContext(ctx, `UPDATE batches SET live_count=live_count-? WHERE id=? AND farm_id=? AND live_count-?>=0`, int(d), e.SubjectID, farmID, int(d))
				if err != nil {
					return err
				}
				if n, _ := res.RowsAffected(); n == 0 {
					return Invalid("voiding this would make the count negative")
				}
			}
			if m, ok := u["money_id"].(string); ok {
				if _, err := tx.ExecContext(ctx, `UPDATE money_entries SET voided_at=?, void_reason=? WHERE id=? AND farm_id=?`, s.stamp(), "event voided", m, farmID); err != nil {
					return err
				}
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE events SET voided_at=?, void_reason=? WHERE id=? AND farm_id=?`, s.stamp(), reason, id, farmID); err != nil {
			return err
		}
		return s.Audit(ctx, tx, farmID, userID, "event.void", e.SubjectType, e.SubjectID, id+" "+reason)
	})
}
