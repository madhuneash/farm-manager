package advisor

// Irrigation scheduling. The app keeps a day-by-day water balance of the plot's root zone (the FAO-56
// method, simplified): the crop draws water out every day (crop factor × reference evaporation), rain
// and watering put it back. Watering is due when the crop has used the share of the soil's water it can
// take without stress. Rain that fell since the last watering refills the soil, so it pushes the next
// watering back by as much as it rained; rain in the forecast holds a watering back when it is likely
// to do the job; hot days use water faster and bring it forward. Each watering gets a time of day from
// the local sunrise and sunset, and an amount in the farmer's terms for the irrigation type: run time
// for drip and sprinklers, depth for flooding, cans for hand watering.

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/madhuneash/farm-manager/internal/catalog"
	"github.com/madhuneash/farm-manager/internal/weather"
)

// Kit is the plot's irrigation equipment. Zero means not known: typical values are used.
type Kit struct {
	EmitterLPH   float64 `json:"emitter_lph"`   // drip: flow of one dripper, litres per hour
	Emitters     int     `json:"emitters"`      // drip: drippers on the plot
	SprinklerMMH float64 `json:"sprinkler_mmh"` // sprinkler: how fast it waters, mm per hour
}

// Watering is one logged watering. Litres 0 means the amount wasn't noted: the soil is taken as refilled.
type Watering struct {
	Date   string
	Litres float64
}

// Irrigation is one planned watering.
type Irrigation struct {
	Date      string  `json:"date"`
	Window    string  `json:"window"`               // best time, e.g. "6:05–7:35 am"
	AltWindow string  `json:"alt_window,omitempty"` // second choice
	NetMM     float64 `json:"net_mm"`               // what the roots need
	GrossMM   float64 `json:"gross_mm"`             // what to apply, allowing for losses
	Litres    float64 `json:"litres"`
	Minutes   int     `json:"minutes,omitempty"` // drip or sprinkler run time
	Pulses    int     `json:"pulses,omitempty"`  // 2: split between morning and late afternoon
	PerEmitL  float64 `json:"per_emitter_l,omitempty"`
	DepthCM   float64 `json:"depth_cm,omitempty"` // flood: standing water to let in
	Cans      int     `json:"cans,omitempty"`     // hand watering: 10-litre cans
	TMaxC     float64 `json:"tmax_c"`
	Hot       bool    `json:"hot"`
	How       string  `json:"how"`
}

// Postpone is a watering moved back by rain.
type Postpone struct {
	From   string  `json:"from"`         // when it would have been
	To     string  `json:"to,omitempty"` // when it is now ("" = after the forecast ends)
	RainMM float64 `json:"rain_mm"`
	Past   bool    `json:"past"` // rain that already fell, or rain in the forecast
	Text   string  `json:"text"`
}

// BalanceDay is the soil water on one day.
type BalanceDay struct {
	Date      string  `json:"date"`
	RainMM    float64 `json:"rain_mm"` // forecast days: expected rain (amount × chance)
	ETcMM     float64 `json:"etc_mm"`
	IrrigMM   float64 `json:"irrig_mm"`
	DeficitMM float64 `json:"deficit_mm"` // at the end of the day
	TAWMM     float64 `json:"taw_mm"`
	TriggerMM float64 `json:"trigger_mm"`
	Forecast  bool    `json:"forecast"`
}

var efficiency = map[string]float64{"drip": 0.9, "sprinkler": 0.75, "flood": 0.6, "manual": 0.7}

// Typical equipment, used until the farmer enters their own.
const (
	typicalEmitterLPH   = 4.0
	typicalSprinklerMMH = 10.0
	canLitres           = 10.0
	longestDrip         = 10 * 60 // minutes a day a drip line can sensibly run
)

// Water the root zone can hold for the crop, mm per metre of soil, between full and wilting.
var soilAWC = map[string]float64{"sandy": 80, "loam": 150, "clay": 190}

// Water that soaks below the roots of a flooded field each day, mm.
var percolation = map[string]float64{"sandy": 8, "loam": 4, "clay": 2}

