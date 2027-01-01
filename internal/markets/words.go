package markets

import (
	"regexp"
	"strconv"
	"strings"
)

// claims are words that promise something. They stay only when the farmer used them too: a wrong one can close an account.
var claims = []string{"organic", "pure", "purest", "natural", "naturally", "certified", "approved", "licensed", "fssai", "chemical", "pesticide", "preservative", "healthy", "healthier", "health", "heal", "heals", "healing", "cure", "cures", "immunity", "medicinal",
	"award", "best", "guaranteed", "guarantee", "authentic", "premium", "nutritious", "antioxidant", "antioxidants", "free delivery", "free shipping"}

var (
	sentence = regexp.MustCompile(`[^.!?\n]+[.!?]*\n*`)
	linkish  = regexp.MustCompile(`(?i)https?://|www\.|@[a-z0-9_]{3,}|(?:\+?\d[\s-]?){9,}`)
)

// Honest drops every sentence that claims something the farmer didn't say, or carries a link or a phone number.
func Honest(title, body, said string) (string, string) {
	bad := func(s string) bool {
		if linkish.MatchString(s) {
			return true
		}
		low := strings.ToLower(s)
		for _, c := range claims {
			if (strings.Contains(c, " ") && strings.Contains(low, c) || has(s, c) || strings.Contains(low, "#") && strings.Contains(low, "#"+c)) && !has(said, c) {
				return true
			}
		}
		return false
	}
	if bad(title) {
		title = ""
	}
	var b strings.Builder
	for _, s := range sentence.FindAllString(body, -1) {
		if strings.Contains(s, "#") { // one bad tag doesn't spoil the others
			words := strings.Fields(s)
			kept := words[:0]
			for _, w := range words {
				if !strings.HasPrefix(w, "#") || !badTag(w, said) {
					kept = append(kept, w)
				}
			}
			s = strings.Join(kept, " ") + "\n"
			if b.Len() > 0 && !strings.HasSuffix(b.String(), "\n") {
				s = "\n" + s
			}
		}
		if !bad(s) {
			b.WriteString(s)
		}
	}
	return strings.TrimSpace(title), strings.TrimSpace(b.String())
}

func badTag(tag, said string) bool {
	low := strings.ToLower(tag)
	for _, c := range claims {
		if strings.Contains(low, strings.ReplaceAll(c, " ", "")) && !has(said, c) {
			return true
		}
	}
	return false
}

// Plain makes the words of a listing from the shop's own, for when no agent is set up or until it has answered.
func Plain(m Market, title, description, care, unit string, days int) (string, string) {
	lines := []string{}
	for _, s := range []string{description, care} {
		if s = strings.TrimSpace(s); s != "" {
			lines = append(lines, s)
		}
	}
	if unit != "" {
		lines = append(lines, "Sold by: "+unit+".")
	}
	if days > 0 {
		lines = append(lines, "Keeps about "+strconv.Itoa(days)+" days.")
	}
	switch m.ID {
	case "facebook":
		lines = append(lines, "Collect from the farm. Send a message to order.")
	case "indiamart":
		lines = append(lines, "Ask for the price of a larger quantity.")
	case "instagram":
		lines = append([]string{title}, lines...)
		lines = append(lines, "Send a message to order.")
	}
	if m.ID == "amazon" && unit != "" && !strings.Contains(strings.ToLower(title), strings.ToLower(unit)) {
		title += ", " + unit
	}
	return title, strings.Join(lines, "\n")
}
