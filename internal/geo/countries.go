// Package geo maps countries to their default currency, units and languages.
package geo

import "sort"

// Country is the default setup for farms in one country. Users can change any of it.
type Country struct {
	Code      string   `json:"code"` // ISO 3166-1 alpha-2
	Name      string   `json:"name"`
	Currency  string   `json:"currency"` // ISO 4217
	Units     string   `json:"units"`    // metric | imperial
	Languages []string `json:"languages"`
}

var countries = []Country{
	{"AE", "United Arab Emirates", "AED", "metric", []string{"en", "ar"}},
	{"AR", "Argentina", "ARS", "metric", []string{"es"}},
	{"AU", "Australia", "AUD", "metric", []string{"en"}},
	{"BD", "Bangladesh", "BDT", "metric", []string{"bn", "en"}},
	{"BR", "Brazil", "BRL", "metric", []string{"pt"}},
	{"BT", "Bhutan", "BTN", "metric", []string{"en"}},
	{"BW", "Botswana", "BWP", "metric", []string{"en"}},
	{"CA", "Canada", "CAD", "metric", []string{"en", "fr"}},
	{"CL", "Chile", "CLP", "metric", []string{"es"}},
	{"CM", "Cameroon", "XAF", "metric", []string{"fr", "en"}},
	{"CN", "China", "CNY", "metric", []string{"zh"}},
	{"CO", "Colombia", "COP", "metric", []string{"es"}},
	{"DE", "Germany", "EUR", "metric", []string{"de"}},
	{"DK", "Denmark", "DKK", "metric", []string{"da"}},
	{"EG", "Egypt", "EGP", "metric", []string{"ar"}},
	{"ES", "Spain", "EUR", "metric", []string{"es"}},
	{"ET", "Ethiopia", "ETB", "metric", []string{"am", "en"}},
	{"FJ", "Fiji", "FJD", "metric", []string{"en"}},
	{"FR", "France", "EUR", "metric", []string{"fr"}},
	{"GB", "United Kingdom", "GBP", "metric", []string{"en"}},
	{"GH", "Ghana", "GHS", "metric", []string{"en"}},
	{"ID", "Indonesia", "IDR", "metric", []string{"id"}},
	{"IE", "Ireland", "EUR", "metric", []string{"en"}},
	{"IN", "India", "INR", "metric", []string{"en", "ta", "hi", "te", "kn", "ml", "mr", "bn"}},
	{"IT", "Italy", "EUR", "metric", []string{"it"}},
	{"JP", "Japan", "JPY", "metric", []string{"ja"}},
	{"KE", "Kenya", "KES", "metric", []string{"en", "sw"}},
	{"KH", "Cambodia", "KHR", "metric", []string{"km"}},
	{"KR", "South Korea", "KRW", "metric", []string{"ko"}},
	{"LK", "Sri Lanka", "LKR", "metric", []string{"si", "ta", "en"}},
	{"MA", "Morocco", "MAD", "metric", []string{"ar", "fr"}},
	{"MM", "Myanmar", "MMK", "metric", []string{"my"}},
	{"MW", "Malawi", "MWK", "metric", []string{"en"}},
	{"MX", "Mexico", "MXN", "metric", []string{"es"}},
	{"MY", "Malaysia", "MYR", "metric", []string{"ms", "en", "ta"}},
	{"MZ", "Mozambique", "MZN", "metric", []string{"pt"}},
	{"NG", "Nigeria", "NGN", "metric", []string{"en"}},
	{"NL", "Netherlands", "EUR", "metric", []string{"nl"}},
	{"NP", "Nepal", "NPR", "metric", []string{"ne", "en"}},
	{"NZ", "New Zealand", "NZD", "metric", []string{"en"}},
	{"PE", "Peru", "PEN", "metric", []string{"es"}},
	{"PH", "Philippines", "PHP", "metric", []string{"en", "tl"}},
	{"PK", "Pakistan", "PKR", "metric", []string{"ur", "en"}},
	{"PL", "Poland", "PLN", "metric", []string{"pl"}},
	{"PT", "Portugal", "EUR", "metric", []string{"pt"}},
	{"RW", "Rwanda", "RWF", "metric", []string{"rw", "en", "fr"}},
	{"SA", "Saudi Arabia", "SAR", "metric", []string{"ar"}},
	{"SG", "Singapore", "SGD", "metric", []string{"en", "zh", "ms", "ta"}},
	{"SN", "Senegal", "XOF", "metric", []string{"fr"}},
	{"TH", "Thailand", "THB", "metric", []string{"th"}},
	{"TR", "Türkiye", "TRY", "metric", []string{"tr"}},
	{"TZ", "Tanzania", "TZS", "metric", []string{"sw", "en"}},
	{"UG", "Uganda", "UGX", "metric", []string{"en", "sw"}},
	{"US", "United States", "USD", "imperial", []string{"en", "es"}},
	{"VN", "Vietnam", "VND", "metric", []string{"vi"}},
	{"ZA", "South Africa", "ZAR", "metric", []string{"en", "af", "zu"}},
	{"ZM", "Zambia", "ZMW", "metric", []string{"en"}},
	{"ZW", "Zimbabwe", "USD", "metric", []string{"en"}},
}

// minorDigits lists currencies whose minor unit is not 2 digits (ISO 4217).
var minorDigits = map[string]int{
	"JPY": 0, "KRW": 0, "VND": 0, "CLP": 0, "UGX": 0, "RWF": 0, "XAF": 0, "XOF": 0,
	"KWD": 3, "BHD": 3, "OMR": 3, "JOD": 3,
}

// Currencies that can be chosen even if they are not any listed country's default.
var extraCurrencies = []string{"CHF", "SEK", "NOK", "HKD", "TWD", "QAR", "KWD", "BHD", "OMR", "JOD", "ILS"}

// Countries returns all countries sorted by name.
func Countries() []Country {
	out := make([]Country, len(countries))
	copy(out, countries)
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Lookup finds a country by code.
func Lookup(code string) (Country, bool) {
	for _, c := range countries {
		if c.Code == code {
			return c, true
		}
	}
	return Country{}, false
}

// Currencies returns every selectable currency code, sorted.
func Currencies() []string {
	set := map[string]bool{}
	for _, c := range countries {
		set[c.Currency] = true
	}
	for _, c := range extraCurrencies {
		set[c] = true
	}
	out := make([]string, 0, len(set))
	for c := range set {
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}

// ValidCurrency reports whether code is a selectable currency.
func ValidCurrency(code string) bool {
	for _, c := range Currencies() {
		if c == code {
			return true
		}
	}
	return false
}

// MinorDigits returns how many decimal places the currency uses (2 for most).
func MinorDigits(currency string) int {
	if d, ok := minorDigits[currency]; ok {
		return d
	}
	return 2
}
