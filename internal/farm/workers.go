package farm

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

// Worker is a person paid by the day or the month, with what is owed.
type Worker struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Phone     string `json:"phone"`
	Pay       string `json:"pay"` // day | month
	RateMinor int64  `json:"rate_minor"`
	StartedOn string `json:"started_on"`
	LeftOn    string `json:"left_on"`
	Notes     string `json:"notes"`

	MonthDays   float64         `json:"month_days"`   // worked in the month shown
	MonthEarned int64           `json:"month_earned"` // earned in it
	MonthPaid   int64           `json:"month_paid"`
	Owed        int64           `json:"owed"` // earned less paid, since they started; below 0 is an advance
	Days        []WorkDay       `json:"days"` // of the month shown
	Payments    []WorkerPayment `json:"payments"`
}

// WorkDay is one marked day.
type WorkDay struct {
	WorkerID   string  `json:"worker_id"`
	Date       string  `json:"date"`
	Part       float64 `json:"part"` // 1, 0.5 or 0
	ExtraMinor int64   `json:"extra_minor"`
	RateMinor  int64   `json:"rate_minor"`
	Note       string  `json:"note"`
}

// monthlyPay adds a monthly worker's days that nobody marked: they earn every day, less those marked absent. It counts
// from the day they were added to the app, or up to a month before it, as older months were settled on paper.
func monthlyPay(w *Worker, marked map[string]bool, created, today, month string) {
	if w.Pay != "month" {
		return
	}
	from, to := w.StartedOn, today
	if first := addDays(created, -31); from < first {
		from = created[:7] + "-01"
	}
	if w.LeftOn != "" && w.LeftOn < to {
		to = w.LeftOn
	}
	for m := from[:7]; m <= to[:7]; m = addDays(m+"-28", 7)[:7] {
		n := monthLength(m + "-01")
		free := 0
		for d := 1; d <= n; d++ {
			if day := fmt.Sprintf("%s-%02d", m, d); day >= from && day <= to && !marked[w.ID+day] {
				free++
			}
		}
		earned := int64(math.Round(float64(w.RateMinor) * float64(free) / float64(n)))
		w.Owed += earned
		if m == month {
			w.MonthDays += float64(free)
			w.MonthEarned += earned
		}
	}
}

// WorkerPayment is money given to a worker.
type WorkerPayment struct {
	ID          string `json:"id"`
	WorkerID    string `json:"worker_id"`
	Date        string `json:"date"`
	AmountMinor int64  `json:"amount_minor"`
	Note        string `json:"note"`
}

func cleanPhone(p string) (string, error) {
	p = strings.TrimSpace(p)
	digits := 0
	for _, r := range p {
		switch {
		case r >= '0' && r <= '9':
			digits++
		case strings.ContainsRune("+-() ", r):
		default:
			return p, Invalid("the phone number can only have digits, spaces and + - ( )")
		}
	}
	if digits > 15 {
		return p, Invalid("the phone number is too long")
	}
	return p, nil
}

func (s *Store) checkWorker(farmID string, w *Worker) error {
	var err error
	if w.Name = strings.TrimSpace(w.Name); w.Name == "" || len([]rune(w.Name)) > 80 {
		return Invalid("enter the worker's name")
	}
	if w.Phone, err = cleanPhone(w.Phone); err != nil {
		return err
	}
	if w.Pay != "month" {
		w.Pay = "day"
	}
	if w.RateMinor < 0 || w.RateMinor > 1e12 {
		return Invalid("enter the pay as an amount")
	}
	if w.StartedOn == "" {
		w.StartedOn = s.today(farmID)
	}
	for _, d := range []string{w.StartedOn, w.LeftOn} {
		if d != "" {
			if _, err := ParseDate(d); err != nil {
				return err
			}
		}
	}
	if w.LeftOn != "" && w.LeftOn < w.StartedOn {
		return Invalid("the last day can't be before the first")
	}
	w.Notes = clipRunes(strings.TrimSpace(w.Notes), 500)
	return nil
}

// SaveWorker adds a worker, or changes one when w.ID is set. A changed rate counts from today: days already marked keep theirs.
func (s *Store) SaveWorker(ctx context.Context, farmID, userID string, w Worker) (Worker, error) {
	if err := s.checkWorker(farmID, &w); err != nil {
		return w, err
	}
	what := "worker.update"
	if w.ID == "" {
		if err := alreadyThere(ctx, s.DB, `SELECT COUNT(*) FROM workers WHERE farm_id=? AND lower(trim(name))=lower(?) AND left_on=''`,
			"There is already a worker called %s. Add another?", w.Name, farmID, w.Name); err != nil {
			return w, err
		}
		w.ID, what = NewID(), "worker.add"
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO workers(id,farm_id,name,phone,pay,rate_minor,started_on,left_on,notes,created_by,created_at) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
			w.ID, farmID, w.Name, w.Phone, w.Pay, w.RateMinor, w.StartedOn, w.LeftOn, w.Notes, userID, s.stamp()); err != nil {
			return w, err
		}
	} else {
		res, err := s.DB.ExecContext(ctx, `UPDATE workers SET name=?, phone=?, pay=?, rate_minor=?, started_on=?, left_on=?, notes=? WHERE id=? AND farm_id=?`,
			w.Name, w.Phone, w.Pay, w.RateMinor, w.StartedOn, w.LeftOn, w.Notes, w.ID, farmID)
		if err != nil {
			return w, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return w, ErrNotFound
		}
	}
	return w, s.Audit(ctx, s.DB, farmID, userID, what, "worker", w.ID, w.Name)
}