func maxRoot(c catalog.Crop) float64 {
	switch {
	case c.Flooded:
		return 0.4
	case c.Category == "vegetable":
		return 0.5
	case c.Category == "spice":
		return 0.4
	case c.Category == "fruit" && c.Perennial:
		return 1.2
	case c.Category == "fruit", c.Category == "cereal":
		return 1.0
	case c.Category == "oilseed":
		return 0.9
	case c.Category == "fodder": // cut grasses root shallower; about every 10 days in dry weather
		return 0.6
	case c.Category == "cash":
		return 1.2
	}
	return 0.6
}

// depletion is the share of the soil's water the crop can use before it suffers (FAO-56 p).
func depletion(c catalog.Crop, etc float64) float64 {
	p := 0.5
	switch c.Category {
	case "vegetable", "spice":
		p = 0.35
	case "cereal":
		p = 0.55
	}
	p += 0.04 * (5 - etc)
	return math.Max(0.2, math.Min(0.7, p))
}

func effRain(mm float64) float64 {
	if mm < 2 { // light showers wet the surface and evaporate
		return 0
	}
	return 0.8 * mm
}

func expectedRain(d weather.Day) float64 {
	p := d.RainPct / 100
	if d.RainPct == 0 {
		p = 1
	}
	return d.RainMM * p
}

// cropDay is the crop factor, root depth and stage on a date.
type cropDay struct {
	planted bool
	stage   int
	kc      float64
	root    float64
}

func cropOn(c catalog.Crop, plantedOn, date string) cropDay {
	if plantedOn == "" || date < plantedOn {
		return cropDay{}
	}
	day := daysBetween(plantedOn, date)
	dic, cyc := cycleOf(c, day)
	st := stageAt(c, true, dic, cyc)
	root := maxRoot(c)
	if grow := c.StageDays[0] + c.StageDays[1]; cyc == 0 && !c.Perennial && grow > 0 && day < grow {
		root = 0.15 + (root-0.15)*float64(day)/float64(grow)
	}
	kc := st.Kc
	if kc == 0 {
		kc = c.Kc[2]
	}
	return cropDay{planted: true, stage: st.Index, kc: kc, root: root}
}

func ended(c catalog.Crop, cd cropDay) bool {
	return cd.stage == 4 && !c.Perennial && c.CycleDays == 0
}

// days returns the past and forecast weather, or typical dry days when there is no local weather.
func days(in Input) (past, next []weather.Day, estimated bool) {
	if in.Weather != nil && len(in.Weather.Forecast) > 0 {
		for _, d := range in.Weather.Past {
			if d.Date < in.Today {
				past = append(past, d)
			}
		}
		for _, d := range in.Weather.Forecast {
			if d.Date >= in.Today {
				next = append(next, d)
			}
		}
		if len(next) > 0 {
			return past, next, false
		}
	}
	past, next = nil, nil
	for i := weather.PastDays; i >= 1; i-- {
		past = append(past, weather.Day{Date: addDays(in.Today, -i), ET0MM: 5})
	}
	for i := 0; i < 7; i++ {
		next = append(next, weather.Day{Date: addDays(in.Today, i), ET0MM: 5})
	}
	return past, next, true
}

type simResult struct {
	balance   []BalanceDay
	events    []Irrigation
	postpones []Postpone
	morning   float64 // deficit at the start of today
	assumed   bool
	watered   bool // a watering is logged for today
	start     string
	endDr     float64
}

type simOpts struct {
	pastRain bool // false: pretend no rain fell since the last watering (to see how far rain moved it)
	irrigate bool // false: rain-fed, never schedule
}

func trigger(method string, raw, etc float64) float64 {
	switch method {
	case "drip": // little and often
		return math.Min(raw, math.Max(etc, 3))
	case "manual":
		return 0.7 * raw
	}
	return raw
}

