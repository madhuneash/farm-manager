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

func (s *Server) planFarm(ctx context.Context, f account.Farm, args map[string]any, out map[string]any) error {
	animals, err := planAnimals(str(args, "animals"))
	if err != nil {
		return err
	}
	unit := farm.AreaUnits[str(args, "unit")]
	minor := math.Pow10(geo.MinorDigits(f.Currency))
	in := farm.PlanInput{AreaM2: float64(num(args, "area", 0)) * unit, Road: str(args, "road"), Coastal: str(args, "near_sea") == "yes", Animals: animals,
		BuildRate: int64(math.Round(float64(num(args, "rate_sq_ft", 0)) * minor / farm.AreaUnits["sqft"]))}
	p, err := s.Farms.PlanFor(ctx, f.ID, f.Country, in)
	if err != nil {
		return err
	}
	for i := range p.Blocks { // where each stands is for the drawing
		p.Blocks[i].Icon = ""
	}
	out["plan"] = map[string]any{"land_m2": p.Totals.SiteM2, "east_west_m": p.EastWestM, "north_south_m": p.NorthSouthM, "sides_guessed": p.Assumed,
		"all_asked_for_fits": p.Fits, "animals": p.Animals, "buildings": p.Blocks, "totals": p.Totals, "direction": p.Direction, "distances_to_keep": p.Keep, "steps": p.Steps, "about": p.Note}
	if p.Totals.BuildMinor > 0 {
		out["building_cost"] = map[string]any{"currency": f.Currency, "amount": moneyFor(f).v(p.Totals.BuildMinor)}
	}
	return nil
}
