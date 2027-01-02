// Package markets knows the online markets a farmer can sell on besides the farm's own website: what each takes, how an
// account is set up, and how something is posted there. The rules here are fixed. The AI agent may add to them or make them
// stricter for one product, but it can never turn a "no" into a "yes".
package markets

import "strings"

// Answers, from the best to the worst.
const (
	Yes   = "yes"
	Check = "check" // allowed only in some cases, or the rule isn't clear: the farmer checks first
	No    = "no"
)

// Market is one place to sell.
type Market struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Icon   string   `json:"icon"`
	About  string   `json:"about"`
	How    string   `json:"how"`  // how a post gets there
	Open   string   `json:"open"` // the page where a listing is made
	Need   []string `json:"need"`
	Steps  []Step   `json:"steps"`
	Link   []Step   `json:"connect,omitempty"` // how to let Farm Manager post by itself
	Keys   []Key    `json:"keys,omitempty"`
	TitleN int      `json:"title_max"`
	BodyN  int      `json:"body_max"`
}

// Step is one step of setting up an account. The farmer does it: nobody else can prove who they are.
type Step struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	URL  string `json:"url,omitempty"`
}

// Key is one of the codes the farmer copies from the market to connect it.
type Key struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

const (
	srcAmazonFood = "https://sell.amazon.in/sell-online/product-categories/grocery"
	srcAmazonOpen = "https://sell.amazon.in/seller-blog/amazon-seller-registration"
	srcMartRules  = "https://help.indiamart.com/knowledge-base/indiamart-product-approval-guidelines/"
	srcMartOpen   = "https://help.indiamart.com/knowledge-base/create-free-catalog/"
	srcFacebook   = "https://www.facebook.com/help/130910837313345"
	srcMeta       = "https://transparency.meta.com/policies/community-standards/restricted-goods-services/"
)

// All lists the markets in the order they are shown.
var All = []Market{
	{ID: "amazon", Name: "Amazon", Icon: "📦", About: "Buyers pay on Amazon and it can collect the parcel. Best for packed goods that keep.",
		How: "With your account connected, Farm Manager checks the product with Amazon and you post it with one press. Without it, you paste the details into Seller Central.", Open: "https://sellercentral.amazon.in/product-search",
		Need: []string{"GST number, or the PAN and enrolment number Amazon accepts for small sellers", "Bank account in the same name", "FSSAI registration for anything eaten", "Phone number and email"},
		Steps: []Step{{"papers", "Keep your GST or PAN, bank details and, for food, your FSSAI number ready.", ""}, {"open", "Press Start selling, then sign in or make an account with your phone number.", srcAmazonOpen},
			{"tax", "Enter your GST number and upload its certificate. Amazon says checking it can take up to 72 hours.", srcAmazonOpen}, {"store", "Choose a store name and give the address parcels are collected from.", ""},
			{"ship", "Choose Easy Ship if Amazon should collect, or Self Ship if you send parcels yourself.", ""}, {"bank", "Add the bank account you want to be paid into.", ""},
			{"barcode", "No barcode on your product? Ask for a GTIN exemption in Seller Central's help before you list it.", "https://sell.amazon.in/seller-blog/how-to-get-a-product-id-for-selling-on-amazon"}},
		Link: []Step{{"plan", "You need Amazon's Professional selling plan, and to sign in as the account's main user.", ""}, {"apply", "In Seller Central open Apps and Services, then Develop Apps, and register as a private developer for your own account. Ask for the Product Listing role. Amazon decides, and doesn't say how long that takes.", "https://sellercentral.amazon.in/"},
			{"app", "Once approved, add a new app client there with the Product Listing role. View its LWA credentials: that is the client identifier and client secret.", ""}, {"allow", "Choose Authorize app beside it. That gives the refresh token.", ""},
			{"id", "Your merchant token is in Settings, Account Info.", ""}},
		Keys:   []Key{{"seller_id", "Merchant token"}, {"client_id", "Client identifier"}, {"client_secret", "Client secret"}, {"refresh_token", "Refresh token"}},
		TitleN: 150, BodyN: 1800},
	{ID: "indiamart", Name: "IndiaMART", Icon: "🏭", About: "Shops and traders ask for a price, and you agree the sale by phone. Best for bulk.",
		How: "Farm Manager prepares the details; you paste them into your seller page.", Open: "https://seller.indiamart.com/",
		Need: []string{"Mobile number for a one-time code", "Email and business address", "GST number, if you have one", "At least 3 products with photos of 1000 by 1000 pixels or more"},
		Steps: []Step{{"papers", "Choose at least 3 products and take clear photos on a plain background.", srcMartRules}, {"open", "Press Sell on IndiaMART and confirm your mobile number with the code it sends.", srcMartOpen},
			{"about", "Enter your name, farm name, email, address and, if you have one, GST number.", srcMartOpen}, {"first", "Add your first 3 products. IndiaMART checks them before they show.", ""}},
		TitleN: 100, BodyN: 1500},
	{ID: "facebook", Name: "Facebook Marketplace", Icon: "🏘️", About: "People near you message you and collect. Best for fresh produce and plants.",
		How: "Farm Manager prepares the details; you paste them into the Marketplace form. Facebook lets only its partners post by software.", Open: "https://www.facebook.com/marketplace/create/item",
		Need: []string{"Your own Facebook account", "A place to meet buyers"},
		Steps: []Step{{"open", "Sign in to your own Facebook account and open Marketplace.", "https://www.facebook.com/marketplace"}, {"rules", "Read what can't be sold: no animals, and nothing made from animals.", srcFacebook},
			{"business", "Facebook says sellers acting as a business in India may be restricted on Marketplace. A free Facebook Page for the farm is the safer place to post often.", "https://www.facebook.com/policies_center/commerce"}},
		TitleN: 99, BodyN: 1500},
	{ID: "instagram", Name: "Instagram", Icon: "📷", About: "A photo post that brings buyers to you by message or to your website.",
		How: "With your account connected, one press posts it. Without it, the phone opens Instagram with the photo ready and the words copied.", Open: "https://www.instagram.com/",
		Need: []string{"The Instagram app on your phone", "At least one good photo"},
		Steps: []Step{{"open", "Install Instagram and make an account in the farm's name.", ""}, {"pro", "In Settings, switch to a professional account and choose Business. It is free.", ""},
			{"contact", "Add your phone number and website to the profile, because buyers can't pay inside a post.", ""}},
		Link: []Step{{"app", "Sign in to Meta for Developers with your Facebook account and create an app for managing messages and content on Instagram.", "https://developers.facebook.com/apps/"}, {"token", "Open Instagram, API setup with Instagram login, add your own account and choose Generate token.", "https://developers.facebook.com/docs/instagram-platform/instagram-api-with-instagram-login/get-started"},
			{"paste", "Paste the token here. It lasts 60 days, and Farm Manager renews it before it ends.", ""}},
		Keys:   []Key{{"token", "Access token"}},
		TitleN: 100, BodyN: 2000},
}

