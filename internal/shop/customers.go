package shop

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/madhuneash/farm-manager/internal/farm"
	"github.com/madhuneash/farm-manager/internal/password"
)

const (
	sessionFor = 30 * 24 * time.Hour
	resetFor   = time.Hour
)

// Errors the website shows as they are.
var (
	ErrLogin  = errors.New("wrong email or password")
	ErrTaken  = errors.New("an account with this email already exists: sign in instead")
	ErrSignIn = errors.New("please sign in")
)

// Customer is someone who shops on the website. They have no access to the farm.
type Customer struct {
	ID          string   `json:"id"`
	FarmID      string   `json:"-"`
	Email       string   `json:"email"`
	Name        string   `json:"name"`
	Phone       string   `json:"phone"`
	Address     *Address `json:"address"`
	Billing     *Address `json:"billing"` // null: the same
	HasPassword bool     `json:"has_password"`
	verified    bool
}

// Address is where an order goes, and what its invoice shows.
type Address struct {
	Name     string `json:"name,omitempty"` // who is there, when not the customer
	Phone    string `json:"phone,omitempty"`
	Line1    string `json:"line1"`
	Line2    string `json:"line2"`
	City     string `json:"city"`
	Region   string `json:"region"`
	Postcode string `json:"postcode"`
}

func (s *Service) customer(ctx context.Context, q queryer, where string, args ...any) (Customer, string, error) {
	var c Customer
	var pw string
	var a Address
	var bill string
	err := q.QueryRowContext(ctx, `SELECT c.id,c.farm_id,c.email,c.name,c.phone,c.email_verified,c.password_hash,COALESCE(a.line1,''),COALESCE(a.line2,''),COALESCE(a.city,''),COALESCE(a.region,''),COALESCE(a.postcode,''),COALESCE(a.name,''),COALESCE(a.phone,''),COALESCE(a.billing,'')
		FROM shop_customers c LEFT JOIN shop_addresses a ON a.customer_id=c.id WHERE `+where, args...).
		Scan(&c.ID, &c.FarmID, &c.Email, &c.Name, &c.Phone, &c.verified, &pw, &a.Line1, &a.Line2, &a.City, &a.Region, &a.Postcode, &a.Name, &a.Phone, &bill)
	if errors.Is(err, sql.ErrNoRows) {
		err = farm.ErrNotFound
	}
	if err != nil {
		return c, pw, err
	}
	k, err := s.dataKey(ctx, q, c.FarmID, c.ID, false)
	if err == nil {
		err = openAll(k, "shop_customers", c.ID, "email", &c.Email, "name", &c.Name, "phone", &c.Phone)
	}
	if err == nil {
		err = openAll(k, "shop_addresses", c.ID, addressParts(&a, &bill)...)
	}
	if err != nil {
		return c, pw, err
	}
	c.HasPassword = pw != ""
	if a.Line1 != "" {
		c.Address = &a
	}
	if bill != "" {
		err = json.Unmarshal([]byte(bill), &c.Billing)
	}
	return c, pw, err
}

func hashPassword(pw string) (string, error) {
	if len(pw) < 8 {
		return "", farm.Invalid("the password must be at least 8 characters")
	}
	if len(pw) > 72 {
		return "", farm.Invalid("the password must be 72 characters or fewer")
	}
	return password.Hash(pw)
}

// Register makes an account with a password.
func (s *Service) Register(ctx context.Context, farmID, email, name, pw string) (Customer, error) {
	v, err := s.open()
	if err != nil {
		return Customer{}, err
	}
	email, err = cleanEmail(email)
	if err != nil {
		return Customer{}, err
	}
	if name = clip(name, 80); name == "" {
		return Customer{}, farm.Invalid("enter your name")
	}
	h, err := hashPassword(pw)
	if err != nil {
		return Customer{}, err
	}
	id := farm.NewID()
	err = s.Farms.Tx(ctx, func(tx *sql.Tx) error {
		return s.addCustomer(ctx, tx, farmID, id, v.Find(farmID, email), email, name, h, false)
	})
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			err = ErrTaken
		}
		return Customer{}, err
	}
	c, _, err := s.customer(ctx, s.DB, `c.id=?`, id)
	return c, err
}

