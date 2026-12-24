package assistant

import (
	"context"
	"math"
	"strconv"
	"strings"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/catalog"
	"github.com/madhuneash/farm-manager/internal/farm"
	"github.com/madhuneash/farm-manager/internal/geo"
)

func (s *Server) sheds(ctx context.Context, f account.Farm, out map[string]any) error {
	places, err := s.Farms.ListLocations(ctx, f.ID)
	if err != nil {
		return err
	}
	if canSeeMoney(f) {
		if err := s.Farms.AddPlaceMoney(ctx, f.ID, f.Currency, places); err != nil {
			return err
		}
	}
	m := moneyFor(f)
	list := []any{}
	for _, l := range places {
		o := map[string]any{"code": l.Code, "name": l.Name, "kind": l.Kind, "for": l.SpeciesID, "animals_now": l.Count, "living_there": l.Living, "notes": l.Notes}
		if l.LengthM > 0 {
			o["size_m"] = strconv.FormatFloat(l.LengthM, 'f', -1, 64) + " x " + strconv.FormatFloat(l.WidthM, 'f', -1, 64)
			o["open_yard_m2"] = l.OpenM2
		}
		if l.Limit > 0 {
			o["room_for"], o["crowded"] = l.Limit, l.State == "over"
		}
		if l.Invested != nil {
			o["invested"], o["running_costs"] = m.v(*l.Invested), m.v(*l.Running)
		}
		list = append(list, o)
	}
	out["currency"], out["sheds"] = f.Currency, list
	return nil
}

// planAnimals reads "cow 5, chicken broiler 500, quail".
func planAnimals(text string) ([]farm.PlanAnimal, error) {
	out := []farm.PlanAnimal{}
	for _, part := range strings.Split(strings.ToLower(text), ",") {
		words := strings.Fields(part)
		if len(words) == 0 {
			continue
		}
		var a farm.PlanAnimal
		for _, w := range words {
			if n, err := strconv.Atoi(w); err == nil && n >= 0 {
				a.Count = n
				continue
			}
			one := strings.TrimSuffix(w, "s")
			if _, ok := catalog.Get(w); ok {
				a.SpeciesID = w
			} else if _, ok := catalog.Get(one); ok {
				a.SpeciesID = one
			} else {
				a.Purpose = one
			}
		}
		if a.SpeciesID == "" {
			return nil, farm.Invalid("which animal is %q? Use a species id such as cow, goat or chicken", strings.TrimSpace(part))
		}
		out = append(out, a)
	}
	return out, nil
}

// planLand reads pieces of land such as "rect 120x80; L 100x80 cut 40x30 ne; triangle 60,70,80; sides 100,80,110,75 diagonal 130".
func planLand(text string, metres float64) ([]farm.LandPiece, error) {
	out := []farm.LandPiece{}
	for _, part := range strings.Split(strings.ToLower(text), ";") {
		words := strings.Fields(strings.NewReplacer("x", " ", "×", " ", ",", " ").Replace(part))
		if len(words) == 0 {
			continue
		}
		l, n := farm.LandPiece{Shape: "rect"}, []float64{}
		for _, w := range words {
			if v, err := strconv.ParseFloat(w, 64); err == nil {
				n = append(n, v*metres)
				continue
			}
			switch w {
			case "l":
				l.Shape = "l"
			case "triangle":
				l.Shape = "triangle"
			case "sides":
				l.Shape = "quad"
			case "ne", "nw", "se", "sw":
				l.Corner = w
			case "rect", "cut", "diagonal":
			default:
				return nil, farm.Invalid("can't read the land %q: use rect, L, triangle or sides with numbers", strings.TrimSpace(part))
			}
		}
		need := map[string]int{"rect": 2, "l": 4, "triangle": 3, "quad": 4}[l.Shape]
		if len(n) != need && !(l.Shape == "quad" && len(n) == 5) {
			return nil, farm.Invalid("%q needs %d lengths", strings.TrimSpace(part), need)
		}
		switch l.Shape {
		case "rect", "l":
			l.EastWestM, l.NorthSouthM = n[0], n[1]
			if l.Shape == "l" {
				l.CutEWM, l.CutNSM = n[2], n[3]
			}
		case "triangle":
			l.Sides = n
		case "quad":
			l.Sides = n[:4]
			if len(n) == 5 {
				l.DiagonalM = n[4]
			}
		}
		out = append(out, l)
	}
	return out, nil
}

func (s *Server) planFarm(ctx context.Context, f account.Farm, args map[string]any, out map[string]any) error {
	animals, err := planAnimals(str(args, "animals"))
	if err != nil {
		return err
	}
	metres := 0.3048
	if str(args, "land_unit") == "m" {
		metres = 1
	}
	pieces, err := planLand(str(args, "land"), metres)
	if err != nil {
		return err
	}
	unit := farm.AreaUnits[str(args, "unit")]
	if len(pieces) == 0 && (num(args, "area", 0) == 0 || unit == 0) {
		return farm.Invalid("give the land, or its area with the unit")
	}
	minor := math.Pow10(geo.MinorDigits(f.Currency))
	in := farm.PlanInput{Pieces: pieces, AreaM2: float64(num(args, "area", 0)) * unit, Road: str(args, "road"), Coastal: str(args, "near_sea") == "yes", Animals: animals,
		BuildRate: int64(math.Round(float64(num(args, "rate_sq_ft", 0)) * minor / farm.AreaUnits["sqft"]))}
	p, err := s.Farms.PlanFor(ctx, f.ID, f.Country, in)
	if err != nil {
		return err
	}
	for i := range p.Blocks { // where each stands is for the drawing
		p.Blocks[i].Icon = ""
	}
	out["plan"] = map[string]any{"land_m2": p.Totals.SiteM2, "pieces": p.Pieces, "shape_guessed": p.Assumed,
		"all_asked_for_fits": p.Fits, "land_needed_for_all_m2": p.NeedsM2, "instead": p.Instead, "animals": p.Animals, "buildings": p.Blocks, "totals": p.Totals, "direction": p.Direction, "distances_to_keep": p.Keep, "steps": p.Steps, "about": p.Note}
	if p.Totals.BuildMinor > 0 {
		out["building_cost"] = map[string]any{"currency": f.Currency, "amount": moneyFor(f).v(p.Totals.BuildMinor)}
	}
	return nil
}

func (s *Server) planBreeding(f account.Farm, args map[string]any, out map[string]any) error {
	p, err := farm.BreedingFor(f.Country, f.Region, farm.BreedingInput{Kind: str(args, "animal"), Sell: num(args, "sell", 0), Per: str(args, "per"), FemalesPerMale: num(args, "females_per_male", 0),
		SaleDays: 7 * num(args, "sale_weeks", 0), EggsYear: float64(num(args, "eggs_a_year", 0)), HatchPct: float64(num(args, "hatch_percent", 0)), LossPct: float64(num(args, "loss_percent", 0))})
	if err != nil {
		return err
	}
	out["plan"] = map[string]any{"animal": p.Kind.Name, "figures_used": p.Input, "parents": p.Parents, "each_month_and_week": p.Cycle, "room": p.Spaces, "stages_of_life": p.Stages,
		"month_by_month": p.Months, "totals": p.Totals, "vaccines_before_sale": p.Vaccines, "other_needs": p.Kind.Needs, "steps": p.Steps, "tip": p.Kind.Note, "about": p.Note}
	return nil
}

// breedingAnimals are the names the tool takes.
func breedingAnimals() []string {
	var out []string
	for _, k := range catalog.Breeding().Kinds {
		out = append(out, k.Species)
	}
	return out
}
