package shop

import (
	"context"
	"database/sql"
	"net/url"
	"strings"

	"github.com/madhuneash/farm-manager/internal/farm"
)

// couriers are the companies whose own tracking page a customer can open. {n} takes the number where the page allows it;
// on the others the customer types it in. The names are the ones the farm's drop-down offers (catalog/picks.json).
var couriers = map[string]string{
	"india post":                "https://www.indiapost.gov.in/",
	"dtdc":                      "https://www.dtdc.com/track-your-shipment/",
	"delhivery":                 "https://www.delhivery.com/track-v2/package/{n}",
	"blue dart":                 "https://www.bluedart.com/tracking",
	"st courier":                "https://stcourier.com/track/shipment",
	"the professional couriers": "https://www.tpcindia.com/",
	"ekart":                     "https://ekartlogistics.com/shipmenttrack/{n}",
	"xpressbees":                "https://www.xpressbees.com/shipment/tracking",
	"trackon":                   "https://trackon.in/courier-tracking",
	"royal mail":                "https://www.royalmail.com/track-your-item",
	"parcelforce":               "https://www.parcelforce.com/track-trace",
	"evri":                      "https://www.evri.com/track-a-parcel",
	"dpd":                       "https://track.dpd.co.uk/",
	"inpost":                    "https://inpost.co.uk/tracking",
	"ups":                       "https://www.ups.com/track",
}

func trackURL(courier, number string) string {
	link := couriers[strings.ToLower(strings.TrimSpace(courier))]
	if link == "" || number == "" {
		return ""
	}
	return strings.ReplaceAll(link, "{n}", url.PathEscape(number))
}

// Shipment is how an order was sent. All of it is optional.
type Shipment struct {
	Courier  string `json:"courier"`
	Tracking string `json:"tracking"`
	BillNo   string `json:"bill_no"` // the courier's bill, or the farm's own
}

func (p *Shipment) clean() {
	p.Courier, p.Tracking, p.BillNo = clip(p.Courier, 80), clip(p.Tracking, 80), clip(p.BillNo, 80)
}

// text says how an order was sent, a line for each thing known.
func (o *Order) shipText() string {
	out := ""
	for _, l := range [][2]string{{"Sent with", o.Courier}, {"Tracking number", o.Tracking}, {"Bill number", o.BillNo}, {"Track it", o.TrackURL}} {
		if l[1] != "" {
			out += l[0] + ": " + l[1] + "\n"
		}
	}
	return out
}

func (s *Service) saveShipment(ctx context.Context, tx *sql.Tx, o *Order, p Shipment) error {
	o.Courier, o.Tracking, o.BillNo, o.TrackURL = p.Courier, p.Tracking, p.BillNo, trackURL(p.Courier, p.Tracking)
	_, err := tx.ExecContext(ctx, `UPDATE shop_orders SET courier=?, tracking=?, bill_no=? WHERE id=?`, p.Courier, p.Tracking, p.BillNo, o.ID)
	return err
}

// SetShipment adds or corrects how an order was sent, at any time after it was paid, and tells the customer.
func (s *Service) SetShipment(ctx context.Context, sh Shop, userID, userName, id string, p Shipment) (*Order, error) {
	p.clean()
	err := s.tx(ctx, sh.FarmID, func(tx *sql.Tx) error {
		o, err := s.order(ctx, tx, id)
		if err != nil {
			return err
		}
		if o.FarmID != sh.FarmID {
			return farm.ErrNotFound
		}
		if o.Mode != "delivery" {
			return farm.Invalid("the customer collects this order, so nothing is sent")
		}
		if o.Paid == 0 || o.Status == "cancelled" || o.Status == "refunded" {
			return farm.Invalid("this order isn't being sent")
		}
		if p == (Shipment{o.Courier, o.Tracking, o.BillNo}) {
			return nil
		}
		if err := s.saveShipment(ctx, tx, o, p); err != nil {
			return err
		}
		said := strings.TrimSpace(strings.ReplaceAll(o.shipText(), "\n", ". "))
		if said == "" {
			said = "Shipping details removed"
		}
		if err := s.event(ctx, tx, id, userName, "note", "", said); err != nil {
			return err
		}
		if text := o.shipText(); text != "" {
			body := "Hello " + o.Name + ",\n\nHere is how your order was sent.\n\n" + text + "\nFollow your order: " + s.BaseURL + "/order/" + o.ID + "\n\n" + sh.Name
			if err := s.email(ctx, tx, o.FarmID, o.CustomerID, o.ID, o.Email, "Order "+o.Number+": shipping details", body, false); err != nil {
				return err
			}
		}
		return s.Farms.Audit(ctx, tx, sh.FarmID, userID, "shop.order.shipping", "shop_order", id, o.Number+": "+said)
	})
	if err != nil {
		return nil, err
	}
	return s.order(ctx, s.DB, id)
}

// sendTo is who receives an order and where, a line for each part.
func (o *Order) sendTo() []string {
	name, phone := o.Address.Name, o.Address.Phone
	if name == "" {
		name = o.Name
	}
	if phone == "" {
		phone = o.Phone
	}
	return append(append([]string{name}, o.Address.lines()...), "Phone "+phone)
}

// bookNote is what the farm's own order book says about a website order, so the address is there too.
// bookNote goes into the farm's own order book, which phones copy: so nothing about the customer.
func (o *Order) bookNote() string {
	if o.Mode == "pickup" {
		return "Website order " + o.Number + ". Collects from the farm."
	}
	return "Website order " + o.Number + ". To be delivered: open it in Website shop for the address."
}
