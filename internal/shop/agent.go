package shop

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/madhuneash/farm-manager/internal/farm"
)

// The order agent follows every order from the cart to after delivery. It works by fixed rules, not by a model:
// it frees held stock, sends emails and refunds, takes sold stock off the farm's records and says what is stuck.

const (
	mailTries  = 8
	mailOld    = 3 * 24 * time.Hour // an email this late would only confuse
	unpaidFor  = 24 * time.Hour
	followUp   = 2 * 24 * time.Hour
	pickupLate = 3 * 24 * time.Hour
	onTheRoad  = 3 * 24 * time.Hour
)

// Alert is something about the shop that needs a person.
type Alert struct {
	Key       string `json:"key"`
	OrderID   string `json:"order_id"`
	ListingID string `json:"listing_id"`
	Level     string `json:"level"`
	Title     string `json:"title"`
	Detail    string `json:"detail"`
	FirstMS   int64  `json:"first_ms"`
}

// Run is the agent's loop: every 15 seconds until ctx ends.
func (s *Service) Run(ctx context.Context) {
	go s.learnFoods(ctx)
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	for {
		if err := s.Tick(ctx); err != nil && ctx.Err() == nil {
			s.Log.Error("shop agent", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Tick is one round of work. A job that fails is logged and tried again next time; the others still run.
func (s *Service) Tick(ctx context.Context) error {
	if s.Locked() {
		return nil // nothing can be read or written until the recovery key is entered
	}
	var farms []string
	if err := each(ctx, s.DB, func(scan func(...any) error) error {
		var id string
		err := scan(&id)
		farms = append(farms, id)
		return err
	}, `SELECT farm_id FROM shop_settings`); err != nil {
		return err
	}
	for _, id := range farms {
		sh, err := s.Load(ctx, id)
		if err != nil {
			return err
		}
		try := func(what string, err error) {
			if err != nil && ctx.Err() == nil {
				s.Log.Error("shop agent", "job", what, "farm", id, "err", err)
			}
		}
		_, err = s.Sweep(ctx, id)
		try("free held stock", err)
		// Stock logged on the farm brings things back too, not only the shop's own changes.
		var waiting int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM shop_waitlist w JOIN shop_listings l ON l.id=w.listing_id WHERE l.farm_id=? AND w.notified_ms IS NULL`, id).Scan(&waiting); err != nil {
			return err
		}
		if waiting > 0 {
			try("tell people waiting", s.tx(ctx, id, func(tx *sql.Tx) error { return s.tellWaiting(ctx, tx, id) }))
		}
		try("drop unpaid orders", s.dropUnpaid(ctx, id))
		try("refunds", s.SendRefunds(ctx, id))
		try("take sold stock off the records", s.ApplySales(ctx, sh))
		try("follow up", s.followUps(ctx, sh))
		try("look for problems", s.look(ctx, sh))
		try("archive", s.archive(ctx, id))
	}
	return s.sendMail(ctx)
}

// dropUnpaid closes orders nobody paid for. Money that arrives even later is refunded.
func (s *Service) dropUnpaid(ctx context.Context, farmID string) error {
	list, err := s.orders(ctx, s.DB, false, `o.farm_id=? AND o.status='awaiting_payment' AND o.created_ms<?`, farmID, s.ms()-unpaidFor.Milliseconds())
	if err != nil {
		return err
	}
	for _, o := range list {
		if err := s.tx(ctx, farmID, func(tx *sql.Tx) error { return s.setStatus(ctx, tx, o, "agent", "cancelled", "Never paid") }); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) followUps(ctx context.Context, sh Shop) error {
	list, err := s.orders(ctx, s.DB, false, `o.farm_id=? AND o.status='delivered' AND o.status_ms<? AND o.customer_id IN (SELECT id FROM shop_customers WHERE deleted_ms IS NULL) AND NOT EXISTS (SELECT 1 FROM shop_order_events e WHERE e.order_id=o.id AND e.kind='email' AND e.note LIKE 'Follow-up%') LIMIT 20`, sh.FarmID, s.ms()-followUp.Milliseconds())
	if err != nil {
		return err
	}
	for _, o := range list {
		if err := s.Farms.Tx(ctx, func(tx *sql.Tx) error {
			body := "Hello " + o.Name + ",\n\nWe hope everything in order " + o.Number + " arrived well. If something isn't right, please tell us"
			if sh.Settings.Phone != "" {
				body += " on " + sh.Settings.Phone
			}
			body += ".\n\nSee where it came from: " + s.BaseURL + "/trace/" + o.TraceCode + "\n\n" + sh.Name
			if err := s.email(ctx, tx, sh.FarmID, o.CustomerID, o.ID, o.Email, "How was order "+o.Number+"?", body, false); err != nil {
				return err
			}
			return s.event(ctx, tx, o.ID, "agent", "email", "", "Follow-up email queued")
		}); err != nil {
			return err
		}
	}
	return nil
}

// look finds what is stuck or doesn't add up, and keeps one alert for each until it is put right.
func (s *Service) look(ctx context.Context, sh Shop) error {
	today, now := s.Farms.Today(sh.FarmID), s.ms()
	var found []Alert
	list, err := s.orders(ctx, s.DB, false, `o.farm_id=? AND o.status IN ('paid','preparing','packed','out_for_delivery')`, sh.FarmID)
	if err != nil {
		return err
	}
	for _, o := range list {
		if err := s.mayLeave(ctx, s.DB, o); errors.Is(err, farm.ErrInvalid) && !strings.Contains(err.Error(), "8 weeks") {
			found = append(found, Alert{Key: "unfit-" + o.ID, OrderID: o.ID, Level: "alert", Title: "Website order " + o.Number + " can't be handed over", Detail: upperFirst(strings.TrimPrefix(err.Error(), farm.ErrInvalid.Error()+": ")) + "."})
		} else if err != nil && !errors.Is(err, farm.ErrInvalid) {
			return err
		}
		later := o.SlotOn > today
		for _, i := range o.Items {
			later = later || i.PreorderOn > today
		}
		if later {
			continue
		}
		waited := time.Duration(now-o.StatusMS) * time.Millisecond
		add := func(what, detail string) {
			found = append(found, Alert{Key: "order-" + o.Status + "-" + o.ID, OrderID: o.ID, Level: "warn", Title: "Website order " + o.Number + " " + what, Detail: detail})
		}
		if a, ok := sendAlert(o, now); ok { // says all that the slower warnings below would
			found = append(found, a)
			continue
		}
		slotGone := o.SlotOn != "" && o.SlotOn < today
		hours := fmt.Sprintf("It has waited %.0f hours.", waited.Hours())
		switch o.Status {
		case "paid", "preparing":
			if slotGone || waited > time.Duration(sh.Settings.PackHours)*time.Hour {
				add("is paid but not packed", hours)
			}
		case "packed":
			if o.Mode == "pickup" && (slotGone || o.SlotOn == "" && waited > pickupLate) {
				add("wasn't collected", "Call the customer: their number is in the order.")
			} else if o.Mode == "delivery" && (slotGone || waited > time.Duration(sh.Settings.DispatchHours)*time.Hour) {
				add("is packed but hasn't left", hours)
			}
		case "out_for_delivery":
			if waited > onTheRoad {
				add("has been out for delivery for days", "Check with the courier, then mark it delivered.")
			}
		}
	}
	ps, err := s.pools(ctx, s.DB, sh.FarmID)
	if err != nil {
		return err
	}
	err = each(ctx, s.DB, func(scan func(...any) error) error {
		var id, title, pool string
		if err := scan(&id, &title, &pool); err != nil {
			return err
		}
		p := ps[pool]
		if p == nil {
			return nil
		}
		a := Alert{Key: "stock-" + pool, ListingID: id, Level: "alert"}
		switch {
		case p.Held > p.OnHand:
			a.Title, a.Detail = title+" is in customers' carts, but the farm no longer has it", "It can't be paid for unless the stock comes back."
		case p.Why == "More were sold on the website than the farm's records still have" || p.Why == "More was sold on the website than the farm has logged":
			a.Title, a.Detail = title+": the stock doesn't add up", p.Why+". Check the count on the farm's own page."
		case p.Expired:
			a.Key, a.Level = "expired-"+pool, "warn"
			a.Title, a.Detail = title+" expired and is off the website", "It comes back by itself when you log fresh."
		case p.Limit != nil && *p.Limit > p.OnFarm && p.OnFarm > 0:
			a.Key, a.Level = "fewer-"+pool, "warn"
			a.Title, a.Detail = title+": fewer on the farm than you put on sale", "Your records have "+strings.TrimSuffix(amount(p.OnFarm, p.Unit), " ×")+", so only that is sold."
		case p.Soon > 0 && p.OnHand > 0:
			a.Key, a.Level = "soon-"+pool, "warn"
			a.Title, a.Detail = "Sell soon: "+title, strings.TrimSuffix(amount(p.Soon, p.Unit), " ×")+" should be sold by "+niceDate(addDays(today, soonDays(p.ShelfDays)))+"."
		default:
			return nil
		}
		found = append(found, a)
		return nil
	}, `SELECT MIN(l.id),MIN(l.title),x.pool_id FROM shop_listings l JOIN shop_listing_parts x ON x.listing_id=l.id WHERE l.farm_id=? AND l.status<>'removed' GROUP BY x.pool_id`, sh.FarmID)
	if err != nil {
		return err
	}
	more := func(prefix, level, query string, args ...any) error {
		return each(ctx, s.DB, func(scan func(...any) error) error {
			a := Alert{Level: level}
			if err := scan(&a.Key, &a.OrderID, &a.Title, &a.Detail); err != nil {
				return err
			}
			a.Key = prefix + a.Key
			found = append(found, a)
			return nil
		}, query, args...)
	}
	if err := more("sale-", "alert", `SELECT x.id,o.id,'Order '||o.number||' was handed over, but the farm''s record could not be updated',x.apply_error FROM shop_sales x JOIN shop_order_items i ON i.id=x.order_item_id JOIN shop_orders o ON o.id=i.order_id WHERE o.farm_id=? AND o.status='delivered' AND x.applied=0 AND x.returned=0 AND x.apply_error<>''`, sh.FarmID); err != nil {
		return err
	}
	if err := more("refund-", "alert", `SELECT r.id,o.id,'The refund for order '||o.number||' is not going through',r.error FROM shop_refunds r JOIN shop_orders o ON o.id=r.order_id WHERE o.farm_id=? AND r.status='due' AND r.tries>=3`, sh.FarmID); err != nil {
		return err
	}
	if err := more("mail-", "warn", `SELECT id,order_id,'An email to a customer could not be sent',subject||': '||error FROM shop_emails WHERE farm_id=? AND status='failed' AND created_ms>?`, sh.FarmID, now-7*24*3600*1000); err != nil {
		return err
	}
	return s.keepAlerts(ctx, sh.FarmID, found)
}

func (s *Service) keepAlerts(ctx context.Context, farmID string, found []Alert) error {
	open, err := s.Alerts(ctx, farmID)
	if err != nil {
		return err
	}
	was := map[string]Alert{}
	for _, a := range open {
		was[a.Key] = a
	}
	same := len(open) == len(found)
	for _, a := range found {
		w, ok := was[a.Key]
		same = same && ok && w.Title == a.Title && w.Detail == a.Detail
	}
	if same {
		return nil
	}
	return s.Farms.Tx(ctx, func(tx *sql.Tx) error {
		for _, a := range found {
			if _, ok := was[a.Key]; !ok && a.OrderID != "" {
				if err := s.event(ctx, tx, a.OrderID, "agent", "alert", "", a.Title); err != nil {
					return err
				}
			}
			delete(was, a.Key)
			if _, err := tx.ExecContext(ctx, `INSERT INTO shop_alerts(key,farm_id,order_id,listing_id,level,title,detail,first_ms) VALUES (?,?,?,?,?,?,?,?)
				ON CONFLICT(farm_id,key) DO UPDATE SET title=excluded.title, detail=excluded.detail, level=excluded.level, first_ms=CASE WHEN resolved_ms IS NULL THEN first_ms ELSE excluded.first_ms END, resolved_ms=NULL`,
				a.Key, farmID, a.OrderID, a.ListingID, a.Level, a.Title, a.Detail, s.ms()); err != nil {
				return err
			}
		}
		for key := range was {
			if _, err := tx.ExecContext(ctx, `UPDATE shop_alerts SET resolved_ms=? WHERE farm_id=? AND key=?`, s.ms(), farmID, key); err != nil {
				return err
			}
		}
		return nil
	})
}

// Alerts are the open ones.
func (s *Service) Alerts(ctx context.Context, farmID string) ([]Alert, error) {
	out := []Alert{}
	return out, each(ctx, s.DB, func(scan func(...any) error) error {
		var a Alert
		err := scan(&a.Key, &a.OrderID, &a.ListingID, &a.Level, &a.Title, &a.Detail, &a.FirstMS)
		out = append(out, a)
		return err
	}, `SELECT key,order_id,listing_id,level,title,detail,first_ms FROM shop_alerts WHERE farm_id=? AND resolved_ms IS NULL ORDER BY level,first_ms`, farmID)
}

// sendMail sends what is in the outbox. Without a mail server it stays there, for Farm Manager to show.
func (s *Service) sendMail(ctx context.Context) error {
	if s.Mail == nil {
		return nil
	}
	type row struct {
		id, farm, order, customer string
		invoice                   bool
		tries                     int
		created                   int64
		m                         Message
	}
	var list []row
	if err := each(ctx, s.DB, func(scan func(...any) error) error {
		var x row
		err := scan(&x.id, &x.farm, &x.order, &x.customer, &x.m.To, &x.m.Subject, &x.m.Body, &x.invoice, &x.tries, &x.created)
		list = append(list, x)
		return err
	}, `SELECT id,farm_id,order_id,customer_id,recipient,subject,body,invoice,tries,created_ms FROM shop_emails WHERE status='queued' AND next_ms<=? ORDER BY created_ms LIMIT 20`, s.ms()); err != nil {
		return err
	}
	ks := s.keyring(s.DB)
	for _, x := range list {
		k, err := ks.of(ctx, mailOwner(x.farm, x.customer))
		if err == nil {
			err = openAll(k, "shop_emails", x.id, "recipient", &x.m.To, "body", &x.m.Body)
		}
		if err == nil {
			err = s.sendOne(ctx, x.farm, x.order, x.invoice, x.created, &x.m)
		}
		if err == nil {
			if _, err := s.DB.ExecContext(ctx, `UPDATE shop_emails SET status='sent', error='' WHERE id=?`, x.id); err != nil {
				return err
			}
			if x.order != "" {
				if err := s.event(ctx, s.DB, x.order, "agent", "email", "", "Emailed: "+x.m.Subject); err != nil {
					return err
				}
			}
			continue
		}
		status := "queued"
		if x.tries+1 >= mailTries || err == errTooOld {
			status = "failed"
		}
		wait := min(time.Minute<<min(x.tries, 10), 6*time.Hour)
		if _, err := s.DB.ExecContext(ctx, `UPDATE shop_emails SET status=?, tries=tries+1, next_ms=?, error=? WHERE id=?`, status, s.ms()+wait.Milliseconds(), clip(noAddress(err.Error(), x.m.To), 300), x.id); err != nil {
			return err
		}
	}
	return nil
}

var errTooOld = fmt.Errorf("not sent: it was already days old when email was set up or working again")

func (s *Service) sendOne(ctx context.Context, farmID, orderID string, withInvoice bool, created int64, m *Message) error {
	if s.ms()-created > mailOld.Milliseconds() {
		return errTooOld
	}
	if withInvoice {
		sh, err := s.Load(ctx, farmID)
		if err != nil {
			return err
		}
		o, err := s.FarmOrder(ctx, farmID, orderID)
		if err != nil {
			return err
		}
		if m.File, err = s.InvoicePDF(ctx, sh, o, ""); err != nil {
			return err
		}
		m.FileName = o.Invoice + ".pdf"
	}
	return s.Mail.Send(ctx, *m)
}

// Entry is one line of the agent's log.
type Entry struct {
	Event
	OrderID string `json:"order_id"`
	Number  string `json:"number"`
}

// Email is one message of the outbox.
type Email struct {
	To        string `json:"to"`
	Subject   string `json:"subject"`
	Body      string `json:"body"`
	Status    string `json:"status"`
	Error     string `json:"error"`
	CreatedMS int64  `json:"created_ms"`
}

// AgentLog is what happened lately on all orders, and the latest emails.
func (s *Service) AgentLog(ctx context.Context, farmID string) ([]Entry, []Email, error) {
	log, mails := []Entry{}, []Email{}
	err := each(ctx, s.DB, func(scan func(...any) error) error {
		var e Entry
		err := scan(&e.AtMS, &e.Actor, &e.Kind, &e.Status, &e.Note, &e.OrderID, &e.Number)
		log = append(log, e)
		return err
	}, `SELECT e.at_ms,e.actor,e.kind,e.status,e.note,o.id,o.number FROM shop_order_events e JOIN shop_orders o ON o.id=e.order_id WHERE o.farm_id=? ORDER BY e.id DESC LIMIT 200`, farmID)
	if err != nil {
		return nil, nil, err
	}
	// A password link would open the customer's account, so staff don't see it.
	var ids, owners []string
	err = each(ctx, s.DB, func(scan func(...any) error) error {
		var m Email
		var id, owner string
		err := scan(&id, &owner, &m.To, &m.Subject, &m.Body, &m.Status, &m.Error, &m.CreatedMS)
		mails, ids, owners = append(mails, m), append(ids, id), append(owners, mailOwner(farmID, owner))
		return err
	}, `SELECT id,customer_id,recipient,subject,body,status,error,created_ms FROM shop_emails WHERE farm_id=? ORDER BY created_ms DESC, rowid DESC LIMIT 100`, farmID)
	if err != nil {
		return nil, nil, err
	}
	ks := s.keyring(s.DB)
	for i := range mails {
		k, err := ks.of(ctx, owners[i])
		if err == nil {
			err = openAll(k, "shop_emails", ids[i], "recipient", &mails[i].To, "body", &mails[i].Body)
		}
		if err != nil {
			return nil, nil, err
		}
		if strings.Contains(mails[i].Body, "/reset?t=") {
			mails[i].Body = "(a private link)"
		}
	}
	return log, mails, nil
}
