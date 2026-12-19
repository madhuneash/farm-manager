package farm

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
)

// freeNumber reserves the next number of a sequence whose code is not already in use. The counter alone
// is not enough once a phone and a laptop sync: both may have handed out the same number while apart,
// and the sync gives one of the two records a new number.
func freeNumber(ctx context.Context, q queryer, farmID, key string, year int, table, col string, code func(int) string) (int, string, error) {
	for i := 0; i < 100000; i++ {
		n, err := nextNumber(ctx, q, farmID, key, year)
		if err != nil {
			return 0, "", err
		}
		c := code(n)
		var taken int
		if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table+` WHERE farm_id=? AND `+col+`=?`, farmID, c).Scan(&taken); err != nil {
			return 0, "", err
		}
		if taken == 0 {
			return n, c, nil
		}
	}
	return 0, "", errors.New("no free number left")
}

var (
	animalTagRe = regexp.MustCompile(`^([A-Z0-9]+)-(\d{2})-(\d+)$`)
	batchTagRe  = regexp.MustCompile(`^([A-Z0-9]+)-(\d{2})-B(\d+)$`)
	codeRe      = regexp.MustCompile(`^([A-Z]+)-(\d+)$`)
)

// codeKeys maps a short code prefix to its sequence key, for the tables numbered per farm.
var codeKeys = map[string]map[string]string{
	"plots":        {"PLT": "plot"},
	"houseplants":  {"HP": "houseplant"},
	"propagations": {"PRP": "propagation"},
	"hives":        {"HIV": "hive"},
	"stores":       {"CMP": "store_compost", "FOD": "store_fodder"},
}

// CodeColumn names the numbered column of a table, or "" for tables without one.
func CodeColumn(table string) string {
	switch table {
	case "animals", "batches":
		return "tag"
	case "locations", "plots", "houseplants", "propagations", "hives", "stores":
		return "code"
	}
	return ""
}

// FreeCode gives a record whose code clashes with another record's a new code of the same kind,
// for example COW-26-0005 becomes COW-26-0007. The sync uses it when two devices numbered apart.
func FreeCode(ctx context.Context, q queryer, table, farmID, old string) (string, error) {
	col := CodeColumn(table)
	switch {
	case table == "batches" && batchTagRe.MatchString(old):
		m := batchTagRe.FindStringSubmatch(old)
		year := 2000 + atoi(m[2])
		_, c, err := freeNumber(ctx, q, farmID, m[1]+"-B", year, table, col, func(n int) string { return BatchTag(m[1], year, n) })
		return c, err
	case table == "animals" && animalTagRe.MatchString(old):
		m := animalTagRe.FindStringSubmatch(old)
		year := 2000 + atoi(m[2])
		_, c, err := freeNumber(ctx, q, farmID, m[1], year, table, col, func(n int) string { return AnimalTag(m[1], year, n) })
		return c, err
	case table == "locations" && codeRe.MatchString(old):
		prefix := codeRe.FindStringSubmatch(old)[1]
		_, c, err := freeNumber(ctx, q, farmID, "LOC-"+prefix, 0, table, col, func(n int) string { return LocationCode(prefix, n) })
		return c, err
	case codeKeys[table] != nil && codeRe.MatchString(old):
		prefix := codeRe.FindStringSubmatch(old)[1]
		if key, ok := codeKeys[table][prefix]; ok {
			_, c, err := freeNumber(ctx, q, farmID, key, 0, table, col, func(n int) string { return LocationCode(prefix, n) })
			return c, err
		}
	}
	// A code typed by hand or of an unknown shape: add a suffix until it is free.
	for i := 2; i < 1000; i++ {
		c := fmt.Sprintf("%s-%d", old, i)
		var taken int
		if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table+` WHERE farm_id=? AND `+col+`=?`, farmID, c).Scan(&taken); err != nil {
			return "", err
		}
		if taken == 0 {
			return c, nil
		}
	}
	return "", errors.New("no free code left")
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }

// RecountBatch works a batch's live count out again from its timeline: the opening count plus every
// change recorded by events that are not voided. After a sync both devices' changes are in the
// timeline, so the count is right even when each side changed it.
func RecountBatch(ctx context.Context, q queryer, farmID, batchID string) error {
	var n int64
	err := q.QueryRowContext(ctx, `SELECT
		COALESCE((SELECT CAST(json_extract(data,'$.count') AS INTEGER) FROM events
			WHERE farm_id=? AND subject_type='batch' AND subject_id=? AND voided_at IS NULL AND json_extract(data,'$.opening')=1
			ORDER BY date, created_at LIMIT 1), 0)
		+ COALESCE((SELECT SUM(CAST(json_extract(data,'$._undo.count_delta') AS INTEGER)) FROM events
			WHERE farm_id=? AND subject_type='batch' AND subject_id=? AND voided_at IS NULL
			AND json_extract(data,'$._undo.count_delta') IS NOT NULL), 0)`,
		farmID, batchID, farmID, batchID).Scan(&n)
	if err != nil {
		return err
	}
	if n < 0 {
		n = 0
	}
	_, err = q.ExecContext(ctx, `UPDATE batches SET live_count=? WHERE id=? AND farm_id=? AND live_count<>?`, n, batchID, farmID, n)
	return err
}
