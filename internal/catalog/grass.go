package catalog

import "regexp"

var (
	hayWords    = regexp.MustCompile(`(?i)\b(hay|haylage|silage|mowing)\b`)
	grassWords  = regexp.MustCompile(`(?i)\b(pastures?|grazing|grassland|meadows?|paddocks?|leys?|lawn|permanent grass|rough grass|grass(es)?|ryegrass|clover)\b`)
	fodderWords = regexp.MustCompile(`(?i)\b(napier|lemon ?grass|vetiver|guinea grass|bajra|co-?[345]|sorghum|sugar ?cane|sweet clover)\b`)
)

// GrassUse says how a field of lasting grass is used: "grazed", "hay", or "" when the crop isn't one. Grass isn't planted
// for one harvest, so it has no harvest date, no sapling stage and no plants to count.
func GrassUse(name string) string {
	switch {
	case fodderWords.MatchString(name): // planted and cut like a crop
		return ""
	case hayWords.MatchString(name):
		return "hay"
	case grassWords.MatchString(name):
		return "grazed"
	}
	return ""
}