// addCustomer writes a new customer, encrypted with a key of their own.
func (s *Service) addCustomer(ctx context.Context, tx *sql.Tx, farmID, id, find, email, name, pwHash string, verified bool) error {
	k, err := s.dataKey(ctx, tx, farmID, id, true)
	if err != nil {
		return err
	}
	if err := sealAll(k, "shop_customers", id, "email", &email, "name", &name); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO shop_customers(id,farm_id,email,email_find,email_verified,name,password_hash,created_at) VALUES (?,?,?,?,?,?,?,?)`,
		id, farmID, email, find, verified, name, pwHash, s.Now().UTC().Format(time.RFC3339))
	return err
}

// byEmail finds a customer by the fingerprint of their email.
func (s *Service) byEmail(ctx context.Context, q queryer, farmID, email string) (Customer, string, error) {
	v, err := s.open()
	if err != nil {
		return Customer{}, "", err
	}
	find := v.Find(farmID, strings.TrimSpace(email))
	if find == "" {
		return Customer{}, "", farm.ErrNotFound
	}
	return s.customer(ctx, q, `c.farm_id=? AND c.email_find=?`, farmID, find)
}

// Login checks a password.
func (s *Service) Login(ctx context.Context, farmID, email, typed string) (Customer, error) {
	c, pw, err := s.byEmail(ctx, s.DB, farmID, email)
	if errors.Is(err, farm.ErrNotFound) || err == nil && pw == "" {
		password.Pretend(typed)
		return Customer{}, ErrLogin
	}
	if err != nil {
		return Customer{}, err
	}
	ok, old := password.Check(pw, typed)
	if !ok {
		return Customer{}, ErrLogin
	}
	if old { // from before Argon2id: now is the only time it can be replaced
		h, err := password.Hash(typed)
		if err != nil {
			return Customer{}, err
		}
		if _, err := s.DB.ExecContext(ctx, `UPDATE shop_customers SET password_hash=? WHERE id=? AND password_hash=?`, h, c.ID, pw); err != nil {
			return Customer{}, err
		}
	}
	return c, nil
}

// NewSession signs a customer in and returns the cookie's token.
func (s *Service) NewSession(ctx context.Context, customerID string) (string, error) {
	t := newToken()
	_, err := s.DB.ExecContext(ctx, `INSERT INTO shop_sessions(token_hash,customer_id,expires_ms) VALUES (?,?,?)`, hash(t), customerID, s.Now().Add(sessionFor).UnixMilli())
	return t, err
}

// SignedIn returns the customer a token belongs to.
func (s *Service) SignedIn(ctx context.Context, farmID, token string) (Customer, error) {
	if token == "" {
		return Customer{}, ErrSignIn
	}
	c, _, err := s.customer(ctx, s.DB, `c.farm_id=? AND c.id=(SELECT customer_id FROM shop_sessions WHERE token_hash=? AND expires_ms>?)`, farmID, hash(token), s.ms())
	if errors.Is(err, farm.ErrNotFound) {
		err = ErrSignIn
	}
	return c, err
}

// SignOut ends a session.
func (s *Service) SignOut(ctx context.Context, token string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM shop_sessions WHERE token_hash=?`, hash(token))
	return err
}

