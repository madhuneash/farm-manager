package shop

import (
	"html/template"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/madhuneash/farm-manager/internal/farm"
)

// label is the sheet that goes on a parcel. It is a page rather than a PDF, so that the device's own fonts
// print an address typed in Tamil, Hindi or any other script.
type label struct {
	O         *Order
	Shop      Shop
	Small     bool // a 4 x 6 inch label printer; otherwise half a sheet of A4
	Long      bool // smaller letters, so that a long address still fits
	Name      string
	Lines     []string
	Postcode  string
	PostName  string
	Phone     string
	Collect   string
	Marks     []string
	Reference [][2]string
}

// marks are what someone carrying the parcel should know.
func (o *Order) marks() []string {
	var out []string
	add := func(v string) {
		for _, x := range out {
			if x == v {
				return
			}
		}
		out = append(out, v)
	}
	for _, i := range o.Items {
		switch {
		case i.Category == "ornamental":
			add("LIVE FISH")
			add("THIS WAY UP ↑")
		case hasLive(i.Category, i.Purpose):
			add("LIVE ANIMALS")
			add("THIS WAY UP ↑")
		case i.Category == "plants":
			add("LIVE PLANTS")
			add("THIS WAY UP ↑")
		case i.Category == "eggs":
			add("FRAGILE")
			add("KEEP COOL")
		case i.Category == "honey":
			add("FRAGILE")
		case i.Category == "dairy", i.Category == "meat", i.Category == "fish", i.Category == "poultry", i.Category == "produce":
			add("PERISHABLE")
			add("KEEP COOL")
		}
	}
	return out
}

func newLabel(sh Shop, o *Order, small bool) label {
	a := o.Address
	v := label{O: o, Shop: sh, Small: small, Name: a.Name, Postcode: a.Postcode, PostName: "Postcode", Phone: a.Phone, Marks: o.marks()}
	if v.Name == "" {
		v.Name = o.Name
	}
	if v.Phone == "" {
		v.Phone = o.Phone
	}
	if sh.Country == "IN" {
		v.PostName = "PIN"
	}
	for _, l := range []string{a.Line1, a.Line2, a.City, a.Region} {
		if l != "" {
			v.Lines = append(v.Lines, l)
		}
	}
	v.Long = utf8.RuneCountInString(v.Name+strings.Join(v.Lines, "")+sh.Settings.Address) > 170
	if o.Owed > 0 {
		v.Collect = farm.FormatMoney(o.Owed, o.Currency)
	}
	slot := ""
	if o.SlotOn != "" {
		slot = niceDate(o.SlotOn) + ", " + o.Slot
	}
	for _, r := range [][2]string{{"Order", o.Number}, {"Invoice", o.Invoice}, {"Deliver on", slot}, {"Sent with", o.Courier}, {"Tracking", o.Tracking}, {"Bill", o.BillNo}} {
		if r[1] != "" {
			v.Reference = append(v.Reference, r)
		}
	}
	return v
}

