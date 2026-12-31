package shop

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/madhuneash/farm-manager/internal/farm"
)

// Orders for delivery must leave within sendWithin of being placed. After sendGrace the agent asks for it, loudly.
const (
	sendGrace  = 2 * 24 * time.Hour
	sendWithin = 5 * 24 * time.Hour
	day        = 24 * time.Hour
)

// ToSend is an order that still has to leave the farm, without anything about the customer.
type ToSend struct {
	Number   string   `json:"number"`
	Status   string   `json:"status"`
	Items    []string `json:"items"`
	Placed   string   `json:"placed"`
	SendBy   string   `json:"send_by"`
	DaysLeft int      `json:"days_left"` // below 0 when late
	Priority string   `json:"priority"`  // high once the grace is over
}

func unsent(o *Order) bool {
	return o.Mode == "delivery" && (o.Status == "paid" || o.Status == "preparing" || o.Status == "packed")
}

// sendBy is when an order must have left: on the day the customer chose, else sendWithin after it was placed or its
// pre-ordered things are ready. soon is how long before that the agent starts asking.
func sendBy(o *Order) (by time.Time, soon time.Duration) {
	if d, err := time.ParseInLocation("2006-01-02", o.SlotOn, time.Local); err == nil {
		return d.AddDate(0, 0, 1), day
	}
	from := time.UnixMilli(o.CreatedMS)
	for _, i := range o.Items {
		if d, err := time.ParseInLocation("2006-01-02", i.PreorderOn, time.Local); err == nil && d.After(from) {
			from = d
		}
	}
	return from.Add(sendWithin), sendWithin - sendGrace
}

// sendAlert is the agent's call to send an order out: once the grace is over, on the last day, and when it is late. Each
// has a key of its own, so the phone tells each of them once.
func sendAlert(o *Order, nowMS int64) (Alert, bool) {
	by, soon := sendBy(o)
	left := by.Sub(time.UnixMilli(nowMS))
	if !unsent(o) || left > soon {
		return Alert{}, false
	}
	on := niceDate(by.Add(-time.Second).Format("2006-01-02"))
	a := Alert{Key: "send-" + o.ID, OrderID: o.ID, Level: "alert", Title: "Send out website order " + o.Number, Detail: "It must leave by " + on + "."}
	switch {
	case left <= 0:
		a.Key, a.Title, a.Detail = "sendlate-"+o.ID, "Website order "+o.Number+" is late: send it today", "It should have left by "+on+"."
	case left <= day:
		a.Key, a.Title = "sendlast-"+o.ID, "Last day to send website order "+o.Number
	}
	return a, true
}

// ToSendOut lists the orders that still have to leave, the most pressing first.
func (s *Service) ToSendOut(ctx context.Context, farmID string) ([]ToSend, error) {
	list, err := s.orders(ctx, s.DB, false, `o.farm_id=? AND o.mode='delivery' AND o.status IN ('paid','preparing','packed')`, farmID)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(list, func(i, j int) bool { a, _ := sendBy(list[i]); b, _ := sendBy(list[j]); return a.Before(b) })
	out := []ToSend{}
	for _, o := range list {
		by, _ := sendBy(o)
		left := by.Sub(time.UnixMilli(s.ms()))
		x := ToSend{Number: o.Number, Status: o.Status, Items: []string{}, Placed: time.UnixMilli(o.CreatedMS).Format("2006-01-02"), SendBy: by.Add(-time.Second).Format("2006-01-02"),
			DaysLeft: int(math.Floor(left.Hours() / 24)), Priority: "normal"}
		if _, now := sendAlert(o, s.ms()); now {
			x.Priority = "high"
		}
		for _, i := range o.Items {
			x.Items = append(x.Items, fmt.Sprintf("%d × %s", i.Qty, i.Title))
		}
		out = append(out, x)
	}
	return out, nil
}

// ---------- The printer ----------

// ErrNoPrinter is shown as it is.
var ErrNoPrinter = farm.Invalid("no printer connected")

type printer struct {
	Name, PortName, DriverName string
	WorkOffline, Default       bool
}

var (
	notPaper = regexp.MustCompile(`(?i)print to pdf|xps|onenote|\bfax\b|pdf ?(creator|writer|24|printer)|adobe pdf|send to`)
	forLabel = regexp.MustCompile(`(?i)label|thermal|zebra|zdesigner|\btsc\b|\btvs\b|xprinter|dymo|\bql-|rollo|godex|munbyn|4 ?x ?6`)
)

