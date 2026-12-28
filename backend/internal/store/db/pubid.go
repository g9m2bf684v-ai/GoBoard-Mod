package db

import (
	"context"
	"database/sql"
)

// SetUserPublicID 只在还没有公开 ID 时写入；唯一索引冲突会由调用方重试。
func (q *Queries) SetUserPublicID(ctx context.Context, pubid, userID int64) (int64, error) {
	res, err := q.db.ExecContext(ctx, `UPDATE user SET pubid = ? WHERE id = ? AND pubid IS NULL`, pubid, userID)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (q *Queries) UserPublicID(ctx context.Context, userID int64) (sql.NullInt64, error) {
	var pubid sql.NullInt64
	err := q.db.QueryRowContext(ctx, `SELECT pubid FROM user WHERE id = ?`, userID).Scan(&pubid)
	return pubid, err
}

func (q *Queries) UserIDByPublicID(ctx context.Context, pubid int64) (int64, error) {
	var id int64
	err := q.db.QueryRowContext(ctx, `SELECT id FROM user WHERE pubid = ?`, pubid).Scan(&id)
	return id, err
}

// MissingPublicIDs 用于服务启动时的补全，按 id 顺序翻页。
func (q *Queries) MissingPublicIDs(ctx context.Context, afterID int64, limit int32) ([]int64, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT id FROM user WHERE pubid IS NULL AND id > ? ORDER BY id LIMIT ?`, afterID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make([]int64, 0, limit)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
