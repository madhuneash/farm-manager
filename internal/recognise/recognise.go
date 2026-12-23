// Package recognise runs the photo recogniser (recogniser/recognise.py): small models trained only on photos of
// sick and healthy animals and crops. It runs on this computer, for one question at a time, and holds no memory
// between questions.
package recognise

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Match is one thing a photo may show. Name is a disease or pest, "healthy", or "other" when the photo isn't of
// the sort the model knows.
type Match struct {
	Kind  string  `json:"kind"`
	Name  string  `json:"name"`
	Score float64 `json:"score"` // 0–1
}

// Client starts the recogniser.
type Client struct{ python, script, model string }

// New checks that everything the recogniser needs is there.
func New(python, script, model string) (*Client, error) {
	for _, p := range []string{python, script, filepath.Join(model, "model.safetensors")} {
		if _, err := os.Stat(p); err != nil {
			return nil, fmt.Errorf("the photo recogniser needs %s", p)
		}
	}
	return &Client{python, script, model}, nil
}

var kinds = []struct {
	kind  string
	words []string
}{
	{"cattle", []string{"cow", "cattle", "buffalo", "bull", "ox"}},
	{"chicken", []string{"chicken", "hen", "broiler", "layer"}},
	{"coconut", []string{"coconut"}},
	{"banana", []string{"banana", "plantain"}},
	{"chilli", []string{"chilli", "chili"}},
	{"groundnut", []string{"groundnut", "peanut"}},
	{"sugarcane", []string{"sugarcane"}},
	{"blackgram", []string{"blackgram", "urad"}},
	{"brinjal", []string{"brinjal", "eggplant", "aubergine"}},
}

// Kinds returns the models that know the named animals or crops.
func Kinds(names ...string) []string {
	out := []string{}
	for _, k := range kinds {
		if knows(k.words, names) {
			out = append(out, k.kind)
		}
	}
	return out
}

func knows(words, names []string) bool {
	for _, n := range names {
		n = strings.ReplaceAll(strings.ToLower(n), "black gram", "blackgram")
		for _, f := range strings.FieldsFunc(n, func(r rune) bool { return r < 'a' || r > 'z' }) {
			for _, w := range words {
				if f == w || f == w+"s" || f == w+"es" {
					return true
				}
			}
		}
	}
	return false
}

// Look names what the photos (JPEG, PNG or WebP, base64) may show, likeliest first for each kind.
func (c *Client) Look(ctx context.Context, kinds, images []string) ([]Match, error) {
	if len(kinds) == 0 || len(images) == 0 {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	in, err := json.Marshal(map[string]any{"kinds": kinds, "images": images})
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, c.python, "-X", "utf8", c.script, c.model)
	var out, problem bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(in), &out, &problem
	if err := cmd.Run(); err != nil {
		lines := strings.Split(strings.TrimSpace(problem.String()), "\n")
		return nil, fmt.Errorf("photo recogniser: %w: %s", err, lines[len(lines)-1])
	}
	var got []Match
	if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &got); err != nil {
		return nil, fmt.Errorf("photo recogniser: %w", err)
	}
	return got, nil
}
