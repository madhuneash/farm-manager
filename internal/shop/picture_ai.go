package shop

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/madhuneash/farm-manager/internal/farm"
)

// A farmer's own key for a cloud AI that cuts products out of photos. It is encrypted like customers' details, is used
// for nothing else, and never leaves here again: pages are only told that there is one.

// PictureAI says which service is set up, and how much of this month's limit is used.
type PictureAI struct {
	Provider string `json:"provider"` // "" = none saved here
	Limit    int    `json:"limit"`    // most pictures a month; 0 = no limit
	Used     int    `json:"used"`
}

const pictureTable = "shop_picture_ai"

func month(t time.Time) string { return t.Format("2006-01") }

// PictureAI reads what is set up, without the key.
func (s *Service) PictureAI(ctx context.Context, farmID string) (PictureAI, error) {
	var p PictureAI
	var when string
	err := s.DB.QueryRowContext(ctx, `SELECT provider, monthly_limit, month, used FROM shop_picture_ai WHERE farm_id=?`, farmID).Scan(&p.Provider, &p.Limit, &when, &p.Used)
	if errors.Is(err, sql.ErrNoRows) {
		return PictureAI{Limit: 50}, nil
	}
	if when != month(s.Now()) {
		p.Used = 0
	}
	return p, err
}

// SavePictureAI keeps a key, or with an empty key only changes the limit of the one that is there.
func (s *Service) SavePictureAI(ctx context.Context, farmID, userID, provider, key string, limit int) error {
	if limit < 0 || limit > 9999 {
		return farm.Invalid("the limit must be a number from 0 to 9999")
	}
	return s.Farms.Tx(ctx, func(tx *sql.Tx) error {
		if key = strings.TrimSpace(key); key == "" {
			res, err := tx.ExecContext(ctx, `UPDATE shop_picture_ai SET monthly_limit=? WHERE farm_id=?`, limit, farmID)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return farm.Invalid("enter a key first")
			}
			return s.Farms.Audit(ctx, tx, farmID, userID, "shop.picture_ai", "shop", farmID, "Changed the monthly limit for cutting out photos")
		}
		k, err := s.dataKey(ctx, tx, farmID, farmOwner(farmID), true)
		if err != nil {
			return err
		}
		if err := sealAll(k, pictureTable, farmID, "api_key", &key); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO shop_picture_ai(farm_id,provider,api_key,monthly_limit) VALUES (?,?,?,?)
			ON CONFLICT(farm_id) DO UPDATE SET provider=excluded.provider, api_key=excluded.api_key, monthly_limit=excluded.monthly_limit`, farmID, provider, key, limit); err != nil {
			return err
		}
		return s.Farms.Audit(ctx, tx, farmID, userID, "shop.picture_ai", "shop", farmID, "Saved a cloud AI key for cutting out photos")
	})
}

// RemovePictureAI forgets the key.
func (s *Service) RemovePictureAI(ctx context.Context, farmID, userID string) error {
	return s.Farms.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM shop_picture_ai WHERE farm_id=?`, farmID); err != nil {
			return err
		}
		return s.Farms.Audit(ctx, tx, farmID, userID, "shop.picture_ai", "shop", farmID, "Removed the cloud AI key for cutting out photos")
	})
}

// UsePictureAI gives the key for one paid picture, and counts it.
func (s *Service) UsePictureAI(ctx context.Context, farmID string) (provider, key string, err error) {
	err = s.Farms.Tx(ctx, func(tx *sql.Tx) error {
		var when string
		var limit, used int
		if err := tx.QueryRowContext(ctx, `SELECT provider, api_key, monthly_limit, month, used FROM shop_picture_ai WHERE farm_id=?`, farmID).Scan(&provider, &key, &limit, &when, &used); err != nil {
			return err
		}
		now := month(s.Now())
		if when != now {
			used = 0
		}
		if limit > 0 && used >= limit {
			return farm.Invalid("this month's limit for cutting out photos is reached: raise it where you saved the key")
		}
		k, err := s.dataKey(ctx, tx, farmID, farmOwner(farmID), false)
		if err != nil {
			return err
		}
		if err := openAll(k, pictureTable, farmID, "api_key", &key); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE shop_picture_ai SET month=?, used=? WHERE farm_id=?`, now, used+1, farmID)
		return err
	})
	return provider, key, err
}