func simulate(c catalog.Crop, in Input, past, next []weather.Day, o simOpts) simResult {
	r := simResult{}
	logged := map[string][]float64{}
	for _, w := range in.Waterings {
		logged[w.Date] = append(logged[w.Date], w.Litres)
	}
	eff := efficiency[in.Irrigation]
	if eff == 0 {
		eff = 0.7
	}
	awc := soilAWC[in.Soil]
	if awc == 0 {
		awc = soilAWC["loam"]
	}

	// Start from the last time the soil was known to be full: a logged watering without an amount, or
	// planting, inside the weather window. Otherwise start at the window's first day half-way to dry.
	all := append(append([]weather.Day{}, past...), next...)
	startIdx, dr := 0, -1.0
	for i := len(past) - 1; i >= 0; i-- {
		d := past[i].Date
		full := d == in.PlantedOn
		for _, l := range logged[d] {
			if l <= 0 {
				full = true
			}
		}
		if full {
			startIdx, dr = i, 0
			break
		}
	}
	if dr < 0 {
		// Nothing logged. A soaking rain is a known full point; without one, take it that the farmer
		// has been watering as usual (or, on a rain-fed plot, start two weeks back half-way to dry).
		r.assumed = true
		for i := len(past) - 1; i >= 0; i-- {
			if effRain(past[i].RainMM) >= 25 {
				startIdx, dr = i, 0
				break
			}
		}
		if dr < 0 {
			cd := cropOn(c, in.PlantedOn, in.Today)
			taw := awc * math.Max(cd.root, 0.15)
			raw := depletion(c, 5) * taw
			if o.irrigate {
				startIdx = len(past) // this morning
				dr = 0.5 * trigger(in.Irrigation, raw, cd.kc*5)
			} else {
				dr = 0.5 * raw
			}
		}
	}
	r.start = all[startIdx].Date

	var pendingPostpone *Postpone
	for i := startIdx; i < len(all); i++ {
		d := all[i]
		forecast := d.Date >= in.Today
		cd := cropOn(c, in.PlantedOn, d.Date)
		if d.Date == in.Today {
			r.morning = dr
		}
		if !cd.planted {
			dr = 0 // the bed is watered before planting
			continue
		}
		taw := awc * cd.root
		etc := cd.kc * d.ET0MM
		raw := depletion(c, etc) * taw
		trig := trigger(in.Irrigation, raw, etc)
		rain := d.RainMM
		if forecast {
			rain = expectedRain(d)
		} else if !o.pastRain && d.Date > r.start {
			rain = 0
		}
		bd := BalanceDay{Date: d.Date, RainMM: round(rain, 1), ETcMM: round(etc, 1), TAWMM: round(taw, 1), TriggerMM: round(trig, 1), Forecast: forecast}

		// Waterings logged on this day count like a planned one: they put back the morning's shortfall
		// and the day's use. A watering without an amount is taken as a full one.
		applied := 0.0
		for _, l := range logged[d.Date] {
			if l <= 0 {
				applied += math.Max(0, dr+etc)
				dr = -etc
			} else if in.AreaM2 > 0 {
				net := math.Min(math.Max(0, dr+etc), l*eff/in.wateredM2())
				applied += net
				dr -= net
			}
		}
		if d.Date == in.Today && len(logged[d.Date]) > 0 {
			r.watered = true
		}

		// Plan a watering for today or a forecast day when the crop would cross its limit by evening.
		if forecast && o.irrigate && !(d.Date == in.Today && r.watered) {
			if !ended(c, cd) && dr+etc >= trig {
				need := dr + etc
				cover := effRain(rain)
				if i+1 < len(all) {
					cover += effRain(expectedRain(all[i+1]))
				}
				likely := d.RainPct >= 50 || (i+1 < len(all) && all[i+1].RainPct >= 50)
				if cover >= 0.6*need && likely && need < 0.9*taw {
					if pendingPostpone == nil {
						exp := rain
						if i+1 < len(all) {
							exp += expectedRain(all[i+1])
						}
						pendingPostpone = &Postpone{From: d.Date, RainMM: round(exp, 0)}
						r.postpones = append(r.postpones, *pendingPostpone)
					}
				} else {
					r.events = append(r.events, Irrigation{Date: d.Date, NetMM: round(need, 1), GrossMM: round(need/eff, 1), Litres: round(need/eff*in.wateredM2(), 0), TMaxC: d.TMaxC})
					if pendingPostpone != nil {
						r.postpones[len(r.postpones)-1].To = d.Date
						pendingPostpone = nil
					}
					applied += need
					dr -= need
				}
			}
		}
		dr = math.Max(0, math.Min(taw, dr+etc-effRain(rain)))
		bd.IrrigMM = round(applied, 1)
		bd.DeficitMM = round(dr, 1)
		r.balance = append(r.balance, bd)
	}
	r.endDr = dr
	return r
}

