package places

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// PinURL is India Post's public PIN code list (free, no key).
var PinURL = "https://api.postalpincode.in/pincode/"

// Office is a post office, which in the country is usually a village, under an Indian PIN code.
type Office struct {
	Name     string `json:"name"`
	Taluk    string `json:"taluk"`
	District string `json:"district"`
	State    string `json:"state"`
	Pin      string `json:"pin"`
}

var pinCode = regexp.MustCompile(`^[1-9][0-9]{5}$`)

// IsPin reports whether text is an Indian PIN code (6 digits, spaces allowed: "613 204").
func IsPin(text string) (string, bool) {
	p := strings.ReplaceAll(strings.TrimSpace(text), " ", "")
	return p, pinCode.MatchString(p)
}

// PinOffices lists the villages and towns under a PIN code.
func PinOffices(ctx context.Context, pin string) ([]Office, error) {
	pin, ok := IsPin(pin)
	if !ok {
		return nil, errors.New("a PIN code has 6 digits")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, PinURL+pin, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "farm-manager (open source)")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("the PIN code list didn't answer: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the PIN code list answered %d", resp.StatusCode)
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var out []struct {
		Offices []struct {
			Name, Block, District, State, Pincode string
		} `json:"PostOffice"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, errors.New("the PIN code list sent an answer the app couldn't read")
	}
	list := []Office{}
	for _, r := range out {
		for _, o := range r.Offices {
			taluk := o.Block
			if strings.EqualFold(taluk, "NA") {
				taluk = ""
			}
			list = append(list, Office{Name: o.Name, Taluk: taluk, District: o.District, State: o.State, Pin: o.Pincode})
		}
	}
	return list, nil
}