// AskReset emails a link to choose a new password. It says nothing about whether the account exists.
func (s *Service) AskReset(ctx context.Context, sh Shop, email string) error {
	c, _, err := s.byEmail(ctx, s.DB, sh.FarmID, email)
	if errors.Is(err, farm.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	t := newToken()
	return s.Farms.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO shop_resets(token_hash,customer_id,expires_ms) VALUES (?,?,?)`, hash(t), c.ID, s.Now().Add(resetFor).UnixMilli()); err != nil {
			return err
		}
		return s.email(ctx, tx, sh.FarmID, c.ID, "", c.Email, "Choose a new password for "+sh.Name,
			"Open this link within an hour to choose a new password:\n\n"+s.BaseURL+"/reset?t="+t+"\n\nIf you didn't ask for this, ignore this email: nothing has changed.", false)
	})
}

// Reset sets a new password from an emailed link, once, and signs out everywhere else.
func (s *Service) Reset(ctx context.Context, token, pw string) (Customer, error) {
	h, err := hashPassword(pw)
	if err != nil {
		return Customer{}, err
	}
	var id string
	err = s.Farms.Tx(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `UPDATE shop_resets SET used=1 WHERE token_hash=? AND used=0 AND expires_ms>? RETURNING customer_id`, hash(token), s.ms()).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return farm.Invalid("this link has been used or is too old: ask for a new one")
		}
		if err != nil {
			return err
		}
		// Until now anyone could have typed this email: another account linked to it before stops opening it.
		if _, err := tx.ExecContext(ctx, `DELETE FROM shop_identities WHERE customer_id=? AND (SELECT email_verified FROM shop_customers WHERE id=?)=0`, id, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE shop_customers SET password_hash=?, email_verified=1 WHERE id=?`, h, id); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM shop_sessions WHERE customer_id=?`, id)
		return err
	})
	if err != nil {
		return Customer{}, err
	}
	c, _, err := s.customer(ctx, s.DB, `c.id=?`, id)
	return c, err
}

var pinIN = regexp.MustCompile(`^[1-9][0-9]{5}$`)
var pinAny = regexp.MustCompile(`^[A-Z0-9][A-Z0-9 -]{1,9}$`)
var mobileIN = regexp.MustCompile(`^[6-9][0-9]{9}$`)

// CleanPostcode checks a postcode; in India, a six-digit PIN code.
func CleanPostcode(country, v string) (string, error) {
	v = strings.ToUpper(strings.TrimSpace(v))
	if country == "IN" {
		if v = strings.ReplaceAll(v, " ", ""); !pinIN.MatchString(v) {
			return "", farm.Invalid("enter a 6-digit PIN code")
		}
		return v, nil
	}
	if !pinAny.MatchString(v) {
		return "", farm.Invalid("enter a valid postcode")
	}
	return v, nil
}

// cleanContact checks a phone number customers can be called on.
func cleanContact(country, v string) (string, error) {
	plus := strings.HasPrefix(strings.TrimSpace(v), "+")
	d := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, v)
	if _, err := farm.CleanPhone(v); err != nil {
		return "", err
	}
	if country == "IN" && (!plus || strings.HasPrefix(d, "91")) {
		if len(d) == 12 {
			d = strings.TrimPrefix(d, "91")
		}
		if d = strings.TrimPrefix(d, "0"); !mobileIN.MatchString(d) {
			return "", farm.Invalid("enter a 10-digit mobile number")
		}
		return "+91" + d, nil
	}
	if len(d) < 7 || len(d) > 15 {
		return "", farm.Invalid("enter a valid phone number")
	}
	if plus {
		d = "+" + d
	}
	return d, nil
}

func (a *Address) check(country string) error {
	a.Line1, a.Line2, a.City, a.Region = clip(a.Line1, 120), clip(a.Line2, 120), clip(a.City, 60), clip(a.Region, 60)
	if a.Line1 == "" {
		return farm.Invalid("enter your address")
	}
	if a.City == "" {
		return farm.Invalid("enter your town or city")
	}
	var err error
	if a.Name = clip(a.Name, 80); a.Phone != "" {
		if a.Phone, err = cleanContact(country, a.Phone); err != nil {
			return err
		}
	}
	a.Postcode, err = CleanPostcode(country, a.Postcode)
	return err
}

// saveDetails keeps what was entered at checkout for next time.
func (s *Service) saveDetails(ctx context.Context, tx *sql.Tx, c Customer, name, email, phone string, a Address, billing string) error {
	v, err := s.open()
	if err != nil {
		return err
	}
	k, err := s.dataKey(ctx, tx, c.FarmID, c.ID, true)
	if err != nil {
		return err
	}
	find := v.Find(c.FarmID, email)
	if err := sealAll(k, "shop_customers", c.ID, "email", &email, "name", &name, "phone", &phone); err != nil {
		return err
	}
	if c.Email == "" && email != "" { // signed in with Instagram, which gives none
		if _, err := tx.ExecContext(ctx, `UPDATE shop_customers SET email=?, email_find=? WHERE id=?`, email, find, c.ID); err != nil {
			if strings.Contains(err.Error(), "UNIQUE") {
				return ErrTaken
			}
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE shop_customers SET name=?, phone=? WHERE id=?`, name, phone, c.ID); err != nil {
		return err
	}
	return s.putAddress(ctx, tx, c.FarmID, c.ID, a, billing)
}

// ---------- Google and Instagram ----------

// OAuth signs customers in with another account of theirs.
type OAuth struct {
	Provider   string // google | instagram
	ID, Secret string
	AuthURL    string
	TokenURL   string
	ProfileURL string
	Scope      string
	HTTP       *http.Client
}

// Profile is who the other account says they are.
type Profile struct {
	Subject, Email, Name string
	EmailVerified        bool
}

// GoogleOAuth and InstagramOAuth are nil without keys.
func GoogleOAuth(id, secret string) *OAuth {
	if id == "" || secret == "" {
		return nil
	}
	return &OAuth{Provider: "google", ID: id, Secret: secret, AuthURL: "https://accounts.google.com/o/oauth2/v2/auth", TokenURL: "https://oauth2.googleapis.com/token",
		ProfileURL: "https://openidconnect.googleapis.com/v1/userinfo", Scope: "openid email profile"}
}

// InstagramOAuth works for Instagram's business and creator accounts only: Meta no longer lets personal ones sign in.
func InstagramOAuth(id, secret string) *OAuth {
	if id == "" || secret == "" {
		return nil
	}
	return &OAuth{Provider: "instagram", ID: id, Secret: secret, AuthURL: "https://www.instagram.com/oauth/authorize", TokenURL: "https://api.instagram.com/oauth/access_token",
		ProfileURL: "https://graph.instagram.com/me?fields=user_id,username,name", Scope: "instagram_business_basic"}
}