func water(c catalog.Crop, in Input, p Plan) Water {
	w := Water{Kc: p.Stage.Kc, Rainfed: in.Irrigation == "rainfed", Flooded: c.Flooded, Kit: in.Kit, Schedule: []Irrigation{}, Postponed: []Postpone{}, Timing: []string{}}
	past, next, est := days(in)
	w.Estimated = est
	w.ET0 = 5
	if !est {
		w.ET0 = round(in.Weather.ET0(3), 1)
		w.RainPast3MM = round(in.Weather.RainPast(3), 1)
		w.RainNext3MM = round(in.Weather.RainNext(3), 1)
	}
	if in.LastWatered != "" && len(in.Waterings) == 0 {
		in.Waterings = []Watering{{Date: in.LastWatered}}
	}
	eff := efficiency[in.Irrigation]
	if eff == 0 {
		eff = 0.7
	}
	w.Efficiency = eff
	if !p.Planted {
		w.Status = "not_planted"
		w.Headline = "Not planted yet"
		w.Advice = "Not planted yet. Water the bed a day before sowing or transplanting so the soil is moist but not muddy."
		return w
	}
	if p.Stage.Index == 4 && !c.Perennial && c.CycleDays == 0 {
		w.Status = "harvest"
		w.Headline = "At harvest: stop watering"
		w.Advice = "The crop is at harvest: stop watering unless the guide for this crop says otherwise."
		return w
	}
	w.CropMMDay = round(w.Kc*w.ET0, 1)
	w.NeedMMDay = round(math.Max(0, w.CropMMDay-0.8*w.RainNext3MM/3), 1)
	w.Timing = timing(in, next)
	if c.Flooded {
		return flooded(c, in, w, next)
	}

	main := simulate(c, in, past, next, simOpts{pastRain: true, irrigate: !w.Rainfed})
	w.Balance = main.balance
	w.Assumed = main.assumed
	w.DeficitMM = round(main.morning, 1)
	today := cropOn(c, in.PlantedOn, in.Today)
	awc := soilAWC[in.Soil]
	if awc == 0 {
		awc = soilAWC["loam"]
	}
	w.RootDepthM = round(today.root, 2)
	w.TAWMM = round(awc*today.root, 0)
	etcToday := today.kc * next[0].ET0MM
	w.RAWMM = round(depletion(c, etcToday)*awc*today.root, 0)
	w.TriggerMM = round(trigger(in.Irrigation, w.RAWMM, etcToday), 1)
	if w.TAWMM > 0 {
		w.SoilPct = round(math.Max(0, 100-main.morning/w.TAWMM*100), 0)
	}
	dayOf := map[string]weather.Day{}
	for _, d := range next {
		dayOf[d.Date] = d
	}

	if w.Rainfed && in.Timber && in.years() >= grownTimber {
		w.Status = "rainfed"
		w.Headline = "Rain-fed: trees this old find their own water"
		w.Advice = "These timber trees are past the age when they need watering. Their roots reach deep water, so leave them to the rain."
		return w
	}
	if w.Rainfed {
		w.Status = "rainfed"
		// When would the soil run nearly dry with the rain in the forecast?
		for _, b := range main.balance {
			if b.Forecast && b.DeficitMM >= 0.8*b.TAWMM {
				w.NextDate = b.Date
				break
			}
		}
		litres := round(math.Max(main.morning, w.RAWMM)/0.7*in.wateredM2(), 0)
		if w.NextDate != "" {
			w.Headline = "Dry spell coming: plan a life-saving watering"
			w.Advice = fmt.Sprintf("Rain-fed plot: the soil will be nearly dry by %s if the forecast holds. If you can, give a life-saving watering of about %s litres before then.", dayName(w.NextDate, in.Today), thousands(litres))
		} else {
			w.Headline = "Rain-fed: the soil has enough water this week"
			w.Advice = fmt.Sprintf("Rain-fed plot: the crop uses about %.1f mm a day now and the soil holds enough for the coming week (%.0f%% full).", w.CropMMDay, w.SoilPct)
		}
		w.PerWateringL = litres
		return w
	}

	for _, e := range main.events {
		if in.coconut() {
			e = palmWatering(e, in, w, eff)
		}
		w.Schedule = append(w.Schedule, describe(e, dayOf[e.Date], in, eff))
	}
	for _, pp := range main.postpones {
		pp.Text = postponeText(pp, in.Today)
		w.Postponed = append(w.Postponed, pp)
	}
	// How far did the rain that already fell move the next watering?
	dry := simulate(c, in, past, next, simOpts{pastRain: false, irrigate: true})
	firstDry, firstWet := firstDate(dry.events), firstDate(main.events)
	if rain := rainSince(past, main.start); rain >= 2 && firstDry != "" && (firstWet == "" || firstWet > firstDry) && firstDry >= in.Today {
		pp := Postpone{From: firstDry, To: firstWet, RainMM: round(rain, 0), Past: true}
		pp.Text = pastRainText(pp, past, main.start, in.Today, main.assumed)
		w.Postponed = append([]Postpone{pp}, w.Postponed...)
	}

	// Typical cycle in this weather, for the summary.
	avg := 0.0
	for _, d := range next {
		avg += today.kc * d.ET0MM
	}
	avg /= float64(len(next))
	w.IntervalDays = 1
	if avg > 0 {
		w.IntervalDays = int(math.Max(1, math.Round(w.TriggerMM/avg)))
	}
	for _, e := range w.Schedule {
		w.PerWeekL += e.Litres
	}
	w.PerWeekL = round(w.PerWeekL, 0)
	if len(w.Schedule) > 0 {
		w.NextDate = w.Schedule[0].Date
		w.PerWateringMM, w.PerWateringL = w.Schedule[0].GrossMM, w.Schedule[0].Litres
		w.Window = w.Schedule[0].Window
	} else {
		w.PerWateringMM = round(w.TriggerMM/eff, 1)
		w.PerWateringL = round(w.TriggerMM/eff*in.wateredM2(), 0)
		if avg > 0 {
			w.NextDate = addDays(next[len(next)-1].Date, int(math.Max(1, math.Ceil((w.TriggerMM-main.endDr)/avg))))
		}
	}

	first := Irrigation{}
	if len(w.Schedule) > 0 {
		first = w.Schedule[0]
	}
	skipToday := len(w.Postponed) > 0 && !w.Postponed[len(w.Postponed)-1].Past && w.Postponed[len(w.Postponed)-1].From == in.Today
	switch {
	case main.watered:
		w.Status = "watered"
		w.Headline = "Watered today"
		w.Advice = "Watered today. " + nextText(w, in.Today)
	case first.Date == in.Today:
		w.Status = "water_today"
		w.Headline = fmt.Sprintf("Water today, %s", first.Window)
		w.Advice = fmt.Sprintf("Water today, %s: %s", first.Window, first.How)
	case skipToday:
		w.Skip = true
		w.Status = "rain_skip"
		pp := w.Postponed[len(w.Postponed)-1]
		w.Headline = "Skip watering today: rain expected"
		w.Advice = pp.Text
	default:
		w.Status = "ok"
		w.Headline = "No watering needed today"
		w.Advice = fmt.Sprintf("No watering needed today: the root zone is %.0f%% full. %s", w.SoilPct, nextText(w, in.Today))
		if len(w.Postponed) > 0 && w.Postponed[0].Past {
			w.Skip = true
		}
	}
	return w
}

