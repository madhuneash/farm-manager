package agent

import (
	"regexp"
	"slices"
	"strings"
)

// A disease that must be reported is the authorities' to treat: the farmer needs to know whom to call, and a dose for
// something else beside it only costs time.

// alwaysReported must be reported in practically every country; reportedWhereRare only where they aren't around all
// the time. Elsewhere, such as foot-and-mouth disease in India, animals are nursed through them.
var (
	alwaysReported    = []string{"bird flu", "avian influenza", "hpai", "newcastle", "ranikhet", "african swine fever", "classical swine fever", "anthrax", "rabies"}
	reportedWhereRare = []string{"foot-and-mouth", "foot and mouth", "lumpy skin", "bluetongue", "peste des petits", "sheep pox", "goat pox", "sheeppox", "goatpox"}
	rareIn            = []string{"GB", "IE", "US", "CA", "AU", "NZ", "JP", "DE", "FR", "NL", "BE", "ES", "IT", "SE", "PL", "DK", "AT", "PT", "FI", "NO", "CH"}
)

// ukLines are the numbers for reporting a suspected disease, from gov.uk/government/collections/notifiable-diseases-in-animals
// and, for Northern Ireland, daera-ni.gov.uk.
var ukLines = []struct{ nation, number string }{{"England", "03000 200 301"}, {"Scotland", "03000 600 704"}, {"Wales", "0300 303 8268"}, {"Northern Ireland", "0300 200 7840"}}

// reportWords are the first step and the warning about medicines, by language.
var reportWords = map[string][3]string{
	"English": {"Report it by phone now: ", "Call your vet or the government's animal health office now. This may be a disease that must be reported by law.",
		"Don't give any medicine before the vet or the authorities have checked the animals."},
	"Tamil": {"இப்போதே தொலைபேசியில் தெரிவிக்கவும்: ", "உங்கள் கால்நடை மருத்துவரை அல்லது அரசு கால்நடை அலுவலகத்தை இப்போதே அழைக்கவும். இது சட்டப்படி தெரிவிக்க வேண்டிய நோயாக இருக்கலாம்.",
		"மருத்துவரோ அதிகாரிகளோ விலங்குகளைப் பரிசோதிக்கும் முன் எந்த மருந்தும் கொடுக்க வேண்டாம்."},
	"Hindi": {"अभी फ़ोन करके सूचना दें: ", "अपने पशु चिकित्सक या सरकारी पशु स्वास्थ्य कार्यालय को अभी फ़ोन करें। यह ऐसी बीमारी हो सकती है जिसकी सूचना देना क़ानूनन ज़रूरी है।",
		"पशु चिकित्सक या अधिकारियों की जाँच से पहले कोई दवा न दें।"},
}

// ukNation is the nation a farm's region names, or "" when it names a county or nothing.
func ukNation(region string) string {
	for _, l := range ukLines {
		if strings.EqualFold(strings.TrimSpace(region), l.nation) {
			return l.nation
		}
	}
	return ""
}

// reportTo is whom to ring: the nation's number, or all four when the farm's nation isn't known. "" outside the UK.
func reportTo(country, region string) string {
	if !strings.EqualFold(country, "GB") {
		return ""
	}
	nation, all := ukNation(region), []string{}
	for _, l := range ukLines {
		if nation == "" || nation == l.nation {
			all = append(all, l.nation+" "+l.number)
		}
	}
	return strings.Join(all, ", ")
}

// mustReport says whether the answer itself takes a disease that must be reported for likely.
func mustReport(out *HelpResult, country string) bool {
	names := alwaysReported
	if slices.Contains(rareIn, strings.ToUpper(country)) {
		names = append(slices.Clone(names), reportedWhereRare...)
	}
	named := func(said string) bool {
		said = strings.ToLower(said)
		return slices.ContainsFunc(names, func(n string) bool { return strings.Contains(said, n) })
	}
	if len(out.Causes) == 0 { // the list was lost: go by the words
		return out.Urgency == "now" && named(out.Summary+" "+out.UrgencyWhy)
	}
	for _, c := range out.Causes {
		if c.Likelihood == "low" {
			continue
		}
		if named(c.English + " " + c.Name) {
			return true
		}
	}
	return false
}

var ukNumber = regexp.MustCompile(`\b03\d{2,3}[ -]?\d{3}[ -]?\d{3,4}\b`)

// reportFirst puts the call first and takes the medicines out when a likely cause must be reported.
func reportFirst(out *HelpResult, req HelpRequest) {
	if !mustReport(out, req.Country) {
		return
	}
	words, ok := reportWords[req.Language]
	if !ok {
		words = reportWords["English"]
	}
	first := words[1]
	if to := reportTo(req.Country, req.Region); to != "" {
		first = words[0] + to + "."
		if nation := ukNation(req.Region); nation != "" { // another nation's number would lose time
			right := strings.TrimPrefix(to, nation+" ")
			fix := func(s string) string {
				return ukNumber.ReplaceAllStringFunc(s, func(n string) string {
					digits := strings.NewReplacer(" ", "", "-", "").Replace(n)
					for _, l := range ukLines {
						if digits == strings.ReplaceAll(l.number, " ", "") {
							return right
						}
					}
					return n
				})
			}
			out.Summary, out.UrgencyWhy = fix(out.Summary), fix(out.UrgencyWhy)
			for i := range out.DoNow {
				out.DoNow[i] = fix(out.DoNow[i])
			}
		}
	}
	out.Urgency = "now"
	out.DoNow = append([]string{first, words[2]}, out.DoNow[:min(len(out.DoNow), 6)]...)
	out.Inorganic, out.Unchecked = []Remedy{}, false
	out.Organic = slices.DeleteFunc(out.Organic, func(r Remedy) bool { return r.Amount != "" || r.Vet })
}
