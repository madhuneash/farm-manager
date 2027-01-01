package agent

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"time"
)

// The services that can also edit pictures, and the model each does it with. Claude reads pictures but makes none.
var drawers = map[string]string{"openai": "gpt-image-2.6-sunburst", "gemini": "gemini-nano-banana-3"}

const cutOutPrompt = "Remove the background of this product photo and make it fully transparent. Keep the product exactly as it is: same position, size, angle, shape, colours, label and text. Don't redraw, move, crop, tidy or complete it. Leave out everything that isn't the product, such as the table, hands and shadows."

// CanCutOut says whether this client's service can take a background away.
func (c *Client) CanCutOut() bool {
	return c != nil && c.chat != nil && c.chat.cloud != nil && drawers[c.chat.cloud.ID] != ""
}

// CutOut asks the cloud for the product on a see-through background, as a PNG. photo is a square JPEG. It is a paid
// request and counts as one. Only the shape of the answer should be used: these models draw the picture again.
func (c *Client) CutOut(ctx context.Context, photo []byte) ([]byte, error) {
	if !c.CanCutOut() {
		return nil, errors.New("this AI can't edit pictures")
	}
	if err := c.chat.usage.take(time.Now()); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	data, model, got := base64.StdEncoding.EncodeToString(photo), drawers[c.chat.cloud.ID], ""
	if c.chat.cloud.ID == "openai" {
		raw, err := c.chat.call(ctx, http.MethodPost, "/images/edits", map[string]any{"model": model, "prompt": cutOutPrompt, "images": []any{map[string]string{"image_url": "data:image/jpeg;base64," + data}},
			"size": "1024x1024", "quality": "medium", "background": "transparent", "output_format": "png"})
		if err != nil {
			return nil, err
		}
		var out struct {
			Data []struct {
				B64 string `json:"b64_json"`
			} `json:"data"`
		}
		if json.Unmarshal(raw, &out) == nil && len(out.Data) > 0 {
			got = out.Data[0].B64
		}
	} else {
		raw, err := c.chat.call(ctx, http.MethodPost, "/interactions", map[string]any{"model": model, "store": false,
			"input":           []any{map[string]string{"type": "text", "text": cutOutPrompt}, map[string]string{"type": "image", "mime_type": "image/jpeg", "data": data}},
			"response_format": map[string]string{"type": "image", "background": "transparent", "mime_type": "image/png", "aspect_ratio": "1:1"}})
		if err != nil {
			return nil, err
		}
		var out struct {
			Steps []struct {
				Type    string `json:"type"`
				Content []struct {
					Type string `json:"type"`
					Data string `json:"data"`
				} `json:"content"`
			} `json:"steps"`
		}
		if json.Unmarshal(raw, &out) == nil {
			for _, s := range out.Steps {
				for _, p := range s.Content {
					if s.Type == "model_output" && p.Type == "image" && p.Data != "" {
						got = p.Data
					}
				}
			}
		}
	}
	pic, err := base64.StdEncoding.DecodeString(got)
	if err != nil || len(pic) == 0 {
		return nil, errors.New(c.chat.cloud.Name + " gave no picture back")
	}
	return pic, nil
}
