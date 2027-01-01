package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// ---------- Is this a picture of the product? ----------
//
// Protocol: POST {URL}/v1/product-photo with a PhotoCheckRequest, answered with a PhotoCheck.

// PhotoCheckRequest is a product's picture and what it is sold as. Nothing about the farm is sent.
type PhotoCheckRequest struct {
	Title     string `json:"title"`
	Category  string `json:"category"`
	Unit      string `json:"unit"`
	Country   string `json:"country"`
	MediaType string `json:"media_type"`
	Base64    string `json:"base64"`
}

// PhotoCheck is what the agent saw.
type PhotoCheck struct {
	Seen     bool     `json:"photo_seen"`
	Shows    string   `json:"shows"`
	Match    string   `json:"match"` // yes | unsure | no
	Why      string   `json:"why"`
	Compared string   `json:"compared"` // how similar products are shown where they are sold
	Problems []string `json:"problems"`
	Fixes    []string `json:"fixes"` // square | bright | white: what the app can do by itself
	Sources  []Source `json:"sources"`
	Model    string   `json:"model,omitempty"`
}

// PhotoCheckPrompt asks whether a picture shows the product. The reference agent uses it too.
const PhotoCheckPrompt = `You check the picture a small farmer wants to put on a product for sale online, before buyers see it.

First look at the picture and write in "shows" what is really in it, before you think of the product's name. "photo_seen" is true only when you really saw the picture: when no picture reached you, it is false. Then compare it with the product's name and how it is sold. Then look at how two or three similar products are shown where they are sold online, and say in "compared" how this picture differs, in one or two plain sentences.

Answer with ONLY one JSON object, no other text:
{"photo_seen": true, "shows": "a glass jar of pale yellow ghee on a table", "match": "yes|unsure|no", "why": "one short plain sentence",
 "compared": "", "problems": ["one short plain sentence"], "fixes": ["square", "bright", "white"],
 "sources": [{"title": "", "url": ""}]}
"match": "yes" only when the picture clearly shows this product; "no" when it shows something else, another form of it (whole coconuts for coconut oil, a cow for milk), or another seller's brand or watermark; "unsure" when you can't tell, for example butter and ghee in a closed tin.
"problems": what would put a buyer off or break a market's picture rules: blurred, dark, cluttered, words or prices over it, people's faces, a phone number. At most 5.
"fixes": only those that would help: square (trim it to a square), bright (too dark or dull), white (a plain white background, only when the background is already plain).`

// PhotoCheck looks at a product's picture.
func (c *Client) PhotoCheck(ctx context.Context, req PhotoCheckRequest) (PhotoCheck, error) {
	var out PhotoCheck
	if c.chat == nil {
		if err := c.post(ctx, "/v1/product-photo", req, &out); err != nil {
			return out, err
		}
	} else {
		text, model, err := c.chat.complete(ctx, localTools+"\n\n"+PhotoCheckPrompt, fmt.Sprintf("The product: %s. Filed under: %s. Sold by: %s. Country: %s.", strings.TrimSpace(req.Title), req.Category, req.Unit, req.Country),
			"data:"+req.MediaType+";base64,"+req.Base64)
		if err != nil {
			return out, err
		}
		if err := jsonObject(text, &out); err != nil {
			return out, err
		}
		out.Sources = c.chat.verify(ctx, out.Sources, keyWords(req.Title))
		out.Model = c.chat.label() + model
	}
	if !out.Seen || strings.TrimSpace(out.Shows) == "" {
		return PhotoCheck{}, errors.New("the AI model couldn't see the picture")
	}
	out.Match = oneOf(out.Match, "unsure", "yes", "unsure", "no")
	out.Shows, out.Why, out.Compared, out.Model = clip(out.Shows, 300), clip(out.Why, 240), clip(out.Compared, 400), clip(out.Model, 60)
	out.Problems = clipList(out.Problems, 5, 200)
	fixes := []string{}
	for _, f := range []string{"square", "bright", "white"} {
		for _, g := range out.Fixes {
			if strings.EqualFold(strings.TrimSpace(g), f) {
				fixes = append(fixes, f)
				break
			}
		}
	}
	out.Fixes, out.Sources = fixes, Clean(Result{Sources: out.Sources}).Sources
	return out, nil
}
