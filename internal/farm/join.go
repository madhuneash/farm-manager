package farm

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// A farmer who set up the phone and the laptop apart has the same farm twice after pairing. JoinFarm moves
// everything recorded in one into the other, so nothing is lost and one farm is left.

// joinTables move as they are. Settings, and what the laptop's agent found for a farm, stay behind: the farm
// that is kept has its own.
var joinTables = []string{"locations", "health_products", "stock_items", "animals", "batches", "batch_vaccines", "animal_vaccines", "events",
	"money_entries", "stock_moves", "water_logs", "devices", "plots", "plot_crops", "plot_logs", "houseplants", "houseplant_logs", "propagations",
	"plant_ids", "photos", "hives", "hive_logs", "stores", "store_logs", "reminder_notes", "help_requests", "written_notes", "farm_plans",
	"workers", "work_days", "worker_payments", "orders", "order_payments", "crop_history", "crop_finds"}

// JoinFarm moves farm from's records into farm into, and takes from off everyone's list. The caller has checked
// that the user owns both.
func (s *Store) JoinFarm(ctx context.Context, userID, from, into string) error {
	if from == "" || from == into {
		return Invalid("choose the other farm")
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `PRAGMA defer_foreign_keys = ON`); err != nil {
			return err
		}
		var a, b string
		if err := tx.QueryRowContext(ctx, `SELECT (SELECT currency FROM farms WHERE id=?), (SELECT currency FROM farms WHERE id=?)`, from, into).Scan(&a, &b); err != nil {
			return err
		}
		if a != b {
			return Invalid("the two farms use different money (%s and %s), so they can't be joined", a, b)
		}
		for _, t := range joinTables {
			if col := CodeColumn(t); col != "" { // both farms may have a COW-26-0001
				if err := freeClashes(ctx, tx, t, col, from, into); err != nil {
					return err
				}
			}
			if _, err := tx.ExecContext(ctx, `UPDATE `+t+` SET farm_id=? WHERE farm_id=?`, into, from); err != nil {
				return fmt.Errorf("join %s: %w", t, err)
			}
		}
		// The land is the farm's: kept from whichever has it.
		var has int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM land WHERE farm_id=?`, into).Scan(&has); err != nil {
			return err
		}
		if has == 0 {
			if _, err := tx.ExecContext(ctx, `UPDATE land SET farm_id=? WHERE farm_id=?`, into, from); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO species_configs(farm_id,species_id,mode,enabled)
			SELECT ?,species_id,mode,enabled FROM species_configs o WHERE farm_id=? AND NOT EXISTS (SELECT 1 FROM species_configs n WHERE n.farm_id=? AND n.species_id=o.species_id)`, into, from, into); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM farm_members WHERE farm_id=?`, from); err != nil {
			return err
		}
		return s.Audit(ctx, tx, into, userID, "farm.join", "farm", from, "")
	})
}

func freeClashes(ctx context.Context, tx *sql.Tx, table, col, from, into string) error {
	rows, err := tx.QueryContext(ctx, `SELECT id,`+col+` FROM `+table+` a WHERE farm_id=? AND EXISTS (SELECT 1 FROM `+table+` b WHERE b.farm_id=? AND b.`+col+`=a.`+col+`) ORDER BY `+col, from, into)
	if err != nil {
		return err
	}
	var clash [][2]string
	for rows.Next() {
		var id, code string
		if err := rows.Scan(&id, &code); err != nil {
			rows.Close()
			return err
		}
		clash = append(clash, [2]string{id, code})
	}
	rows.Close()
	for _, c := range clash {
		fresh, err := "", error(nil)
		for { // free in both farms, as the record changes its number before its farm
			if fresh, err = FreeCode(ctx, tx, table, into, c[1]); err != nil {
				return err
			}
			var n int
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table+` WHERE farm_id=? AND `+col+`=?`, from, fresh).Scan(&n); err != nil {
				return err
			}
			if n == 0 {
				break
			}
			if !strings.Contains(fresh, "-") {
				return Invalid("no free number for %s", c[1])
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE `+table+` SET `+col+`=? WHERE id=?`, fresh, c[0]); err != nil {
			return err
		}
	}
	return rows.Err()
}
