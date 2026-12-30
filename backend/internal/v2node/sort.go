package v2node

import (
	"context"
	"database/sql"
	"strings"
)

// batchUpdateSort applies the admin sort order in one UPDATE. It walks the
// CASE branches in reverse so a duplicated ID keeps the same last-wins result
// as the previous per-row loop.
func batchUpdateSort(ctx context.Context, tx *sql.Tx, table, keyColumn string, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	var query strings.Builder
	query.WriteString("UPDATE ")
	query.WriteString(table)
	query.WriteString(" SET sort = CASE ")
	query.WriteString(keyColumn)
	query.WriteString(" ")
	args := make([]any, 0, len(ids)*3)
	for i := len(ids) - 1; i >= 0; i-- {
		query.WriteString("WHEN ? THEN ? ")
		args = append(args, ids[i], int64(i+1))
	}
	query.WriteString("END WHERE ")
	query.WriteString(keyColumn)
	query.WriteString(" IN (")
	for i, id := range ids {
		if i > 0 {
			query.WriteByte(',')
		}
		query.WriteByte('?')
		args = append(args, id)
	}
	query.WriteByte(')')
	_, err := tx.ExecContext(ctx, query.String(), args...)
	return err
}