// Begin is where to send the customer. challenge is the PKCE challenge of the verifier kept in their cookie.
func (o *OAuth) Begin(redirect, state, challenge string) string {
	q := url.Values{"client_id": {o.ID}, "redirect_uri": {redirect}, "response_type": {"code"}, "scope": {o.Scope}, "state": {state}}
	if o.Provider == "google" {
		q.Set("code_challenge", challenge)
		q.Set("code_challenge_method", "S256")
		q.Set("prompt", "select_account")
	}
	return o.AuthURL + "?" + q.Encode()
}

// Finish trades the code for who they are.
func (o *OAuth) Finish(ctx context.Context, redirect, code, verifier string) (Profile, error) {
	form := url.Values{"client_id": {o.ID}, "client_secret": {o.Secret}, "redirect_uri": {redirect}, "grant_type": {"authorization_code"}, "code": {code}}
	if o.Provider == "google" {
		form.Set("code_verifier", verifier)
	}
	req, err := http.NewRequestWithContext(ctx, "POST", o.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return Profile{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var t struct {
		AccessToken string `json:"access_token"`
		Data        []struct {
			AccessToken string `json:"access_token"`
		} `json:"data"`
	}
	if err := o.do(req, &t); err != nil {
		return Profile{}, err
	}
	if t.AccessToken == "" && len(t.Data) > 0 {
		t.AccessToken = t.Data[0].AccessToken
	}
	if req, err = http.NewRequestWithContext(ctx, "GET", o.ProfileURL, nil); err != nil {
		return Profile{}, err
	}
	req.Header.Set("Authorization", "Bearer "+t.AccessToken)
	var u struct {
		Sub      string      `json:"sub"`
		UserID   json.Number `json:"user_id"`
		Email    string      `json:"email"`
		Verified bool        `json:"email_verified"`
		Name     string      `json:"name"`
		Username string      `json:"username"`
	}
	if err := o.do(req, &u); err != nil {
		return Profile{}, err
	}
	p := Profile{Subject: u.Sub, Email: u.Email, EmailVerified: u.Verified, Name: u.Name}
	if o.Provider == "instagram" {
		p = Profile{Subject: u.UserID.String(), Name: u.Name}
		if p.Name == "" {
			p.Name = u.Username
		}
	}
	if p.Subject == "" {
		return p, errors.New("the sign-in service didn't say who this is")
	}
	return p, nil
}

func (o *OAuth) do(req *http.Request, out any) error {
	c := o.HTTP
	if c == nil {
		c = &http.Client{Timeout: 15 * time.Second}
	}
	res, err := c.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("%s sign-in answered %d", o.Provider, res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(out)
}

// SignInWith finds or makes the customer for another account. A verified Google email opens the account that has it;
// if nobody had proved that email before, a password set on it earlier is dropped, since anyone could have typed it.
func (s *Service) SignInWith(ctx context.Context, farmID, provider string, p Profile) (Customer, error) {
	var id string
	err := s.Farms.Tx(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `SELECT customer_id FROM shop_identities WHERE provider=? AND subject=? AND farm_id=?`, provider, p.Subject, farmID).Scan(&id)
		if err == nil || !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		email := ""
		if p.EmailVerified {
			if email, err = cleanEmail(p.Email); err != nil {
				return err
			}
			c, _, err := s.byEmail(ctx, tx, farmID, email)
			if err != nil && !errors.Is(err, farm.ErrNotFound) {
				return err
			}
			if id = c.ID; id != "" && !c.verified {
				if _, err := tx.ExecContext(ctx, `UPDATE shop_customers SET password_hash='', email_verified=1 WHERE id=?`, id); err != nil {
					return err
				}
				if _, err := tx.ExecContext(ctx, `DELETE FROM shop_sessions WHERE customer_id=?`, id); err != nil {
					return err
				}
				if _, err := tx.ExecContext(ctx, `DELETE FROM shop_identities WHERE customer_id=?`, id); err != nil {
					return err
				}
			}
		}
		if id == "" {
			id = farm.NewID()
			v, err := s.open()
			if err != nil {
				return err
			}
			if err := s.addCustomer(ctx, tx, farmID, id, v.Find(farmID, email), email, clip(p.Name, 80), "", email != ""); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO shop_identities(provider,subject,farm_id,customer_id) VALUES (?,?,?,?)`, provider, p.Subject, farmID, id)
		return err
	})
	if err != nil {
		return Customer{}, err
	}
	c, _, err := s.customer(ctx, s.DB, `c.id=?`, id)
	return c, err
}