func (s *Store) worker(ctx context.Context, q queryer, farmID, id string) (Worker, error) {
	var w Worker
	err := q.QueryRowContext(ctx, `SELECT id,name,phone,pay,rate_minor,started_on,left_on,notes FROM workers WHERE id=? AND farm_id=?`, id, farmID).
		Scan(&w.ID, &w.Name, &w.Phone, &w.Pay, &w.RateMinor, &w.StartedOn, &w.LeftOn, &w.Notes)
	if errors.Is(err, sql.ErrNoRows) {
		return w, ErrNotFound
	}
	return w, err
}

// MarkWork marks a day for several workers at once: 1 for a full day, 0.5 for half, 0 for absent, below 0 to clear it.
func (s *Store) MarkWork(ctx context.Context, farmID, userID string, days []WorkDay) error {
	if len(days) == 0 || len(days) > 200 {
		return Invalid("choose the workers and the day")
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		for _, d := range days {
			if _, err := ParseDate(d.Date); err != nil {
				return err
			}
			if d.Date > addDays(s.today(farmID), 1) {
				return Invalid("the date can't be in the future")
			}
			w, err := s.worker(ctx, tx, farmID, d.WorkerID)
			if err != nil {
				return err
			}
			id := d.WorkerID + ":" + d.Date
			if d.Part < 0 {
				if _, err := tx.ExecContext(ctx, `DELETE FROM work_days WHERE id=? AND farm_id=?`, id, farmID); err != nil {
					return err
				}
				continue
			}
			if d.Part != 0 && d.Part != 0.5 && d.Part != 1 {
				return Invalid("mark a full day, half a day or absent")
			}
			if d.ExtraMinor < 0 {
				return Invalid("extra pay can't be below zero")
			}
			if d.Date < w.StartedOn {
				return Invalid("%s started on %s", w.Name, shortDate(w.StartedOn))
			}
			if w.LeftOn != "" && d.Date > w.LeftOn {
				return Invalid("%s left on %s", w.Name, shortDate(w.LeftOn))
			}
			rate := w.RateMinor
			if w.Pay == "month" { // a day of the month's pay, taken off when absent
				rate = int64(math.Round(float64(w.RateMinor) / float64(monthLength(d.Date))))
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO work_days(id,farm_id,worker_id,date,part,extra_minor,rate_minor,note,created_by,created_at) VALUES (?,?,?,?,?,?,?,?,?,?)
				ON CONFLICT(id) DO UPDATE SET part=excluded.part, extra_minor=excluded.extra_minor, note=excluded.note`,
				id, farmID, d.WorkerID, d.Date, d.Part, d.ExtraMinor, rate, clipRunes(strings.TrimSpace(d.Note), 200), userID, s.stamp()); err != nil {
				return err
			}
		}
		return s.Audit(ctx, tx, farmID, userID, "worker.days", "farm", farmID, days[0].Date)
	})
}

func monthLength(day string) int {
	t, err := time.Parse(dateLayout, day)
	if err != nil {
		return 30
	}
	return time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// PayWorker records money given to a worker, and the same amount as a labour cost.
func (s *Store) PayWorker(ctx context.Context, farmID, userID, currency string, p WorkerPayment) (WorkerPayment, error) {
	w, err := s.worker(ctx, s.DB, farmID, p.WorkerID)
	if err != nil {
		return p, err
	}
	if p.AmountMinor <= 0 {
		return p, Invalid("enter the amount paid")
	}
	if p.Date == "" {
		p.Date = s.today(farmID)
	}
	p.Note = clipRunes(strings.TrimSpace(p.Note), 200)
	if p.ID == "" {
		p.ID = NewID()
	} else {
		var n int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM worker_payments WHERE id=?`, p.ID).Scan(&n); err != nil || n > 0 {
			return p, err // sent twice
		}
	}
	if list, err := s.Workers(ctx, farmID, ""); err != nil {
		return p, err
	} else {
		for _, o := range list {
			if o.ID != w.ID || p.AmountMinor <= o.Owed {
				continue
			}
			q := fmt.Sprintf("%s is owed %s. Pay %s, the rest as an advance?", w.Name, FormatMoney(max(o.Owed, 0), currency), FormatMoney(p.AmountMinor, currency))
			if err := ask(ctx, "%s", q); err != nil {
				return p, err
			}
		}
	}
	return p, s.withTx(ctx, func(tx *sql.Tx) error {
		m, err := s.insertMoney(ctx, tx, farmID, userID, MoneyEntry{Kind: "running", Category: "labour", AmountMinor: p.AmountMinor, Currency: currency, Date: p.Date, Description: "Wages: " + w.Name})
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO worker_payments(id,farm_id,worker_id,date,amount_minor,note,money_entry_id,created_by,created_at) VALUES (?,?,?,?,?,?,?,?,?)`,
			p.ID, farmID, p.WorkerID, p.Date, p.AmountMinor, p.Note, m.ID, userID, s.stamp()); err != nil {
			return err
		}
		return s.Audit(ctx, tx, farmID, userID, "worker.pay", "worker", p.WorkerID, p.ID)
	})
}

// voidPayment takes back a payment entered by mistake, with its money entry.
func (s *Store) voidPayment(ctx context.Context, table, what, farmID, userID, id string) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		var money string
		err := tx.QueryRowContext(ctx, `SELECT money_entry_id FROM `+table+` WHERE id=? AND farm_id=? AND voided_at IS NULL`, id, farmID).Scan(&money)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE `+table+` SET voided_at=? WHERE id=?`, s.stamp(), id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE money_entries SET voided_at=?, void_reason='payment removed' WHERE id=? AND farm_id=? AND voided_at IS NULL`, s.stamp(), money, farmID); err != nil {
			return err
		}
		return s.Audit(ctx, tx, farmID, userID, what, "payment", id, "")
	})
}

// VoidWorkerPayment takes back a payment to a worker.
func (s *Store) VoidWorkerPayment(ctx context.Context, farmID, userID, id string) error {
	return s.voidPayment(ctx, "worker_payments", "worker.unpay", farmID, userID, id)
}

// Workers lists the farm's workers with their days and pay in one month (YYYY-MM, "" for this one) and what is owed in all.
func (s *Store) Workers(ctx context.Context, farmID, month string) ([]Worker, error) {
	if month == "" {
		month = s.today(farmID)[:7]
	}
	if _, err := ParseDate(month + "-01"); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id,name,phone,pay,rate_minor,started_on,left_on,notes,created_at FROM workers WHERE farm_id=? ORDER BY left_on<>'', name COLLATE NOCASE`, farmID)
	if err != nil {
		return nil, err
	}
	out, at, since, marked := []Worker{}, map[string]int{}, []string{}, map[string]bool{}
	for rows.Next() {
		w := Worker{Days: []WorkDay{}, Payments: []WorkerPayment{}}
		var created string
		if err := rows.Scan(&w.ID, &w.Name, &w.Phone, &w.Pay, &w.RateMinor, &w.StartedOn, &w.LeftOn, &w.Notes, &created); err != nil {
			rows.Close()
			return nil, err
		}
		if _, err := ParseDate(created[:min(10, len(created))]); err != nil {
			created = w.StartedOn
		}
		since = append(since, created[:10])
		at[w.ID] = len(out)
		out = append(out, w)
	}
	rows.Close()
	days, err := s.DB.QueryContext(ctx, `SELECT worker_id,date,part,extra_minor,rate_minor,note FROM work_days WHERE farm_id=? ORDER BY date`, farmID)
	if err != nil {
		return nil, err
	}
	for days.Next() {
		var d WorkDay
		if err := days.Scan(&d.WorkerID, &d.Date, &d.Part, &d.ExtraMinor, &d.RateMinor, &d.Note); err != nil {
			days.Close()
			return nil, err
		}
		i, ok := at[d.WorkerID]
		if !ok {
			continue
		}
		marked[d.WorkerID+d.Date] = true
		earned := int64(math.Round(float64(d.RateMinor)*d.Part)) + d.ExtraMinor
		out[i].Owed += earned
		if d.Date[:7] == month {
			out[i].MonthDays += d.Part
			out[i].MonthEarned += earned
			out[i].Days = append(out[i].Days, d)
		}
	}
	days.Close()
	for i := range out {
		monthlyPay(&out[i], marked, since[i], s.today(farmID), month)
	}
	pays, err := s.DB.QueryContext(ctx, `SELECT id,worker_id,date,amount_minor,note FROM worker_payments WHERE farm_id=? AND voided_at IS NULL ORDER BY date DESC, created_at DESC`, farmID)
	if err != nil {
		return nil, err
	}
	defer pays.Close()
	for pays.Next() {
		var p WorkerPayment
		if err := pays.Scan(&p.ID, &p.WorkerID, &p.Date, &p.AmountMinor, &p.Note); err != nil {
			return nil, err
		}
		if i, ok := at[p.WorkerID]; ok {
			out[i].Owed -= p.AmountMinor
			if p.Date[:7] == month {
				out[i].MonthPaid += p.AmountMinor
				out[i].Payments = append(out[i].Payments, p)
			}
		}
	}
	return out, pays.Err()
}