// palmWatering gives a palm the litres published for its age and the month, for each day until the next watering.
func palmWatering(e Irrigation, in Input, w Water, eff float64) Irrigation {
	trees := max(in.Trees, 1)
	days := 1.0
	if in.Irrigation != "drip" && w.CropMMDay > 0 {
		days = math.Max(1, math.Min(15, math.Round(w.TriggerMM/w.CropMMDay)))
	}
	e.Litres = round(coconutLitres(e.Date, in.years())*days*float64(trees)*0.9/eff, 0)
	e.GrossMM = round(e.Litres/in.wateredM2(), 1)
	e.NetMM = round(e.GrossMM*eff, 1)
	return e
}

func flooded(c catalog.Crop, in Input, w Water, next []weather.Day) Water {
	perc := percolation[in.Soil]
	if perc == 0 {
		perc = percolation["loam"]
	}
	w.IntervalDays = 1
	w.Status = "flooded"
	dayOf := map[string]weather.Day{}
	skipped := 0
	for _, d := range next {
		dayOf[d.Date] = d
		cd := cropOn(c, in.PlantedOn, d.Date)
		if !cd.planted || ended(c, cd) {
			continue
		}
		need := cd.kc*d.ET0MM + perc
		rain := expectedRain(d)
		if effRain(rain) >= need {
			if d.Date == in.Today {
				w.Skip = true
			}
			skipped++
			continue
		}
		net := need - effRain(rain)
		e := Irrigation{Date: d.Date, NetMM: round(net, 1), GrossMM: round(net, 1), Litres: round(net*in.AreaM2, 0), TMaxC: d.TMaxC}
		w.Schedule = append(w.Schedule, describe(e, d, in, 1))
		w.PerWeekL += e.Litres
	}
	w.PerWeekL = round(w.PerWeekL, 0)
	if len(w.Schedule) > 0 {
		w.NextDate, w.PerWateringMM, w.PerWateringL, w.Window = w.Schedule[0].Date, w.Schedule[0].GrossMM, w.Schedule[0].Litres, w.Schedule[0].Window
	}
	w.Headline = "Keep 2–5 cm of standing water"
	if w.Skip {
		w.Headline = "Rain will top up the field today"
	}
	w.Advice = fmt.Sprintf("Keep 2–5 cm of standing water and top it up as it soaks in. The crop uses about %.1f mm a day, and about %.0f mm more soaks away in this soil (%s litres a day on this plot). From two weeks after transplanting, letting the water drop to the soil before refilling (alternate wetting and drying) saves about a quarter of the water.", w.CropMMDay, perc, thousands(round((w.CropMMDay+perc)*in.AreaM2, 0)))
	if skipped > 0 {
		w.Advice += fmt.Sprintf(" Rain should do the topping up on %d of the next 7 days.", skipped)
	}
	return w
}

