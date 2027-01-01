// Package account handles users, sign-in sessions, farms and farm membership (roles).
package account

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/mail"
	"strings"
	"time"

	"github.com/madhuneash/farm-manager/internal/catalog"
	"github.com/madhuneash/farm-manager/internal/farm"
	"github.com/madhuneash/farm-manager/internal/geo"
	"github.com/madhuneash/farm-manager/internal/password"
)

// SessionTTL is how long a sign-in lasts.
const SessionTTL = 30 * 24 * time.Hour

// Service is the account layer.
type Service struct {
	DB  *sql.DB
	Now func() time.Time
}

// New returns a Service with the real clock.
func New(db *sql.DB) *Service { return &Service{DB: db, Now: time.Now} }

// User is a person who can sign in.
type User struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
}

var (
	ErrBadLogin   = errors.New("wrong email or password")
	ErrEmailTaken = errors.New("an account with this email already exists")
	ErrNoSession  = errors.New("not signed in")
)

// Register creates a user. Passwords are hashed with Argon2id.
func (s *Service) Register(ctx context.Context, email, name, pw string) (User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	name = strings.TrimSpace(name)
	if _, err := mail.ParseAddress(email); err != nil || !strings.Contains(email, "@") {
		return User{}, farm.Invalid("enter a valid email address")
	}
	if name == "" {
		return User{}, farm.Invalid("enter your name")
	}
	if len(pw) < 8 {
		return User{}, farm.Invalid("password must be at least 8 characters")
	}
	if easyPassword(pw, email, name) {
		return User{}, farm.Invalid("that password is one of the first anyone would try; choose another, such as three words that don't belong together")
	}
	if len(pw) > 72 {
		return User{}, farm.Invalid("password must be 72 characters or fewer")
	}
	hash, err := password.Hash(pw)
	if err != nil {
		return User{}, err
	}
	u := User{ID: farm.NewID(), Email: email, Name: name}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO users(id,email,name,password_hash,created_at) VALUES (?,?,?,?,?)`,
		u.ID, u.Email, u.Name, hash, s.Now().UTC().Format(time.RFC3339))
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return User{}, ErrEmailTaken
		}
		return User{}, err
	}
	return u, nil
}

// easyPassword says whether a password is among the first a stranger would try.
func easyPassword(pw, email, name string) bool {
	low := strings.ToLower(pw)
	for _, w := range []string{"password", "passw0rd", "qwerty", "iloveyou", "welcome", "admin", "letmein", "abc123", "farmmanager", "farm manager"} {
		if rest, found := strings.CutPrefix(low, w); found && strings.Trim(rest, "0123456789!@#.") == "" {
			return true
		}
	}
	box, _, _ := strings.Cut(email, "@")
	for _, w := range []string{box, strings.ToLower(name), strings.ReplaceAll(strings.ToLower(name), " ", "")} {
		if rest, found := strings.CutPrefix(low, w); found && len(w) > 2 && strings.Trim(rest, "0123456789!@#.") == "" {
			return true
		}
	}
	// One character again and again, or a run such as 12345678.
	up, down, same := true, true, true
	for i := 1; i < len(low); i++ {
		d := int(low[i]) - int(low[i-1])
		if low[i-1] == '9' && low[i] == '0' {
			d = 1
		}
		up, down, same = up && d == 1, down && d == -1, same && d == 0
	}
	return up || down || same
}

// RegisterLocal makes the account of a farm kept on one phone, which the app itself signs in to. Nobody types its
// password; pairing with a laptop replaces it with the laptop's account.
func (s *Service) RegisterLocal(ctx context.Context, name string) (User, error) {
	if name = strings.TrimSpace(name); name == "" {
		name = "Farmer"
	}
	id := farm.NewID()
	return s.Register(ctx, id+"@phone.invalid", name, farm.NewID())
}

// Login checks a password and returns a new session token.
func (s *Service) Login(ctx context.Context, email, pw string) (User, string, error) {
	var u User
	var hash string
	err := s.DB.QueryRowContext(ctx, `SELECT id,email,name,password_hash FROM users WHERE email=?`, strings.ToLower(strings.TrimSpace(email))).
		Scan(&u.ID, &u.Email, &u.Name, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		// Spend the same time as a real check so response time doesn't reveal which emails exist.
		password.Pretend(pw)
		return User{}, "", ErrBadLogin
	}
	if err != nil {
		return User{}, "", err
	}
	ok, old := password.Check(hash, pw)
	if !ok {
		return User{}, "", ErrBadLogin
	}
	if old { // from before Argon2id: now is the only time it can be replaced
		fresh, err := password.Hash(pw)
		if err != nil {
			return User{}, "", err
		}
		if _, err := s.DB.ExecContext(ctx, `UPDATE users SET password_hash=? WHERE id=? AND password_hash=?`, fresh, u.ID, hash); err != nil {
			return User{}, "", err
		}
	}
	token, err := s.newSession(ctx, u.ID)
	return u, token, err
}

// CheckPassword asks a signed-in user for their password again, before something only they should see.
func (s *Service) CheckPassword(ctx context.Context, userID, pw string) (bool, error) {
	var hash string
	if err := s.DB.QueryRowContext(ctx, `SELECT password_hash FROM users WHERE id=?`, userID).Scan(&hash); err != nil {
		return false, err
	}
	ok, _ := password.Check(hash, pw)
	return ok, nil
}

func hashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

// NewSessionFor signs a user in without a password. Only the phone app's own route uses it.
func (s *Service) NewSessionFor(ctx context.Context, userID string) (string, error) {
	return s.newSession(ctx, userID)
}

func (s *Service) newSession(ctx context.Context, userID string) (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	token := hex.EncodeToString(b[:])
	// Only the hash is stored, so a leaked database can't be used to sign in.
	_, err := s.DB.ExecContext(ctx, `INSERT INTO sessions(token_hash,user_id,expires_at) VALUES (?,?,?)`,
		hashToken(token), userID, s.Now().Add(SessionTTL).UTC().Format(time.RFC3339))
	return token, err
}

// SessionUser returns the user for a session token.
func (s *Service) SessionUser(ctx context.Context, token string) (User, error) {
	if token == "" {
		return User{}, ErrNoSession
	}
	var u User
	var exp string
	err := s.DB.QueryRowContext(ctx, `SELECT u.id,u.email,u.name,s.expires_at FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=?`,
		hashToken(token)).Scan(&u.ID, &u.Email, &u.Name, &exp)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNoSession
	}
	if err != nil {
		return User{}, err
	}
	if t, _ := time.Parse(time.RFC3339, exp); s.Now().After(t) {
		_, _ = s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash=?`, hashToken(token))
		return User{}, ErrNoSession
	}
	return u, nil
}

