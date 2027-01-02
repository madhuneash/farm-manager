package shop

import (
	"fmt"
	"sort"
	"strings"

	"github.com/madhuneash/farm-manager/internal/farm"
)

// Indian states by the number a GSTIN starts with.
var gstStates = map[string]string{"01": "Jammu and Kashmir", "02": "Himachal Pradesh", "03": "Punjab", "04": "Chandigarh", "05": "Uttarakhand", "06": "Haryana", "07": "Delhi", "08": "Rajasthan", "09": "Uttar Pradesh",
	"10": "Bihar", "11": "Sikkim", "12": "Arunachal Pradesh", "13": "Nagaland", "14": "Manipur", "15": "Mizoram", "16": "Tripura", "17": "Meghalaya", "18": "Assam", "19": "West Bengal", "20": "Jharkhand", "21": "Odisha",
	"22": "Chhattisgarh", "23": "Madhya Pradesh", "24": "Gujarat", "26": "Dadra and Nagar Haveli and Daman and Diu", "27": "Maharashtra", "29": "Karnataka", "30": "Goa", "31": "Lakshadweep", "32": "Kerala", "33": "Tamil Nadu",
	"34": "Puducherry", "35": "Andaman and Nicobar Islands", "36": "Telangana", "37": "Andhra Pradesh", "38": "Ladakh"}

// taxes adds up the tax inside an order's prices, and knows how it is split on paper.
type taxes struct {
	country string
	papers  bool   // registered for GST, so the papers follow its rules
	between bool   // the buyer is in another state: one tax (IGST) instead of two halves
	place   string // where the supply is made
	total   int64
	byRate  map[int64]int64
	net     int64 // the taxed goods, without their tax
}

func stateCode(name string) string {
	plain := func(v string) string {
		return strings.ReplaceAll(strings.ReplaceAll(strings.ToLower(v), "&", "and"), " ", "")
	}
	for code, n := range gstStates {
		if plain(n) == plain(name) {
			return code
		}
	}
	return map[string]string{"orissa": "21", "pondicherry": "34", "tn": "33", "newdelhi": "07"}[plain(name)]
}

func taxFor(sh Shop, o *Order) *taxes {
	t := &taxes{country: sh.Country, byRate: map[int64]int64{}}
	no := strings.TrimSpace(sh.Settings.TaxNumber)
	if sh.Country != "IN" || len(no) < 2 {
		return t
	}
	t.papers = true
	home := no[:2]
	to := home // collected at the farm
	if o.Mode == "delivery" {
		if c := stateCode(o.Address.Region); c != "" {
			to = c
		}
	}
	t.between = to != home
	if n := gstStates[to]; n != "" {
		t.place = n + " (" + to + ")"
	}
	return t
}

// add takes in one amount, and says what tax is in it. A farm with no GST number can't charge the tax, so none is shown.
func (t *taxes) add(amount int64, bp int64, money func(int64) string) string {
	if bp <= 0 || t.country == "IN" && !t.papers {
		return ""
	}
	n := amount - round(float64(amount)*10000/float64(10000+bp))
	t.total += n
	t.net += amount - n
	t.byRate[bp] += n
	return fmt.Sprintf("%g%%: %s on %s", float64(bp)/100, money(n), money(amount-n))
}

func (t *taxes) title(plain, taxed, exempt string) string {
	switch {
	case !t.papers && (t.total == 0 || t.country == "IN"):
		return plain
	case t.total == 0:
		return exempt
	}
	return taxed
}

func (t *taxes) sums(goods int64, money func(int64) string) [][2]string {
	if t.total == 0 {
		return nil
	}
	if !t.papers {
		return [][2]string{{"Tax included", money(t.total)}}
	}
	out := [][2]string{{"Taxable value", money(t.net)}}
	if exempt := goods - t.net - t.total; exempt > 0 {
		out = append(out, [2]string{"Without GST", money(exempt)})
	}
	var rates []int64
	for bp := range t.byRate {
		rates = append(rates, bp)
	}
	sort.Slice(rates, func(a, b int) bool { return rates[a] < rates[b] })
	for _, bp := range rates {
		n := t.byRate[bp]
		if t.between {
			out = append(out, [2]string{fmt.Sprintf("IGST %g%%", float64(bp)/100), money(n)})
			continue
		}
		out = append(out, [2]string{fmt.Sprintf("CGST %g%%", float64(bp)/200), money(n / 2)}, [2]string{fmt.Sprintf("SGST %g%%", float64(bp)/200), money(n - n/2)})
	}
	return out
}

