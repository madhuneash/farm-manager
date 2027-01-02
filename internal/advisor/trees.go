package advisor

import (
	"fmt"
	"math"
	"strings"
)

// Trees are watered and fed one by one, by their age, not by the land between them.

const coconutWaterSource = "https://agritech.tnau.ac.in/horticulture/horti_pcrops_coconut_watermgnt.html"
const coconutFeedSource = "https://agritech.tnau.ac.in/horticulture/horti_pcrops_coconut_manuring.html"

// grownTimber is the age in years from which a timber tree that lives on rain is left to find its own water.
const grownTimber = 3

func (in Input) years() float64 {
	if in.PlantedOn == "" || in.PlantedOn > in.Today {
		return 0
	}
	return float64(daysBetween(in.PlantedOn, in.Today)) / 365.25
}

func (in Input) coconut() bool {
	n := strings.ToLower(in.CropName + " " + in.Crop.Name)
	return in.Tree && (strings.Contains(n, "coconut") || strings.Contains(n, "thennai") || strings.Contains(n, "thengai"))
}

// basinM2 is the ground watered round one tree: a circle of 1 m radius at planting, growing to 2 m in eight years.
func (in Input) basinM2() float64 {
	r := 1 + math.Min(1, in.years()/8)
	return math.Pi * r * r
}

// wateredM2 is the ground that watering wets.
func (in Input) wateredM2() float64 {
	if in.Tree && in.Trees > 0 {
		return math.Min(in.AreaM2, float64(in.Trees)*in.basinM2())
	}
	return in.AreaM2
}

// coconutLitres is what one palm needs a day by drip, from its fifth year: the university's figures for the drier,
// eastern side of Tamil Nadu. Younger palms get a part of it by age; no figure is published for them.
func coconutLitres(date string, years float64) float64 {
	full := 50.0
	if len(date) >= 7 {
		if m := date[5:7]; m >= "03" && m <= "09" {
			full = 80
		}
	}
	return full * math.Min(1, math.Max(0.2, years/5))
}

func ageText(days int) string {
	plural := func(n int, w string) string {
		if n == 1 {
			return "1 " + w
		}
		return fmt.Sprintf("%d %ss", n, w)
	}
	switch y, m := days*4/1461, days%1461*12/365%12; {
	case days < 60:
		return plural(days, "day")
	case y == 0:
		return plural(days*12/365, "month")
	case y >= 5 || m == 0:
		return plural(y, "year")
	default:
		return plural(y, "year") + " " + plural(m, "month")
	}
}

// treeStage names where a tree is: a yearly crop's stages mean nothing for it.
func treeStage(in Input, day int, was Stage) Stage {
	s := Stage{Index: 1, Name: "Growing", Kc: was.Kc, Tip: "Keep a weed-free ring round each tree, mulch it, and look for pests every month."}
	first := in.FirstYield
	switch {
	case day < 365:
		s.Index, s.Name, s.Tip = 0, "Sapling", "The first year decides: water in dry weeks, shade and stake where needed, and replace the ones that die."
	case first > 0 && day < first:
		s.DaysLeft = first - day
	case first > 0 && in.Timber:
		s.Index, s.Name, s.Tip = 2, "Ready to cut", "Old enough to cut. It can stand and gain weight until the price is right; ask whether a felling permit is needed."
	case first > 0:
		s.Index, s.Name, s.Tip = 2, "Bearing", "Feed it every year, water it in the dry months and pick on time."
	}
	if first > 0 {
		s.ProgressPct = round(math.Min(100, float64(day)/float64(first)*100), 0)
	}
	return s
}

// coconutDoses is the university's yearly feed for a palm, in two halves: June–July and December–January.
func coconutDoses(in Input, f Fertilizer) Fertilizer {
	type feed struct{ manure, urea, phosphate, potash float64 }
	full, years := feed{50, 1.3, 2, 2}, in.years()
	per := feed{10, 0.308, 0.5, 0.48}
	if years >= 1 {
		k := math.Min(1, math.Floor(years)*0.25)
		per = feed{full.manure * math.Max(0.4, k), full.urea * k, full.phosphate * k, full.potash * k}
	}
	trees := float64(in.Trees)
	if trees == 0 {
		f.Notes = append(f.Notes, "Say how many trees there are to get the amounts for all of them. These are for one tree.")
		trees = 1
	}
	f.NeedKg = [3]float64{round(per.urea*0.43*trees, 2), round(per.phosphate*0.16*trees, 2), round(per.potash*0.6*trees, 2)}
	f.Notes = append(f.Notes, "Amounts are the state agricultural university's for each palm by its age. Spread them in a ring 1.8 m from the trunk on moist soil, fork in and water. A soil test can change them. Source: "+coconutFeedSource)
	how := "Spread in a ring 1.8 m round each palm on moist soil, fork in lightly and water."
	year := in.Today[:4]
	for _, half := range []struct{ from, until, label string }{{"-01-01", "-01-31", "December–January half"}, {"-06-15", "-07-31", "June–July half"}, {"-12-01", "-12-31", "December–January half"}} {
		d := Dose{Key: "palm-" + year + half.from, Date: year + half.from, Label: half.label, Day: daysBetween(in.PlantedOn, year+half.from)}
		if half.from == "-01-01" {
			d.Key = "palm-" + fmt.Sprint(atoi(year)-1) + "-12-01" // the same half as last December's
		}
		if d.Date < in.PlantedOn {
			continue
		}
		if in.Method != "inorganic" && half.from == "-06-15" {
			d.Items = append(d.Items, Item{Name: "Compost or well-rotted farmyard manure", Kg: round(per.manure*trees, 1), Organic: true, FromFarm: hasAny(in, "cow", "buffalo", "goat", "sheep"), How: how})
		}
		if in.Method != "organic" {
			d.Items = append(d.Items, Item{Name: "Urea (46-0-0)", Kg: round(per.urea/2*trees, 2), How: how}, Item{Name: "Super phosphate (16% P)", Kg: round(per.phosphate/2*trees, 2), How: how}, Item{Name: "Muriate of potash (0-0-60)", Kg: round(per.potash/2*trees, 2), How: how})
		} else {
			d.Items = append(d.Items, Item{Name: "Neem cake", Kg: round(2.5*math.Min(1, per.urea/1.3)*trees, 1), Organic: true, How: how}, Item{Name: "Wood ash or coir-pith compost, for potash", Kg: round(5*math.Min(1, per.potash/2)*trees, 1), Organic: true, How: how})
		}
		switch {
		case in.DoneDoses[d.Key]:
			d.Status = "done"
		case in.Today < d.Date:
			d.Status = "upcoming"
		case in.Today <= year+half.until:
			d.Status = "due"
		default:
			d.Status = "missed"
		}
		f.Doses = append(f.Doses, d)
	}
	return f
}

func atoi(v string) (n int) { fmt.Sscan(v, &n); return n }

// grassStage is for pasture and hay meadows: they stay for years and are never "ready to harvest".
func grassStage(in Input) Stage {
	if in.Grass == "hay" {
		return Stage{Index: 2, Name: "Hay meadow", Kc: 0.9, Tip: "Keep animals off while it grows up for hay. Cut in a dry spell as the grass comes into flower, and log each cut as a harvest."}
	}
	return Stage{Index: 2, Name: "Grazed pasture", Kc: 0.85, Tip: "Move the animals on before the grass is eaten short, and let it grow back before they return. Look for poisonous weeds such as ragwort."}
}