// describe adds the time of day and the amount in the farmer's terms.
func describe(e Irrigation, d weather.Day, in Input, eff float64) Irrigation {
	e = describeAll(e, d, in, eff)
	if in.Tree && in.Trees > 1 {
		e.How = fmt.Sprintf("%s That is about %s litres for each tree.", e.How, thousands(e.Litres/float64(in.Trees)))
	}
	return e
}

func describeAll(e Irrigation, d weather.Day, in Input, eff float64) Irrigation {
	e.Hot = d.TMaxC >= 32
	veryHot := d.TMaxC >= 37
	e.Window, e.AltWindow = windows(d, in.Irrigation, e.Hot)
	litres := thousands(e.Litres)
	switch in.Irrigation {
	case "drip":
		lph := in.Kit.EmitterLPH
		if lph <= 0 {
			lph = typicalEmitterLPH
		}
		if in.Kit.Emitters > 0 {
			e.PerEmitL = round(e.Litres/float64(in.Kit.Emitters), 1)
			e.Minutes = int(math.Max(1, math.Round(e.PerEmitL/lph*60)))
			e.How = fmt.Sprintf("about %s litres (%.1f L per dripper): run the drip for %s.", litres, e.PerEmitL, duration(e.Minutes))
			if e.Minutes > longestDrip {
				need := int(math.Ceil(e.Litres / (lph * 4)))
				e.Minutes = longestDrip
				e.PerEmitL = round(lph*longestDrip/60, 1)
				e.How = fmt.Sprintf("about %s litres are needed, more than %s drippers can give in a day. Run the drip for %s, and check the number of drippers in the plot's settings: about %s would do it in 4 hours.", litres, thousands(float64(in.Kit.Emitters)), duration(longestDrip), thousands(float64(need)))
			}
		} else {
			e.How = fmt.Sprintf("about %s litres through the drip. Add the number of drippers in the plot's settings to get the run time.", litres)
		}
		if veryHot {
			e.Pulses = 2
			e.How += " It's a very hot day: give two-thirds at dawn and the rest in the late afternoon."
		}
	case "sprinkler":
		rate := in.Kit.SprinklerMMH
		if rate <= 0 {
			rate = typicalSprinklerMMH
		}
		e.Minutes = int(math.Max(1, math.Round(e.GrossMM/rate*60)))
		e.How = fmt.Sprintf("about %s litres (%.0f mm): run the sprinklers for %s.", litres, e.GrossMM, duration(e.Minutes))
		if d.WindKmh >= 20 {
			e.How += fmt.Sprintf(" Wind up to %.0f km/h is forecast: run them in the calm of early morning, as wind blows the spray away.", d.WindKmh)
		}
	case "flood":
		e.DepthCM = round(e.GrossMM/10, 1)
		if e.DepthCM < 4 {
			e.How = fmt.Sprintf("about %s litres. That's only %.1f cm across the plot; a flood usually needs at least 4–5 cm to reach the far end, so water when it's due and stop once the water covers the whole plot.", litres, e.DepthCM)
		} else {
			e.How = fmt.Sprintf("about %s litres, a layer of roughly %.0f cm over the plot: let it flow until that much has gone in (it soaks in as it spreads), then close the channel.", litres, e.DepthCM)
		}
	case "manual":
		if e.Litres > 300*canLitres { // nobody carries that: say how long a pump runs
			e.How = fmt.Sprintf("about %s litres, at the base of the plants. That is too much to carry: a pump giving 10,000 litres an hour runs for %s.", litres, duration(int(math.Max(1, math.Round(e.Litres/10000*60)))))
			break
		}
		e.Cans = int(math.Max(1, math.Round(e.Litres/canLitres)))
		e.How = fmt.Sprintf("about %s litres (%s cans of 10 L), at the base of the plants.", litres, thousands(float64(e.Cans)))
	default:
		e.How = fmt.Sprintf("about %s litres.", litres)
	}
	return e
}