// Get finds a market.
func Get(id string) (Market, bool) {
	for _, m := range All {
		if m.ID == id {
			return m, true
		}
	}
	return Market{}, false
}

// Kinds of product. The market rules go by these.
var Kinds = []string{"farm_animal", "pet", "animal_fresh", "animal_packed", "animal_other", "fresh", "packed_food", "flowers", "plant", "seed", "craft", "soil", "feed", "timber", "remedy", "unknown"}

// Product is what the rules need to know. Nothing in it is about the farm.
type Product struct {
	Name     string `json:"name"`
	Category string `json:"category"` // the shop's
	Made     bool   `json:"made"`     // dried, pressed, ground ... after the harvest
	Days     int    `json:"days"`     // how long it keeps; 0 = not known, or doesn't go off
}

// Verdict is one market's answer for a product.
type Verdict struct {
	Market string `json:"market"`
	Answer string `json:"answer"`
	Why    string `json:"why"`
	Source string `json:"source,omitempty"`
	Agent  bool   `json:"agent,omitempty"` // the agent made it stricter
}

func has(name string, words ...string) bool {
	f := " " + strings.Join(strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return !(r >= 'a' && r <= 'z') }), " ") + " "
	for _, w := range words {
		if strings.Contains(f, " "+w+" ") || strings.Contains(f, " "+w+"s ") {
			return true
		}
	}
	return false
}