// Logout ends a session.
func (s *Service) Logout(ctx context.Context, token string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash=?`, hashToken(token))
	return err
}

// ---------- Farms ----------

// Farm is one farm and the signed-in user's role on it.
type Farm struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Country  string `json:"country"`
	Region   string `json:"region"`
	Currency string `json:"currency"`
	Units    string `json:"units"`
	Language string `json:"language"`
	Timezone string `json:"timezone"` // the farm's own clock, e.g. Asia/Kolkata
	Role     string `json:"role,omitempty"`
}

// NewFarm is the input for creating a farm. Empty currency/units/language take the country defaults.
type NewFarm struct {
	Name     string   `json:"name"`
	Country  string   `json:"country"`
	Region   string   `json:"region"`
	Currency string   `json:"currency"`
	Units    string   `json:"units"`
	Language string   `json:"language"`
	Timezone string   `json:"timezone"` // the device's, used where a country has several
	Species  []string `json:"species"`  // species to enable at the start
}

func (s *Service) validate(f *Farm) error {
	f.Name = strings.TrimSpace(f.Name)
	if f.Name == "" {
		return farm.Invalid("enter a farm name")
	}
	c, ok := geo.Lookup(f.Country)
	if !ok {
		return farm.Invalid("choose a country")
	}
	if f.Currency == "" {
		f.Currency = c.Currency
	}
	if !geo.ValidCurrency(f.Currency) {
		return farm.Invalid("unknown currency %q", f.Currency)
	}
	if f.Units == "" {
		f.Units = c.Units
	}
	if f.Units != "metric" && f.Units != "imperial" {
		return farm.Invalid("units must be metric or imperial")
	}
	if f.Language == "" {
		f.Language = "en"
	}
	if f.Timezone == "" {
		f.Timezone = geo.Zone(f.Country)
	}
	if _, ok := geo.Location(f.Timezone); !ok {
		return farm.Invalid("unknown time zone %q", f.Timezone)
	}
	return nil
}

// CreateFarm creates a farm, makes the user its owner and enables the chosen species.
func (s *Service) CreateFarm(ctx context.Context, userID string, in NewFarm) (Farm, error) {
	f := Farm{Name: in.Name, Country: in.Country, Region: strings.TrimSpace(in.Region), Currency: in.Currency, Units: in.Units, Language: in.Language}
	if _, ok := geo.Location(in.Timezone); ok && geo.Spans(in.Country) {
		f.Timezone = in.Timezone
	}
	if err := s.validate(&f); err != nil {
		return f, err
	}
	for _, sp := range in.Species {
		if _, ok := catalog.Get(sp); !ok {
			return f, farm.Invalid("unknown species %q", sp)
		}
	}
	f.ID, f.Role = farm.NewID(), "owner"
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return f, err
	}
	defer tx.Rollback()
	now := s.Now().UTC().Format(time.RFC3339)
	if _, err := tx.ExecContext(ctx, `INSERT INTO farms(id,name,country,region,currency,units,language,timezone,created_at) VALUES (?,?,?,?,?,?,?,?,?)`,
		f.ID, f.Name, f.Country, f.Region, f.Currency, f.Units, f.Language, f.Timezone, now); err != nil {
		return f, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO farm_members(farm_id,user_id,role) VALUES (?,?,'owner')`, f.ID, userID); err != nil {
		return f, err
	}
	for _, id := range in.Species {
		sp, _ := catalog.Get(id)
		if _, err := tx.ExecContext(ctx, `INSERT INTO species_configs(farm_id,species_id,mode,enabled) VALUES (?,?,?,1)`, f.ID, id, sp.Mode); err != nil {
			return f, err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO audit_log(farm_id,user_id,action,entity,entity_id,detail,at) VALUES (?,?,?,?,?,?,?)`,
		f.ID, userID, "farm.create", "farm", f.ID, f.Name, now); err != nil {
		return f, err
	}
	return f, tx.Commit()
}

// UpdateFarm changes farm settings (owner only; checked by the caller).
func (s *Service) UpdateFarm(ctx context.Context, userID string, f Farm) (Farm, error) {
	if f.Timezone == "" { // not sent: keep the farm's, unless it moved country
		var zone, country string
		if err := s.DB.QueryRowContext(ctx, `SELECT timezone, country FROM farms WHERE id=?`, f.ID).Scan(&zone, &country); err == nil && country == f.Country {
			f.Timezone = zone
		}
	}
	if err := s.validate(&f); err != nil {
		return f, err
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE farms SET name=?, country=?, region=?, currency=?, units=?, language=?, timezone=? WHERE id=?`,
		f.Name, f.Country, strings.TrimSpace(f.Region), f.Currency, f.Units, f.Language, f.Timezone, f.ID)
	if err != nil {
		return f, err
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO audit_log(farm_id,user_id,action,entity,entity_id,detail,at) VALUES (?,?,?,?,?,?,?)`,
		f.ID, userID, "farm.update", "farm", f.ID, f.Currency, s.Now().UTC().Format(time.RFC3339))
	return s.GetFarm(ctx, userID, f.ID)
}

// Farms lists the farms a user belongs to.
func (s *Service) Farms(ctx context.Context, userID string) ([]Farm, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT f.id,f.name,f.country,f.region,f.currency,f.units,f.language,f.timezone,m.role
		FROM farms f JOIN farm_members m ON m.farm_id=f.id WHERE m.user_id=? ORDER BY f.name`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Farm{}
	for rows.Next() {
		var f Farm
		if err := rows.Scan(&f.ID, &f.Name, &f.Country, &f.Region, &f.Currency, &f.Units, &f.Language, &f.Timezone, &f.Role); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// GetFarm returns a farm if the user is a member, with their role.
func (s *Service) GetFarm(ctx context.Context, userID, farmID string) (Farm, error) {
	var f Farm
	err := s.DB.QueryRowContext(ctx, `SELECT f.id,f.name,f.country,f.region,f.currency,f.units,f.language,f.timezone,m.role
		FROM farms f JOIN farm_members m ON m.farm_id=f.id WHERE m.user_id=? AND f.id=?`, userID, farmID).
		Scan(&f.ID, &f.Name, &f.Country, &f.Region, &f.Currency, &f.Units, &f.Language, &f.Timezone, &f.Role)
	if errors.Is(err, sql.ErrNoRows) {
		return f, farm.ErrNotFound
	}
	return f, err
}

// Member is a person on a farm's team.
type Member struct {
	UserID string `json:"user_id"`
	Name   string `json:"name"`
	Email  string `json:"email"`
	Role   string `json:"role"`
}

// Members lists a farm's team.
func (s *Service) Members(ctx context.Context, farmID string) ([]Member, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT u.id,u.name,u.email,m.role FROM farm_members m JOIN users u ON u.id=m.user_id WHERE m.farm_id=?
		ORDER BY CASE m.role WHEN 'owner' THEN 0 WHEN 'manager' THEN 1 ELSE 2 END, u.name`, farmID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Member{}
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.UserID, &m.Name, &m.Email, &m.Role); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// AddMember adds an existing user to a farm by email. (Email invitations come later.)
func (s *Service) AddMember(ctx context.Context, actorID, farmID, email, role string) (Member, error) {
	if role != "manager" && role != "worker" {
		return Member{}, farm.Invalid("role must be manager or worker")
	}
	var m Member
	err := s.DB.QueryRowContext(ctx, `SELECT id,name,email FROM users WHERE email=?`, strings.ToLower(strings.TrimSpace(email))).Scan(&m.UserID, &m.Name, &m.Email)
	if errors.Is(err, sql.ErrNoRows) {
		return m, farm.Invalid("no account with that email yet: ask them to sign up first, then add them")
	}
	if err != nil {
		return m, err
	}
	m.Role = role
	_, err = s.DB.ExecContext(ctx, `INSERT INTO farm_members(farm_id,user_id,role) VALUES (?,?,?)
		ON CONFLICT(farm_id,user_id) DO UPDATE SET role=excluded.role WHERE farm_members.role<>'owner'`, farmID, m.UserID, role)
	if err != nil {
		return m, err
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO audit_log(farm_id,user_id,action,entity,entity_id,detail,at) VALUES (?,?,?,?,?,?,?)`,
		farmID, actorID, "member.add", "user", m.UserID, role, s.Now().UTC().Format(time.RFC3339))
	return m, err
}

// RemoveMember takes someone off a farm. The owner can't be removed.
func (s *Service) RemoveMember(ctx context.Context, actorID, farmID, userID string) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM farm_members WHERE farm_id=? AND user_id=? AND role<>'owner'`, farmID, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return farm.Invalid("member not found, or is the owner")
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO audit_log(farm_id,user_id,action,entity,entity_id,detail,at) VALUES (?,?,?,?,?,?,?)`,
		farmID, actorID, "member.remove", "user", userID, "", s.Now().UTC().Format(time.RFC3339))
	return err
}

// GetUser returns a user by id.
func (s *Service) GetUser(ctx context.Context, id string) (User, error) {
	var u User
	err := s.DB.QueryRowContext(ctx, `SELECT id,email,name FROM users WHERE id=?`, id).Scan(&u.ID, &u.Email, &u.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return u, ErrNoSession
	}
	return u, err
}