// choosePrinter takes the label printer, else the usual one, else any; one that only makes files isn't a printer.
func choosePrinter(all []printer) (printer, error) {
	var best printer
	score, off := 0, ""
	for _, p := range all {
		port := strings.ToLower(p.PortName)
		if notPaper.MatchString(p.Name+" "+p.DriverName) || strings.HasPrefix(port, "nul") || strings.HasPrefix(port, "file:") || strings.HasPrefix(port, "portprompt") {
			continue
		}
		if p.WorkOffline {
			off = p.Name
			continue
		}
		n := 1
		if p.Default {
			n = 2
		}
		if forLabel.MatchString(p.Name + " " + p.DriverName) {
			n = 3
		}
		if n > score {
			best, score = p, n
		}
	}
	if score > 0 {
		return best, nil
	}
	if off != "" {
		return best, farm.Invalid("no printer connected: %s is switched off or unplugged", off)
	}
	return best, ErrNoPrinter
}

func powershell(ctx context.Context, script string, env ...string) ([]byte, error) {
	c := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
	c.Env = append(os.Environ(), env...)
	hideWindow(c)
	out, err := c.Output()
	var e *exec.ExitError
	if errors.As(err, &e) {
		return out, fmt.Errorf("%w: %s", err, strings.TrimSpace(string(e.Stderr)))
	}
	return out, err
}

// findPrinter asks Windows for the printers of this computer.
func findPrinter(ctx context.Context) (printer, error) {
	if runtime.GOOS != "windows" {
		return printer{}, farm.Invalid("labels are printed from the Windows laptop that runs Farm Manager")
	}
	out, err := powershell(ctx, `ConvertTo-Json -Compress @(Get-CimInstance Win32_Printer | Select-Object Name,PortName,DriverName,WorkOffline,Default)`)
	if err != nil {
		return printer{}, err
	}
	var all []printer
	if len(strings.TrimSpace(string(out))) > 0 {
		if err := json.Unmarshal(out, &all); err != nil {
			return printer{}, err
		}
	}
	return choosePrinter(all)
}

