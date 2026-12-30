package shop

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Provider takes payments. The shop only trusts what Check or Webhook returns, never the customer's browser.
type Provider interface {
	Name() string
	// Start opens a payment and returns the provider's id for it and what the page needs to show it.
	Start(ctx context.Context, order, currency string, amount int64) (ref string, page map[string]any, err error)
	// Check verifies what the page sent back after paying.
	Check(ctx context.Context, ref string, form map[string]string) (Paid, error)
	// Webhook verifies and reads a message from the provider. ok is false for messages that don't matter.
	Webhook(h http.Header, body []byte) (eventID string, p Paid, ok bool, err error)
	// Refund gives money back. key makes a repeat harmless.
	Refund(ctx context.Context, paymentRef, key string, amount int64) (refundRef string, err error)
}

// Paid is a payment the provider confirmed, or said failed.
type Paid struct {
	Ref, Payment, Method, Currency string
	Amount                         int64
	Failed                         bool
	Reason                         string
}

var errSignature = errors.New("the payment message is not genuine")

// Sandbox is the test payment page: no money moves.
type Sandbox struct{}

func (Sandbox) Name() string { return "sandbox" }

func (Sandbox) Start(_ context.Context, order, currency string, amount int64) (string, map[string]any, error) {
	return "test_" + newToken()[:24], map[string]any{"provider": "sandbox"}, nil
}

func (Sandbox) Check(_ context.Context, ref string, form map[string]string) (Paid, error) {
	p := Paid{Ref: ref, Payment: "testpay_" + strings.TrimPrefix(ref, "test_"), Method: "Test payment", Amount: -1}
	if form["result"] != "paid" {
		p.Failed, p.Reason = true, "The test payment was set to fail"
	}
	return p, nil
}

func (Sandbox) Webhook(http.Header, []byte) (string, Paid, bool, error) {
	return "", Paid{}, false, errSignature
}

func (Sandbox) Refund(_ context.Context, _, key string, _ int64) (string, error) {
	return "testrefund_" + key, nil
}

// Razorpay takes UPI, cards and netbanking in India.
type Razorpay struct {
	KeyID, KeySecret, WebhookSecret string
	URL                             string // https://api.razorpay.com unless testing
	HTTP                            *http.Client
}

func (r *Razorpay) Name() string { return "razorpay" }

func (r *Razorpay) call(ctx context.Context, method, path string, in any, header map[string]string, out any) error {
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	base := r.URL
	if base == "" {
		base = "https://api.razorpay.com"
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, body)
	if err != nil {
		return err
	}
	req.SetBasicAuth(r.KeyID, r.KeySecret)
	req.Header.Set("Content-Type", "application/json")
	for k, v := range header {
		req.Header.Set(k, v)
	}
	c := r.HTTP
	if c == nil {
		c = &http.Client{Timeout: 20 * time.Second}
	}
	res, err := c.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	if res.StatusCode >= 300 {
		var e struct {
			Error struct {
				Description string `json:"description"`
			} `json:"error"`
		}
		_ = json.Unmarshal(raw, &e)
		return fmt.Errorf("razorpay answered %d: %s", res.StatusCode, clip(e.Error.Description, 200))
	}
	return json.Unmarshal(raw, out)
}

func (r *Razorpay) Start(ctx context.Context, order, currency string, amount int64) (string, map[string]any, error) {
	var out struct {
		ID string `json:"id"`
	}
	err := r.call(ctx, "POST", "/v1/orders", map[string]any{"amount": amount, "currency": currency, "receipt": order, "payment_capture": 1}, nil, &out)
	if err == nil && out.ID == "" {
		err = errors.New("razorpay gave no order id")
	}
	return out.ID, map[string]any{"provider": "razorpay", "key": r.KeyID, "order_id": out.ID, "amount": amount, "currency": currency}, err
}

func sign(secret, msg string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(msg))
	return hex.EncodeToString(m.Sum(nil))
}

func same(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

type rzPayment struct {
	ID       string `json:"id"`
	OrderID  string `json:"order_id"`
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
	Status   string `json:"status"`
	Method   string `json:"method"`
	Error    string `json:"error_description"`
}

func (p rzPayment) paid() Paid {
	return Paid{Ref: p.OrderID, Payment: p.ID, Method: p.Method, Currency: p.Currency, Amount: p.Amount, Failed: p.Status == "failed", Reason: p.Error}
}

// ErrPending is a payment that was made but not yet settled: the webhook will tell.
var ErrPending = errors.New("the payment is still being confirmed")

func (r *Razorpay) Check(ctx context.Context, ref string, form map[string]string) (Paid, error) {
	id := form["razorpay_payment_id"]
	if id == "" || !same(form["razorpay_signature"], sign(r.KeySecret, ref+"|"+id)) {
		return Paid{}, errSignature
	}
	var p rzPayment
	if err := r.call(ctx, "GET", "/v1/payments/"+url.PathEscape(id), nil, nil, &p); err != nil {
		return Paid{}, err
	}
	if p.OrderID != ref {
		return Paid{}, errSignature
	}
	if p.Status != "captured" && p.Status != "failed" {
		return Paid{}, ErrPending
	}
	return p.paid(), nil
}

func (r *Razorpay) Webhook(h http.Header, body []byte) (string, Paid, bool, error) {
	if r.WebhookSecret == "" || !same(h.Get("X-Razorpay-Signature"), sign(r.WebhookSecret, string(body))) {
		return "", Paid{}, false, errSignature
	}
	var e struct {
		Event   string `json:"event"`
		Payload struct {
			Payment struct {
				Entity rzPayment `json:"entity"`
			} `json:"payment"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(body, &e); err != nil {
		return "", Paid{}, false, err
	}
	p := e.Payload.Payment.Entity
	id := h.Get("X-Razorpay-Event-Id")
	if id == "" {
		id = e.Event + ":" + p.ID
	}
	return id, p.paid(), (e.Event == "payment.captured" || e.Event == "payment.failed") && p.OrderID != "", nil
}

func (r *Razorpay) Refund(ctx context.Context, payment, key string, amount int64) (string, error) {
	var out struct {
		ID string `json:"id"`
	}
	err := r.call(ctx, "POST", "/v1/payments/"+url.PathEscape(payment)+"/refund", map[string]any{"amount": amount, "receipt": key}, map[string]string{"X-Refund-Idempotency": key}, &out)
	return out.ID, err
}