// KindOf tells what kind of product it is from the shop's category and the words in its name.
func KindOf(p Product) string {
	switch p.Category {
	case "puppies", "ornamental":
		return "pet"
	case "livestock", "poultry":
		return "farm_animal"
	case "eggs", "meat", "fish":
		return "animal_fresh"
	case "honey":
		return "animal_packed"
	case "dairy":
		if has(p.Name, "ghee", "milk powder") {
			return "animal_packed"
		}
		return "animal_fresh"
	}
	n := p.Name
	switch {
	case has(n, "puppy", "puppies", "kitten", "guppy", "koi"):
		return "pet"
	case has(n, "fingerling", "for stocking"):
		return "farm_animal"
	case has(n, "chick", "goat", "calf", "cow", "buffalo", "sheep", "rabbit", "hen", "rooster", "duck", "quail") && !has(n, "manure", "dung", "feed", "compost"):
		return "farm_animal"
	case has(n, "egg", "milk", "curd", "paneer", "butter", "meat", "mutton", "chicken", "fish") && !has(n, "manure", "feed", "coconut milk", "plant", "eggplant"):
		return "animal_fresh"
	case has(n, "honey", "ghee", "bee pollen"):
		return "animal_packed"
	case has(n, "beeswax", "wool", "leather", "hide", "feather", "bone"):
		return "animal_other"
	}
	if p.Category == "plants" {
		return "plant"
	}
	switch {
	case has(n, "oil cake", "straw", "fodder", "bran", "silage", "hay", "feed"):
		return "feed"
	case p.Category == "compost" || has(n, "pith", "cocopeat", "compost", "manure", "neem cake", "husk chip", "coco chip", "dung"):
		return "soil"
	case has(n, "timber", "log", "firewood", "pole", "sandalwood", "sanders"):
		return "timber"
	case has(n, "neem oil", "aloe vera gel", "medicinal", "medicine", "ayurvedic", "dried herb", "essential oil"):
		return "remedy"
	case has(n, "coir", "fibre", "fiber", "rope", "mat", "basket", "plate", "shell", "husk", "broom", "cotton", "yarn") && !has(n, "in the shell"):
		return "craft"
	case has(n, "seedling", "sapling", "sucker", "cutting", "cuttings", "grafted plant", "young plant", "plant in a pot", "rhizome", "rhizomes"):
		return "plant"
	case has(n, "jackfruit seed"):
		return "fresh"
	case has(n, "to plant", "for sowing", "seed"):
		return "seed"
	case has(n, "flower", "garland", "stem") && !has(n, "banana flower", "banana stem", "cauliflower"):
		return "flowers"
	case has(n, "oil", "powder", "copra", "dried", "dry", "jaggery", "pickle", "flour", "chip", "rice", "dal", "spice", "kernel", "roasted", "groundnut", "grain", "pulse", "jam", "vinegar", "desiccated"):
		return "packed_food"
	case p.Category == "field":
		if has(n, "sugarcane", "paddy", "wheat", "maize", "sorghum", "millet", "mustard", "cotton") {
			return "fresh"
		}
		return "timber"
	case p.Category == "produce" && p.Made:
		return "packed_food"
	case p.Category == "produce", p.Category == "bundle":
		return "fresh"
	}
	return "unknown"
}

type rule struct{ answer, why, source string }

const unclear = "No rule was found for this. Check before you list it."