var labelHTML = template.Must(template.New("label").Parse(`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><link rel="icon" href="data:,"><title>Address label {{.O.Number}}</title><style>
@page{size:{{if .Small}}4in 6in{{else}}A4{{end}};margin:{{if .Small}}0{{else}}10mm{{end}}}
*{box-sizing:border-box}body{margin:0;background:#e9ece6;color:#000;font:15px/1.35 system-ui,"Noto Sans","Nirmala UI",sans-serif}
.bar{display:flex;flex-wrap:wrap;gap:8px;align-items:center;padding:12px;background:#fff;border-bottom:1px solid #ccd2c8}
.bar a,.bar button{font:inherit;font-weight:600;padding:10px 14px;border:1px solid #9aa594;border-radius:10px;background:#fff;color:#14251b;text-decoration:none;cursor:pointer}
.bar .on{background:#dcebdd}.bar button{background:#1f5134;border-color:#1f5134;color:#fff}.bar p{margin:0;flex-basis:100%}.warn{color:#8a3b00}
.label{--k:1;width:calc(190mm);max-width:100%;margin:14px auto;background:#fff;border:.6mm solid #000;overflow-wrap:anywhere;break-inside:avoid;page-break-inside:avoid}
.small .label{--k:.72;width:4in;min-height:6in;border-width:.4mm;display:flex;flex-direction:column}.long .label{--k:.86}.small.long .label{--k:.6}
.label>div{padding:calc(4mm*var(--k)) calc(5mm*var(--k));border-bottom:.4mm solid #000}.label>div:last-child{border:0}
.top{display:flex;justify-content:space-between;align-items:center;gap:4mm;font-size:calc(17pt*var(--k));font-weight:700}.pay{border:.6mm solid #000;padding:1mm 3mm;white-space:nowrap}
h2{margin:0 0 1mm;font-size:calc(11pt*var(--k));letter-spacing:.06em}.to{flex:1}.to b{display:block;font-size:calc(25pt*var(--k));line-height:1.2}.to .at{font-size:calc(19pt*var(--k));line-height:1.3}
.pin{font-size:calc(29pt*var(--k));font-weight:800;margin-top:1.5mm;white-space:nowrap}.tel{font-size:calc(19pt*var(--k));font-weight:700}
.marks{display:flex;flex-wrap:wrap;gap:2mm;font-size:calc(14pt*var(--k));font-weight:800}.marks span{border:.6mm solid #000;padding:1mm 3mm}
.ref{display:flex;flex-wrap:wrap;gap:1mm 6mm;font-size:calc(12pt*var(--k))}.from{font-size:calc(12.5pt*var(--k));white-space:pre-line}
.cut{margin:0;text-align:center;border-top:.3mm dashed #777;font-size:9pt;color:#555}.small .cut{display:none}
@media print{body{background:#fff}.bar{display:none}.label{margin:0 auto}.small .label{width:100%;min-height:100vh;border:0}.cut{margin-top:6mm}}
</style></head><body class="{{if .Small}}small{{end}}{{if .Long}} long{{end}}">
<div class="bar"><button type="button" id="print">🖨️ Print</button><a href="?size=a4"{{if not .Small}} class="on" aria-current="true"{{end}}>Normal paper (A4)</a><a href="?size=4x6"{{if .Small}} class="on" aria-current="true"{{end}}>Label printer (4 × 6 inch)</a>
{{if not .Shop.Settings.Address}}<p class="warn">Your farm's address is missing, so the parcel can't come back to you. Add it in Website shop, Setup.</p>{{end}}</div>
<div class="label">
<div class="top"><span>{{.Shop.Name}}</span><span class="pay">{{if .O.Test}}TEST{{else if .Collect}}COLLECT {{.Collect}}{{else}}PREPAID{{end}}</span></div>
<div class="to"><h2>DELIVER TO</h2><b>{{.Name}}</b><div class="at">{{range .Lines}}<div>{{.}}</div>{{end}}</div><div class="pin">{{.PostName}} {{.Postcode}}</div><div class="tel">Phone {{.Phone}}</div></div>
{{with .Marks}}<div class="marks">{{range .}}<span>{{.}}</span>{{end}}</div>{{end}}
<div class="ref">{{range .Reference}}<span>{{index . 0}}: <strong>{{index . 1}}</strong></span>{{end}}</div>
<div class="from"><h2>FROM (return here if not delivered)</h2><strong>{{.Shop.Name}}</strong>{{with .Shop.Settings.Address}}
{{.}}{{end}}{{with .Shop.Settings.Phone}}
Phone {{.}}{{end}}</div>
</div><p class="cut">Cut here</p>
<script src="/js/label.js" defer></script></body></html>`))

// WriteLabel sends the address label of an order that is delivered. ?size=4x6 is for a label printer.
func (s *Service) WriteLabel(w http.ResponseWriter, r *http.Request, sh Shop, o *Order) error {
	if o.Mode != "delivery" {
		return farm.Invalid("the customer collects this order, so it needs no address label")
	}
	if o.Paid == 0 || o.Status == "cancelled" || o.Status == "refunded" {
		return farm.Invalid("this order isn't being sent")
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	return labelHTML.Execute(w, newLabel(sh, o, r.URL.Query().Get("size") == "4x6"))
}