func browser() string {
	for _, root := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), os.Getenv("LOCALAPPDATA")} {
		for _, p := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`} {
			if _, err := os.Stat(filepath.Join(root, p)); root != "" && err == nil {
				return filepath.Join(root, p)
			}
		}
	}
	return ""
}

// Everything reaches the script through its environment, never as part of it.
const printScript = `$ErrorActionPreference='Stop'
Add-Type -AssemblyName System.Drawing
$img=[Drawing.Image]::FromFile($env:FM_IMAGE)
$d=New-Object Drawing.Printing.PrintDocument
$d.PrinterSettings.PrinterName=$env:FM_PRINTER
if(-not $d.PrinterSettings.IsValid){throw 'no printer connected'}
if($env:FM_FILE){$d.PrinterSettings.PrintToFile=$true;$d.PrinterSettings.PrintFileName=$env:FM_FILE}
$d.DocumentName=$env:FM_JOB
$d.PrintController=New-Object Drawing.Printing.StandardPrintController
if($env:FM_SMALL -eq '1'){$d.DefaultPageSettings.PaperSize=New-Object Drawing.Printing.PaperSize('Label',400,600);$at=New-Object Drawing.RectangleF(0,0,400,600)}
else{$a4=$d.PrinterSettings.PaperSizes|Where-Object{$_.Kind -eq 'A4'}|Select-Object -First 1;if($a4){$d.DefaultPageSettings.PaperSize=$a4};$at=New-Object Drawing.RectangleF(39,39,748,1058)}
$d.DefaultPageSettings.Margins=New-Object Drawing.Printing.Margins(0,0,0,0)
$d.add_PrintPage({param($s,$e) $h=$e.PageSettings; $e.Graphics.TranslateTransform(-$h.HardMarginX,-$h.HardMarginY); $w,$l=$env:FM_SIZE.Split(','); $e.Graphics.DrawImage($img,$at,(New-Object Drawing.RectangleF(0,0,(3*[int]$w),(3*[int]$l))),[Drawing.GraphicsUnit]::Pixel); $e.HasMorePages=$false})
$d.Print();$img.Dispose()`

// printPage draws a label with the browser's own fonts and sends it to the printer. Its files are gone afterwards.
func printPage(ctx context.Context, name, html, job string, small bool, toFile string) error {
	edge := browser()
	if edge == "" {
		return farm.Invalid("printing needs Microsoft Edge or Chrome on the laptop")
	}
	dir, err := os.MkdirTemp("", "farm-label-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	page, image := filepath.Join(dir, "label.html"), filepath.Join(dir, "label.png")
	size, window, flag := "718,1016", "718,1016", "0"
	if small {
		size, window, flag = "384,576", "600,576", "1" // the browser has no narrower window, so the rest is cut off
	}
	html = strings.NewReplacer("</style>", "body{width:"+strings.Split(size, ",")[0]+"px}</style>", "@media print{", "@media all{", `<script src="/js/label.js" defer></script>`, "").Replace(html) // as it looks on paper
	if err := os.WriteFile(page, []byte(html), 0o600); err != nil {
		return err
	}
	c := exec.CommandContext(ctx, edge, "--headless=new", "--disable-gpu", "--no-first-run", "--hide-scrollbars", "--force-device-scale-factor=3", "--user-data-dir="+filepath.Join(dir, "profile"),
		"--window-size="+window, "--screenshot="+image, "file:///"+filepath.ToSlash(page))
	hideWindow(c)
	if out, err := c.CombinedOutput(); err != nil {
		return fmt.Errorf("drawing the label: %w: %.200s", err, out)
	}
	if _, err := os.Stat(image); err != nil {
		return fmt.Errorf("drawing the label: %w", err)
	}
	_, err = powershell(ctx, printScript, "FM_IMAGE="+image, "FM_PRINTER="+name, "FM_JOB="+job, "FM_SMALL="+flag, "FM_SIZE="+size, "FM_FILE="+toFile)
	return err
}

// Printed says what was sent to which printer.
type Printed struct {
	Printer string   `json:"printer"`
	Orders  []string `json:"orders"`
	Paper   string   `json:"paper"`
}

const mostLabels = 10

// PrintLabels sends the address label of one order, by its number, or with "all" of every order that still has to leave,
// to the printer connected to this computer.
func (s *Service) PrintLabels(ctx context.Context, farmID, which string) (Printed, error) {
	out := Printed{Orders: []string{}}
	which = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(which), "#"))
	sh, err := s.Load(ctx, farmID)
	if err != nil {
		return out, err
	}
	list, err := s.orders(ctx, s.DB, true, `o.farm_id=? AND o.status NOT IN ('awaiting_payment','cancelled','refunded')`, farmID)
	if err != nil {
		return out, err
	}
	var todo []*Order
	for _, o := range list {
		if strings.EqualFold(which, "all") {
			if unsent(o) {
				todo = append(todo, o)
			}
		} else if strings.EqualFold(o.Number, which) || strings.TrimLeft(o.Number, "ABCDEFGHIJKLMNOPQRSTUVWXYZ-") == which {
			todo = append(todo, o)
		}
	}
	switch {
	case len(todo) == 0 && strings.EqualFold(which, "all"):
		return out, farm.Invalid("no orders are waiting to be sent")
	case len(todo) == 0:
		return out, farm.Invalid("there is no paid order with that number")
	case len(todo) > mostLabels:
		return out, farm.Invalid("%d orders are waiting: print them by number, or %d at most at a time", len(todo), mostLabels)
	}
	for _, o := range todo {
		if o.Mode != "delivery" {
			return out, farm.Invalid("the customer collects order %s, so it needs no address label", o.Number)
		}
	}
	s.printMu.Lock() // one at a time, and a repeated request within two minutes prints nothing twice
	defer s.printMu.Unlock()
	if s.printed == nil {
		s.printed = map[string]int64{}
	}
	var fresh []*Order
	for _, o := range todo {
		if s.ms()-s.printed[o.ID] > (2 * time.Minute).Milliseconds() {
			fresh = append(fresh, o)
		}
	}
	if len(fresh) == 0 {
		return out, farm.Invalid("that label was sent to the printer a moment ago; wait two minutes to print it again")
	}
	p, err := s.printer(ctx)
	if err != nil {
		return out, err
	}
	small := forLabel.MatchString(p.Name + " " + p.DriverName)
	out.Printer, out.Paper = p.Name, map[bool]string{true: "4 x 6 inch label", false: "A4"}[small]
	for _, o := range fresh {
		var b strings.Builder
		if err := labelHTML.Execute(&b, newLabel(sh, o, small)); err != nil {
			return out, err
		}
		if err := s.print(ctx, p.Name, b.String(), "Address label "+o.Number, small, ""); err != nil {
			return out, err
		}
		s.printed[o.ID] = s.ms()
		out.Orders = append(out.Orders, o.Number)
		if err := s.Farms.Tx(ctx, func(tx *sql.Tx) error {
			return s.event(ctx, tx, o.ID, "agent", "label", "", "Address label sent to the printer")
		}); err != nil {
			return out, err
		}
	}
	return out, nil
}