var rules = map[string]map[string]rule{
	"amazon": {
		"farm_animal": {No, "We found no way to sell live animals on Amazon.", ""}, "pet": {No, "We found no way to sell live animals on Amazon.", ""},
		"animal_fresh": {No, "Amazon takes only food that keeps for 3 months or more without a fridge.", srcAmazonFood}, "fresh": {No, "Amazon takes only food that keeps for 3 months or more without a fridge.", srcAmazonFood},
		"animal_packed": {Yes, "Packed and labelled, with your FSSAI number.", srcAmazonFood}, "packed_food": {Yes, "Packed and labelled, with your FSSAI number.", srcAmazonFood},
		"animal_other": {Check, unclear, ""}, "flowers": {No, "Fresh flowers don't last the journey.", ""}, "plant": {Check, "Live plants may need approval first. Ask Amazon before you list them.", ""},
		"seed": {Check, "Seeds for sowing need a seed licence, and Amazon may ask for it.", ""}, "craft": {Yes, "An ordinary packed product.", ""}, "soil": {Yes, "Packed in sealed bags. Selling it as a fertiliser can need a licence.", ""},
		"feed": {Check, unclear, ""}, "timber": {Check, "Heavy to send, and some woods need forest papers.", ""}, "remedy": {Check, "Anything sold as a medicine or a pesticide needs a licence.", ""}},
	"indiamart": {
		"farm_animal": {Check, "IndiaMART bans pet animals and doesn't say about farm animals. Ask them first.", srcMartRules}, "pet": {No, "IndiaMART doesn't allow pet animals.", srcMartRules},
		"animal_fresh": {Yes, "Sold by enquiry, so agree on delivery with the buyer.", ""}, "fresh": {Yes, "Good for bulk buyers.", ""}, "animal_packed": {Yes, "Good for bulk buyers.", ""}, "packed_food": {Yes, "Good for bulk buyers.", ""},
		"animal_other": {Yes, "Good for bulk buyers.", ""}, "flowers": {Yes, "Good for florists and traders nearby.", ""}, "plant": {Yes, "Good for nurseries and bulk buyers.", ""}, "seed": {Check, "Seeds for sowing need a seed licence.", ""},
		"craft": {Yes, "Good for bulk buyers.", ""}, "soil": {Yes, "Good for nurseries and bulk buyers.", ""}, "feed": {Yes, "Good for other farmers and feed shops.", ""}, "timber": {Check, "Felling and moving some trees needs forest papers.", ""},
		"remedy": {Check, "Anything sold as a medicine or a pesticide needs a licence.", ""}},
	"facebook": {
		"farm_animal": {No, "Facebook Marketplace doesn't allow animals.", srcFacebook}, "pet": {No, "Facebook Marketplace doesn't allow animals.", srcFacebook},
		"animal_fresh": {No, "Facebook Marketplace doesn't allow animal products.", srcFacebook}, "animal_packed": {No, "Facebook Marketplace doesn't allow animal products.", srcFacebook}, "animal_other": {No, "Facebook Marketplace doesn't allow animal products.", srcFacebook},
		"fresh": {Yes, "Good for buyers nearby.", ""}, "packed_food": {Yes, "Good for buyers nearby.", ""}, "flowers": {Yes, "Good for buyers nearby.", ""}, "plant": {Yes, "Good for buyers nearby.", ""}, "seed": {Check, "Seeds for sowing need a seed licence.", ""},
		"craft": {Yes, "Good for buyers nearby.", ""}, "soil": {Yes, "Good for gardeners nearby.", ""}, "feed": {Yes, "Good for other farmers nearby.", ""}, "timber": {Check, "Felling and moving some trees needs forest papers.", ""},
		"remedy": {No, "Facebook doesn't allow medicines or health claims.", srcFacebook}},
	"instagram": {
		"farm_animal": {Check, "Posts about selling livestock seem to be allowed, but a post can still be taken down.", srcMeta}, "pet": {Check, "Only an established business may post pets for sale.", srcMeta},
		"animal_fresh": {Yes, "Say how buyers can order and collect.", srcMeta}, "animal_packed": {Yes, "Say how buyers can order.", ""}, "animal_other": {Check, unclear, srcMeta}, "fresh": {Yes, "Say how buyers can order and collect.", ""},
		"packed_food": {Yes, "Say how buyers can order.", ""}, "flowers": {Yes, "Say how buyers can order and collect.", ""}, "plant": {Yes, "Say how buyers can order.", ""}, "seed": {Check, "Seeds for sowing need a seed licence.", ""},
		"craft": {Yes, "Say how buyers can order.", ""}, "soil": {Yes, "Say how buyers can order.", ""}, "feed": {Yes, "Say how buyers can order.", ""}, "timber": {Check, "Felling and moving some trees needs forest papers.", ""},
		"remedy": {Check, "Don't promise that it cures anything.", srcMeta}},
}

// Judge gives the fixed answer of every market in a country for a kind of product.
func Judge(kind string, days int, country string) []Verdict {
	out := []Verdict{}
	for _, m := range For(country) {
		r := ruleFor(m.ID, kind, country)
		if india(country) && m.ID == "amazon" && (kind == "packed_food" || kind == "animal_packed") && days > 0 && days < 90 {
			r = rule{No, "It keeps for less than 3 months, and Amazon takes only food that keeps longer.", srcAmazonFood}
		}
		out = append(out, Verdict{Market: m.ID, Answer: r.answer, Why: r.why, Source: r.source})
	}
	return out
}

func rank(a string) int {
	switch a {
	case Yes:
		return 0
	case No:
		return 2
	}
	return 1
}

// Stricter joins two sets of answers, keeping the worse one for each market. The agent's can only ever add caution.
func Stricter(fixed, agent []Verdict) []Verdict {
	out := append([]Verdict{}, fixed...)
	for i := range out {
		for _, a := range agent {
			if a.Market == out[i].Market && rank(a.Answer) > rank(out[i].Answer) {
				a.Agent = true
				out[i] = a
			}
		}
	}
	return out
}
