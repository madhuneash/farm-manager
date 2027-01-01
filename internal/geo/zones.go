package geo

import (
	"time"
	_ "time/tzdata" // Windows has no time zone files of its own
)

// zones is the usual time zone of each country; for countries spanning several it is the most populous
// one, which the farmer can change.
var zones = map[string]string{
	"AE": "Asia/Dubai", "AR": "America/Argentina/Buenos_Aires", "AU": "Australia/Sydney", "BD": "Asia/Dhaka", "BR": "America/Sao_Paulo",
	"BT": "Asia/Thimphu", "BW": "Africa/Gaborone", "CA": "America/Toronto", "CL": "America/Santiago", "CM": "Africa/Douala",
	"CN": "Asia/Shanghai", "CO": "America/Bogota", "DE": "Europe/Berlin", "DK": "Europe/Copenhagen", "EG": "Africa/Cairo",
	"ES": "Europe/Madrid", "ET": "Africa/Addis_Ababa", "FJ": "Pacific/Fiji", "FR": "Europe/Paris", "GB": "Europe/London",
	"GH": "Africa/Accra", "ID": "Asia/Jakarta", "IE": "Europe/Dublin", "IN": "Asia/Kolkata", "IT": "Europe/Rome", "JP": "Asia/Tokyo",
	"KE": "Africa/Nairobi", "KH": "Asia/Phnom_Penh", "KR": "Asia/Seoul", "LK": "Asia/Colombo", "MA": "Africa/Casablanca",
	"MM": "Asia/Yangon", "MW": "Africa/Blantyre", "MX": "America/Mexico_City", "MY": "Asia/Kuala_Lumpur", "MZ": "Africa/Maputo",
	"NG": "Africa/Lagos", "NL": "Europe/Amsterdam", "NP": "Asia/Kathmandu", "NZ": "Pacific/Auckland", "PE": "America/Lima",
	"PH": "Asia/Manila", "PK": "Asia/Karachi", "PL": "Europe/Warsaw", "PT": "Europe/Lisbon", "RW": "Africa/Kigali", "SA": "Asia/Riyadh",
	"SG": "Asia/Singapore", "SN": "Africa/Dakar", "TH": "Asia/Bangkok", "TR": "Europe/Istanbul", "TZ": "Africa/Dar_es_Salaam",
	"UG": "Africa/Kampala", "US": "America/New_York", "VN": "Asia/Ho_Chi_Minh", "ZA": "Africa/Johannesburg", "ZM": "Africa/Lusaka",
	"ZW": "Africa/Harare",
}

// spans lists countries with more than one time zone, where the device's own is the better first guess.
var spans = map[string]bool{"AR": true, "AU": true, "BR": true, "CA": true, "CL": true, "ES": true, "ID": true, "MX": true, "NZ": true, "PT": true, "US": true}

// Zone is the time zone a farm in this country starts with.
func Zone(country string) string { return zones[country] }

// Spans says whether the country has more than one time zone.
func Spans(country string) bool { return spans[country] }

// Location turns a zone name into a clock; ok is false for an unknown name.
func Location(name string) (*time.Location, bool) {
	if name == "" || name == "Local" {
		return nil, false
	}
	l, err := time.LoadLocation(name)
	return l, err == nil
}

// others are further names and zones of a country, so that a device's own zone tells where it is.
var others = map[string]string{"Asia/Calcutta": "IN", "Asia/Katmandu": "NP", "Asia/Rangoon": "MM", "Asia/Saigon": "VN", "Asia/Dacca": "BD",
	"America/Chicago": "US", "America/Denver": "US", "America/Los_Angeles": "US", "America/Phoenix": "US", "America/Anchorage": "US", "Pacific/Honolulu": "US",
	"America/Vancouver": "CA", "America/Edmonton": "CA", "America/Winnipeg": "CA", "America/Halifax": "CA", "America/Buenos_Aires": "AR",
	"Australia/Melbourne": "AU", "Australia/Brisbane": "AU", "Australia/Perth": "AU", "Australia/Adelaide": "AU", "Australia/Darwin": "AU", "Australia/Hobart": "AU",
	"America/Manaus": "BR", "America/Fortaleza": "BR", "America/Bahia": "BR", "America/Cuiaba": "BR", "Asia/Makassar": "ID", "Asia/Jayapura": "ID",
	"America/Tijuana": "MX", "America/Monterrey": "MX", "America/Cancun": "MX", "Atlantic/Canary": "ES", "Atlantic/Azores": "PT"}

// Zones names the country of each time zone, for a first guess from the device's clock.
func Zones() map[string]string {
	out := make(map[string]string, len(zones)+len(others))
	for country, z := range zones {
		out[z] = country
	}
	for z, country := range others {
		out[z] = country
	}
	return out
}