func duration(min int) string {
	switch {
	case min < 60:
		return fmt.Sprintf("%d min", min)
	case min%60 == 0:
		return fmt.Sprintf("%d h", min/60)
	}
	return fmt.Sprintf("%d h %d min", min/60, min%60)
}

func clock(hhmm string, fallback int) int {
	t, err := time.Parse("15:04", hhmm)
	if err != nil {
		return fallback
	}
	return t.Hour()*60 + t.Minute()
}

func clockText(m int) string {
	h, mm := (m/60)%24, m%60
	ap := "am"
	if h >= 12 {
		ap = "pm"
	}
	if h > 12 {
		h -= 12
	}
	if h == 0 {
		h = 12
	}
	return fmt.Sprintf("%d:%02d %s", h, mm, ap)
}

func span(a, b int) string {
	sa, sb := clockText(a), clockText(b)
	if sa[len(sa)-2:] == sb[len(sb)-2:] {
		sa = sa[:len(sa)-3]
	}
	return sa + "–" + sb
}

// windows gives the best and second-best time of day to water, from the day's sunrise and sunset.
func windows(d weather.Day, method string, hot bool) (string, string) {
	rise, set := clock(d.Sunrise, 6*60), clock(d.Sunset, 18*60)
	morningEnd := rise + 150
	if hot {
		morningEnd = rise + 90 // finish before the sun gets strong
	}
	morning := span(rise-30, morningEnd)
	evening := span(set-120, set-15)
	switch method {
	case "sprinkler":
		// Leaves should dry before dark; late afternoon is the fallback, never night.
		return morning, span(set-210, set-120)
	case "flood":
		if hot {
			return evening, morning // less evaporates while it soaks in overnight
		}
	case "drip":
		if hot {
			return morning, span(set-210, set-90)
		}
	}
	return morning, evening
}

