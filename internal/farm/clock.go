package farm

import (
	"context"
	"time"

	"github.com/madhuneash/farm-manager/internal/geo"
)

// SetZone remembers a farm's time zone (” = its country's usual one), so "today" is the farm's own day
// even when the laptop is abroad or its clock is set to another zone.
func (s *Store) SetZone(farmID, zone, country string) {
	if zone == "" {
		zone = geo.Zone(country)
	}
	if old, ok := s.zones.Load(farmID); ok && old.(*time.Location).String() == zone {
		return
	}
	if l, ok := geo.Location(zone); ok {
		s.zones.Store(farmID, l)
	}
}

// LoadZones reads every farm's time zone; called at start-up. Later changes arrive with each request.
func (s *Store) LoadZones(ctx context.Context) error {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, timezone, country FROM farms`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, zone, country string
		if err := rows.Scan(&id, &zone, &country); err != nil {
			return err
		}
		s.SetZone(id, zone, country)
	}
	return rows.Err()
}

// NowAt is the time on the farm's own clock.
func (s *Store) NowAt(farmID string) time.Time {
	if l, ok := s.zones.Load(farmID); ok {
		return s.Now().In(l.(*time.Location))
	}
	return s.Now()
}

// In gives t as the farm's own clock shows it.
func (s *Store) In(farmID string, t time.Time) time.Time {
	if l, ok := s.zones.Load(farmID); ok {
		return t.In(l.(*time.Location))
	}
	return t
}

func (s *Store) today(farmID string) string { return s.NowAt(farmID).Format(dateLayout) }

// Today is the farm's date, YYYY-MM-DD.
func (s *Store) Today(farmID string) string { return s.today(farmID) }
