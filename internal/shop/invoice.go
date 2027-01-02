package shop

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/base64"
	"html/template"
	"math"
	"strings"

	"github.com/go-pdf/fpdf"
	qrcode "github.com/skip2/go-qrcode"

	"github.com/madhuneash/farm-manager/internal/farm"
	"github.com/madhuneash/farm-manager/internal/geo"
)

//go:embed font/DejaVuSansCondensed.ttf
var fontPlain []byte

//go:embed font/DejaVuSansCondensed-Bold.ttf
var fontBold []byte

type invoiceLine struct {
	Title, Unit, HSN, Tax string
	Qty                   int64
	Price, Total          string
}

type invoice struct {
	Title, Number, Date, Order, Status string
	When                               string
	Against, Supply, Foot              string // the invoice a credit note is for; the place of supply; the last line
	Shop                               Shop
	O                                  *Order
	To, Ship                           []string
	Lines                              []invoiceLine
	Sums                               [][2]string
	Paid                               string
	Trace                              string
	QR                                 template.URL
	qr                                 []byte
}

// lines are an address without its empty parts.
func (a Address) lines() []string {
	var out []string
	for _, v := range []string{a.Line1, a.Line2, strings.TrimSpace(a.City + " " + a.Postcode), a.Region} {
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

func (s *Service) invoice(ctx context.Context, sh Shop, o *Order, credit string) (invoice, error) {
	var v invoice
	if o.Invoice == "" {
		return v, farm.ErrNotFound
	}
	var issued string
	if err := s.DB.QueryRowContext(ctx, `SELECT issued_on FROM shop_invoices WHERE order_id=?`, o.ID).Scan(&issued); err != nil {
		return v, err
	}
	money := func(n int64) string { return paperMoney(n, o.Currency) }
	v = invoice{Title: "Invoice", Number: o.Invoice, Date: niceDate(issued), Order: o.Number, Status: o.StatusLabel, Shop: sh, O: o, Trace: s.BaseURL + "/trace/" + o.TraceCode}
	if o.SlotOn != "" {
		v.When = niceDate(o.SlotOn) + ", " + o.Slot
	}
	bill := o.Address
	if o.Billing != nil {
		bill = *o.Billing
	}
	name := o.Name
	if o.Billing != nil && bill.Name != "" {
		name = bill.Name
	}
	v.To = append([]string{name}, append(bill.lines(), "Phone "+o.Phone, o.Email)...)
	if o.Mode == "delivery" {
		v.Ship = o.sendTo()
		for _, l := range strings.Split(strings.TrimSpace(o.shipText()), "\n") {
			if l != "" && !strings.HasPrefix(l, "Track it") {
				v.Ship = append(v.Ship, l)
			}
		}
	}
	tx := taxFor(sh, o)
	v.Foot = "For " + sh.Name + ". Made by computer, so it needs no signature."
	if tx.papers {
		v.Foot = "Tax to be paid by the buyer under reverse charge: No. " + v.Foot
		v.Supply = tx.place
	}
	if credit != "" {
		return s.creditPaper(v, sh, o, credit, tx)
	}
	for _, i := range o.Items {
		l := invoiceLine{Title: i.Title, Unit: i.UnitLabel, HSN: codeFor(sh, i.HSN), Qty: i.Qty, Price: money(i.Price), Total: money(i.line())}
		if i.Rate > 0 {
			l.Unit, l.Price = i.sizedWeight(" · "), money(i.Rate)+"/kg"
		}
		l.Tax = tx.add(i.line(), i.TaxBP, money)
		v.Lines = append(v.Lines, l)
	}
	v.Sums = append(v.Sums, [2]string{"Items", money(o.Goods)})
	if o.Mode == "delivery" {
		v.Sums = append(v.Sums, [2]string{"Delivery", money(o.Fee)})
	}
	v.Title = tx.title("Invoice", "Tax invoice", "Bill of supply")
	v.Sums = append(v.Sums, tx.sums(o.Goods, money)...)
	v.Sums = append(v.Sums, [2]string{"Total", money(o.Total)}, [2]string{"Paid", money(o.Paid)})
	if o.Refunded > 0 {
		v.Sums = append(v.Sums, [2]string{"Refunded", money(o.Refunded)})
	}
	if o.Owed > 0 {
		v.Sums = append(v.Sums, [2]string{"Still to pay", money(o.Owed)})
	}
	v.Paid = strings.TrimSpace(o.PaymentMethod + " " + o.PaymentRef)
	return v.withCode()
}

// TaxName and FoodName are what the two numbers on an invoice are called where the farm is.
func (v invoice) TaxName() string {
	switch v.Shop.Country {
	case "IN":
		return "Tax number (GSTIN)"
	case "GB", "IE":
		return "VAT number"
	}
	return "Tax number"
}

func (v invoice) FoodName() string {
	if v.Shop.Country == "IN" {
		return "FSSAI"
	}
	return "Food business number"
}

// codeFor leaves India's tax codes off papers from anywhere else.
func codeFor(sh Shop, hsn string) string {
	if sh.Country != "IN" {
		return ""
	}
	return hsn
}

// paperMoney writes every amount with its pence, so a column of them lines up.
func paperMoney(n int64, currency string) string {
	s := farm.FormatMoney(n, currency)
	if d := geo.MinorDigits(currency); d > 0 && n%int64(math.Pow10(d)) == 0 {
		s += "." + strings.Repeat("0", d)
	}
	return s
}

func (v invoice) withCode() (invoice, error) {
	png, err := qrcode.Encode(v.Trace, qrcode.Medium, 256)
	v.qr = png
	v.QR = template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(png))
	return v, err
}

var invoiceHTML = template.Must(template.New("invoice").Parse(`<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>{{.Title}} {{.Number}}</title>
<style>
body{font:15px/1.5 system-ui,sans-serif;color:#1d2a1f;max-width:760px;margin:24px auto;padding:0 16px}
h1{font-size:26px;margin:0}h2{font-size:14px;margin:0 0 4px;color:#53614f}
.top,.two{display:flex;justify-content:space-between;gap:24px;flex-wrap:wrap}.two{margin:24px 0}
.test{background:#fff3cd;border:1px solid #d9a400;padding:8px 12px;border-radius:8px;margin:0 0 16px}
table{width:100%;border-collapse:collapse}th,td{text-align:left;padding:8px 6px;border-bottom:1px solid #dfe5da;vertical-align:top}
th.n,td.n{text-align:right;font-variant-numeric:tabular-nums;white-space:nowrap}small{color:#53614f;display:block}
.sums{margin:12px 0 0 auto;width:min(320px,100%)}.sums td{border:0;padding:3px 6px}.qr{width:120px;height:120px}
@media print{body{margin:0;max-width:none}}
</style></head><body>
{{if .O.Test}}<p class="test"><b>Test order.</b> No money was taken.</p>{{end}}
<div class="top"><div><h1>{{.Shop.Name}}</h1>{{with .Shop.Settings.Address}}<div style="white-space:pre-line">{{.}}</div>{{end}}
{{with .Shop.Settings.Phone}}<div>Phone {{.}}</div>{{end}}{{with .Shop.Settings.Email}}<div>{{.}}</div>{{end}}
{{with .Shop.Settings.TaxNumber}}<div>{{$.TaxName}} {{.}}</div>{{end}}{{with .Shop.Settings.FoodLicence}}<div>{{$.FoodName}} {{.}}</div>{{end}}</div>
<div><h1>{{.Title}}</h1><div><b>{{.Number}}</b></div><div>{{.Date}}</div>{{with .Against}}<div>For invoice {{.}}</div>{{end}}<div>Order {{.Order}}</div><div>{{.Status}}</div></div></div>
<div class="two"><div><h2>Billed to</h2>{{range .To}}<div>{{.}}</div>{{end}}</div>
<div><h2>{{if eq .O.Mode "pickup"}}Pickup{{else}}Delivery{{end}}</h2><div>{{if .O.SlotOn}}{{.When}}{{else}}To be arranged{{end}}</div>{{range .Ship}}<div>{{.}}</div>{{end}}{{with .Paid}}<h2 style="margin-top:12px">Payment</h2><div>{{.}}</div>{{end}}{{with .Supply}}<div>Place of supply: {{.}}</div>{{end}}</div></div>
<table><thead><tr><th>Item</th><th class="n">Qty</th><th class="n">Price</th><th class="n">Amount</th></tr></thead><tbody>
{{range .Lines}}<tr><td>{{.Title}}<small>{{.Unit}}{{with .HSN}} · HSN {{.}}{{end}}{{with .Tax}} · tax {{.}}{{end}}</small></td><td class="n">{{if .Qty}}{{.Qty}}{{end}}</td><td class="n">{{.Price}}</td><td class="n">{{.Total}}</td></tr>{{end}}
</tbody></table>
<table class="sums"><tbody>{{range .Sums}}<tr><td>{{index . 0}}</td><td class="n">{{index . 1}}</td></tr>{{end}}</tbody></table>
<div class="two"><div><h2>Where it came from</h2><div>Scan to see this order's farm records.</div><small>{{.Trace}}</small></div><img class="qr" src="{{.QR}}" alt="QR code for the origin page"></div>
<small>{{.Foot}}</small>
</body></html>`))

// InvoiceHTML is an order's invoice as a page to read or print.
func (s *Service) InvoiceHTML(ctx context.Context, sh Shop, o *Order, credit string) ([]byte, error) {
	v, err := s.invoice(ctx, sh, o, credit)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	err = invoiceHTML.Execute(&b, v)
	return b.Bytes(), err
}

// printable drops what the PDF font code can't take: emoji and other rare characters.
func printable(v string) string {
	return strings.Map(func(r rune) rune {
		if r > 0xFFFF {
			return -1
		}
		return r
	}, v)
}

// InvoicePDF is the same invoice as a file.
func (s *Service) InvoicePDF(ctx context.Context, sh Shop, o *Order, credit string) ([]byte, error) {
	v, err := s.invoice(ctx, sh, o, credit)
	if err != nil {
		return nil, err
	}
	p := fpdf.New("P", "mm", "A4", "")
	p.AddUTF8FontFromBytes("d", "", fontPlain)
	p.AddUTF8FontFromBytes("d", "B", fontBold)
	p.SetTitle(v.Title+" "+v.Number, true)
	p.SetMargins(16, 16, 16)
	p.SetAutoPageBreak(true, 18)
	p.AddPage()
	const wide = 178.0
	font := func(style string, size float64) { p.SetFont("d", style, size) }
	text := func(w float64, v string) { p.MultiCell(w, 5, printable(v), "", "L", false) }
	if o.Test {
		p.SetFillColor(255, 243, 205)
		font("B", 10)
		p.CellFormat(wide, 8, "Test order. No money was taken.", "", 1, "L", true, 0, "")
		p.Ln(3)
	}
	top := p.GetY()
	font("B", 16)
	p.MultiCell(100, 8, printable(sh.Name), "", "L", false)
	font("", 9)
	st := sh.Settings
	for _, l := range [][2]string{{"", st.Address}, {"Phone ", st.Phone}, {"", st.Email}, {v.TaxName() + " ", st.TaxNumber}, {v.FoodName() + " ", st.FoodLicence}} {
		if l[1] != "" {
			text(100, l[0]+l[1])
		}
	}
	low := p.GetY()
	p.SetXY(126, top)
	font("B", 16)
	p.CellFormat(68, 8, v.Title, "", 2, "R", false, 0, "")
	font("", 10)
	head := []string{v.Number, v.Date, "Order " + v.Order, v.Status}
	if v.Against != "" {
		head = append(head, "For invoice "+v.Against)
	}
	for _, l := range head {
		p.CellFormat(68, 5, printable(l), "", 2, "R", false, 0, "")
	}
	p.SetY(max(low, p.GetY()) + 6)
	top = p.GetY()
	font("B", 10)
	text(86, "Billed to")
	font("", 10)
	for _, l := range v.To {
		text(86, l)
	}
	low = p.GetY()
	p.SetXY(108, top)
	right := func(style, v string) { font(style, 10); p.SetX(108); text(86, v) }
	right("B", map[string]string{"pickup": "Pickup", "delivery": "Delivery"}[o.Mode])
	if o.SlotOn != "" {
		right("", niceDate(o.SlotOn)+", "+o.Slot)
	} else {
		right("", "To be arranged")
	}
	for _, l := range v.Ship {
		right("", l)
	}
	if v.Paid != "" {
		right("B", "Payment")
		right("", v.Paid)
	}
	if v.Supply != "" {
		right("", "Place of supply: "+v.Supply)
	}
	p.SetY(max(low, p.GetY()) + 6)
	cols := []float64{98, 16, 30, 34}
	p.SetFillColor(233, 240, 228)
	font("B", 10)
	for i, h := range []string{"Item", "Qty", "Price", "Amount"} {
		p.CellFormat(cols[i], 8, h, "", 0, map[bool]string{true: "L", false: "R"}[i == 0], true, 0, "")
	}
	p.Ln(8)
	for _, l := range v.Lines {
		if p.GetY() > 262 {
			p.AddPage()
		}
		y := p.GetY() + 1
		p.SetY(y)
		font("", 10)
		text(cols[0], l.Title)
		font("", 8)
		sub := l.Unit
		if l.HSN != "" {
			sub += " · HSN " + l.HSN
		}
		if l.Tax != "" {
			sub += " · tax " + l.Tax
		}
		text(cols[0], sub)
		end := p.GetY() + 1
		p.SetXY(16+cols[0], y)
		font("", 10)
		p.CellFormat(cols[1], 5, map[bool]string{true: itoa(l.Qty)}[l.Qty > 0], "", 0, "R", false, 0, "")
		p.CellFormat(cols[2], 5, l.Price, "", 0, "R", false, 0, "")
		p.CellFormat(cols[3], 5, l.Total, "", 0, "R", false, 0, "")
		p.SetDrawColor(215, 222, 210)
		p.Line(16, end, 16+wide, end)
		p.SetY(end)
	}
	if p.GetY() > 215 { // keep the sums and the code together
		p.AddPage()
	}
	p.Ln(3)
	top = p.GetY()
	for _, l := range v.Sums {
		font(map[bool]string{true: "B"}[l[0] == "Total"], 10)
		p.SetX(116)
		p.CellFormat(44, 6, l[0], "", 0, "L", false, 0, "")
		p.CellFormat(34, 6, l[1], "", 1, "R", false, 0, "")
	}
	p.RegisterImageOptionsReader("qr", fpdf.ImageOptions{ImageType: "PNG"}, bytes.NewReader(v.qr))
	p.ImageOptions("qr", 16, top, 32, 32, false, fpdf.ImageOptions{ImageType: "PNG"}, 0, v.Trace)
	p.SetXY(50, top+6)
	font("B", 9)
	p.CellFormat(60, 5, "Where it came from", "", 2, "L", false, 0, "")
	font("", 8)
	p.MultiCell(58, 4, "Scan to see this order's farm records.", "", "L", false)
	p.SetXY(16, max(p.GetY(), top+34)+4)
	font("", 8)
	p.MultiCell(wide, 4, printable(v.Foot), "", "L", false)
	var b bytes.Buffer
	err = p.Output(&b)
	return b.Bytes(), err
}