func timing(in Input, next []weather.Day) []string {
	var t []string
	switch in.Irrigation {
	case "drip":
		t = append(t, "Run the drip in the early morning, so the roots have water before the heat of the day. On very hot days (37 °C or more) split it: two-thirds at dawn, the rest in the late afternoon. Drip puts back what the crop used the day before, so the soil stays nearly full: a high soil figure with a daily drip run is normal.")
	case "sprinkler":
		t = append(t, "Sprinklers: morning is best, because the leaves dry during the day and that keeps fungal disease down. Avoid midday (much of the spray evaporates or blows away) and night (leaves stay wet for hours).")
	case "flood":
		t = append(t, "Flood early in the morning or in the evening, when less evaporates from the open water. On hot days the evening is better: the water soaks in overnight.")
	case "manual":
		t = append(t, "Water at the base of the plants, early in the morning or in the evening. Don't wet the leaves in strong sun.")
	}
	hot, windy := "", ""
	for _, d := range next {
		if d.TMaxC >= 32 && hot == "" {
			hot = fmt.Sprintf("Hot days ahead (%.0f °C on %s): never water between 10 am and 4 pm. Mulch keeps the soil cooler and saves water.", d.TMaxC, dayName(d.Date, in.Today))
		}
		if in.Irrigation == "sprinkler" && d.WindKmh >= 20 && windy == "" {
			windy = fmt.Sprintf("Windy on %s (up to %.0f km/h): water at dawn when the air is calm.", dayName(d.Date, in.Today), d.WindKmh)
		}
	}
	for _, s := range []string{hot, windy} {
		if s != "" {
			t = append(t, s)
		}
	}
	return t
}

func firstDate(ev []Irrigation) string {
	if len(ev) == 0 {
		return ""
	}
	return ev[0].Date
}

func rainSince(past []weather.Day, start string) float64 {
	t := 0.0
	for _, d := range past {
		if d.Date > start {
			t += d.RainMM
		}
	}
	return t
}

func dayName(date, today string) string {
	switch daysBetween(today, date) {
	case 0:
		return "today"
	case 1:
		return "tomorrow"
	case -1:
		return "yesterday"
	}
	t, err := time.Parse(dateLayout, date)
	if err != nil {
		return date
	}
	return t.Format("Mon 2 Jan")
}

func nextText(w Water, today string) string {
	if len(w.Schedule) > 0 {
		e := w.Schedule[0]
		return fmt.Sprintf("Next watering: %s, %s, %s", dayName(e.Date, today), e.Window, e.How)
	}
	if w.NextDate != "" {
		return fmt.Sprintf("No watering needed in the next 7 days; the next one should be around %s.", dayName(w.NextDate, today))
	}
	return ""
}

func postponeText(p Postpone, today string) string {
	s := fmt.Sprintf("About %.0f mm of rain is expected around %s, so the watering due %s is held back.", p.RainMM, dayName(p.From, today), dayName(p.From, today))
	if p.To != "" {
		s += fmt.Sprintf(" If the rain doesn't come, water on %s as planned.", dayName(p.To, today))
	} else {
		s += " If the rain doesn't come, water the next morning."
	}
	return s
}

func pastRainText(p Postpone, past []weather.Day, start, today string, assumed bool) string {
	big, bigDate := 0.0, ""
	for _, d := range past {
		if d.Date > start && d.RainMM > big {
			big, bigDate = d.RainMM, d.Date
		}
	}
	since := "since the last watering"
	if assumed {
		since = "in the last two weeks"
	}
	s := fmt.Sprintf("%.0f mm of rain %s (most on %s, %.0f mm) refilled the soil. The next watering moved from %s", p.RainMM, since, dayName(bigDate, today), big, dayName(p.From, today))
	if p.To != "" {
		return s + " to " + dayName(p.To, today) + "."
	}
	return s + " to after this week's forecast."
}

func thousands(v float64) string {
	s := fmt.Sprintf("%.0f", math.Round(v))
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	var b strings.Builder
	for i, ch := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(ch)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}