// creditPaper turns an order's invoice into one of its credit notes.
func (s *Service) creditPaper(v invoice, sh Shop, o *Order, number string, t *taxes) (invoice, error) {
	money := func(n int64) string { return paperMoney(n, o.Currency) }
	for _, c := range o.Credits {
		if c.Number != number {
			continue
		}
		v.Title, v.Number, v.Date, v.Against, v.Paid = "Credit note", c.Number, niceDate(c.On), o.Invoice, ""
		for _, l := range c.Lines {
			x := invoiceLine{Title: l.Title, Qty: l.Qty, Total: money(l.Amount)}
			for _, i := range o.Items {
				if i.ID == l.ItemID {
					x.Unit, x.HSN, x.Tax = i.sizedWeight(" · "), codeFor(sh, i.HSN), t.add(l.Amount, i.TaxBP, money)
					if x.Price = money(i.Price); i.Rate > 0 {
						x.Price = money(i.Rate) + "/kg"
					}
				}
			}
			v.Lines = append(v.Lines, x)
		}
		v.Sums = append(t.sums(c.Amount, money), [2]string{"Total", money(c.Amount)}, [2]string{"Reason", c.Reason})
		return v.withCode()
	}
	return v, farm.ErrNotFound
}

// Usual codes of the goods farms sell. The farmer can change them: an accountant has the last word.
var hsnByCategory = map[string]string{"dairy": "0401", "eggs": "0407", "honey": "0409", "ornamental": "0301", "fish": "0302", "puppies": "0106", "plants": "0602", "compost": "3101", "poultry": "0105", "produce": "0709"}

var hsnByWord = []struct{ word, code string }{{"coconut oil", "1513"}, {"ghee", "0405"}, {"butter", "0405"}, {"curd", "0403"}, {"paneer", "0406"}, {"cheese", "0406"}, {"copra", "1203"}, {"coir", "5305"}, {"coconut", "0801"},
	{"cashew", "0801"}, {"banana", "0803"}, {"mango", "0804"}, {"guava", "0804"}, {"pineapple", "0804"}, {"papaya", "0807"}, {"melon", "0807"}, {"orange", "0805"}, {"lemon", "0805"}, {"lime", "0805"}, {"grape", "0806"},
	{"sugarcane", "1212"}, {"jaggery", "1701"}, {"turmeric", "0910"}, {"ginger", "0910"}, {"pepper", "0904"}, {"cardamom", "0908"}, {"dried chil", "0904"}, {"tomato", "0702"}, {"onion", "0703"}, {"garlic", "0703"}, {"potato", "0701"},
	{"cabbage", "0704"}, {"cauliflower", "0704"}, {"carrot", "0706"}, {"radish", "0706"}, {"cucumber", "0707"}, {"bean", "0708"}, {"tapioca", "0714"}, {"cassava", "0714"}, {"yam", "0714"}, {"rice", "1006"}, {"paddy", "1006"},
	{"wheat", "1001"}, {"maize", "1005"}, {"millet", "1008"}, {"sorghum", "1007"}, {"groundnut", "1202"}, {"sesame", "1207"}, {"cotton", "5201"}, {"coffee", "0901"}, {"tea", "0902"},
	{"teak", "4403"}, {"eucalyptus", "4403"}, {"casuarina", "4403"}, {"mahogany", "4403"}, {"sandalwood", "4403"}, {"timber", "4403"}, {"firewood", "4401"}, {"flower", "0603"}, {"rose", "0603"}, {"jasmine", "0603"}, {"marigold", "0603"}}

func usualHSN(category, title, species string) string {
	if category == "livestock" {
		switch species {
		case "cow", "buffalo", "cattle":
			return "0102"
		case "pig":
			return "0103"
		case "goat", "sheep":
			return "0104"
		}
		return "0106"
	}
	if category == "meat" {
		switch species {
		case "goat", "sheep":
			return "0204"
		case "pig":
			return "0203"
		case "cow", "buffalo":
			return "0201"
		}
		return "0207"
	}
	if category == "produce" || category == "field" || category == "dairy" || category == "other" {
		t := " " + strings.ToLower(title)
		for _, w := range hsnByWord {
			if strings.Contains(t, " "+w.word) {
				return w.code
			}
		}
	}
	return hsnByCategory[category]
}
