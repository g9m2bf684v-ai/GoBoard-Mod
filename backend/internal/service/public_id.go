package service

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"

	"goboard/internal/httpx"
	"goboard/internal/pubid"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

const publicIDAttempts = 8

// PublicID 返回用户的公开 ID；还没有时立即生成并保存。Admin API 仍使用内部 ID。
func (a *Accounts) PublicID(ctx context.Context, userID int64) (int64, error) {
	existing, err := a.store.UserPublicID(ctx, userID)
	if err != nil {
		return 0, err
	}
	if existing.Valid {
		return existing.Int64, nil
	}
	// 首次为旧账号补全或并发首次访问时，使用行级条件更新避免覆盖。
	for range publicIDAttempts {
		candidate, err := pubid.New()
		if err != nil {
			return 0, err
		}
		n, err := a.store.SetUserPublicID(ctx, candidate, userID)
		if store.IsDuplicate(err) {
			continue
		}
		if err != nil {
			return 0, err
		}
		if n > 0 {
			return candidate, nil
		}
		// 其他请求已经写入；重新读取即可。
		existing, err = a.store.UserPublicID(ctx, userID)
		if err != nil {
			return 0, err
		}
		if existing.Valid {
			return existing.Int64, nil
		}
	}
	return 0, errors.New("无法生成公开用户 ID")
}

// ResolveUserID 支持 Staff/未来接口使用 public ID；找不到时回退旧数字 ID，保证平滑升级。
// 旧数字 ID 只在没有 public ID 冲突时才会被当作回退。
func (a *Accounts) ResolveUserID(ctx context.Context, ref int64) (int64, error) {
	id, err := a.store.UserIDByPublicID(ctx, ref)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	if _, err := a.store.UserByID(ctx, ref); err != nil {
		return 0, err
	}
	return ref, nil
}

// ensurePublicID 在新建用户的事务内写入公开 ID。失败时重试唯一索引冲突。
func (a *Accounts) ensurePublicID(ctx context.Context, q *db.Queries, userID int64) error {
	for range publicIDAttempts {
		candidate, err := pubid.New()
		if err != nil {
			return err
		}
		n, err := q.SetUserPublicID(ctx, candidate, userID)
		if store.IsDuplicate(err) {
			continue
		}
		if err != nil {
			return err
		}
		if n > 0 {
			return nil
		}
		// 已有值（例如同一事务其它路径写入）视为成功。
		return nil
	}
	return errors.New("无法生成公开用户 ID")
}

// EnsurePublicIDs 在服务启动时为历史用户补全公开 ID。
func EnsurePublicIDs(ctx context.Context, s *store.Store) error {
	var after int64
	for {
		ids, err := s.MissingPublicIDs(ctx, after, 500)
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			return nil
		}
		for _, id := range ids {
			ok := false
			for range publicIDAttempts {
				candidate, err := pubid.New()
				if err != nil {
					return err
				}
				_, err = s.SetUserPublicID(ctx, candidate, id)
				if store.IsDuplicate(err) {
					continue
				}
				if err != nil {
					return err
				}
				ok = true
				break
			}
			if !ok {
				// 极低概率的连续冲突不阻塞启动，下次启动继续补全。
				slog.WarnContext(ctx, "补全公开用户 ID 失败", "user", id)
			}
		}
		after = ids[len(ids)-1]
	}
}

// PublicUser 是 Staff/User 接口可以安全返回的用户标识信息。
type PublicUser struct {
	ID          int64  `json:"id"`
	DisplayName string `json:"display_name"`
}

// PublicUserByID 返回映射后的公开信息；display_name 目前取套餐名称。
func (a *Accounts) PublicUserByID(ctx context.Context, user *db.User) (PublicUser, error) {
	id, err := a.PublicID(ctx, user.ID)
	if err != nil {
		return PublicUser{}, httpx.ErrInternal
	}
	name, err := a.PlanName(ctx, user)
	if err != nil {
		return PublicUser{}, err
	}
	return PublicUser{ID: id, DisplayName: name}, nil
}
