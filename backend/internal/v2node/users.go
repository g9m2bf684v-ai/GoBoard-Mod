package v2node

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"goboard/internal/node"
	"goboard/internal/store/db"
)

const v2nodeUsersCacheTTL = 5 * time.Second

type userCacheEntry struct {
	users  []User
	expiry time.Time
}

// Users returns the subscription-equivalent user rows visible to a v2node
// node. GoBoard is one-plan-per-user, so the node's user ID is the GoBoard
// user ID. Every protocol gets UUID because v2node addresses users by UUID;
// Mieru additionally gets the username/password pair it needs.
func (s *Service) Users(ctx context.Context, server *db.Server) ([]User, error) {
	groupIDs, err := s.store.ServiceGroupIDs(ctx, db.ServiceGroupIDsParams{ID: server.ID, ParentID: &server.ID})
	if err != nil {
		return nil, err
	}
	if len(groupIDs) == 0 || (server.StopOnLimit && server.TrafficLimit != nil && server.Upload+server.Download >= *server.TrafficLimit) {
		return []User{}, nil
	}
	key := fmt.Sprintf("%v|%s|%t", groupIDs, server.Protocol, s.settings.Get().Server.DisableNodeDeviceLimit)
	if users, ok := s.cachedUsers(key, s.timeNow()); ok {
		s.markPulled(server)
		return cloneUsers(users), nil
	}
	value, err, _ := s.usersFlight.Do(key, func() (any, error) {
		if users, ok := s.cachedUsers(key, s.timeNow()); ok {
			return cloneUsers(users), nil
		}
		users, err := s.loadUsers(ctx, groupIDs, server.Protocol)
		if err != nil {
			return nil, err
		}
		s.storeUsers(key, users)
		return cloneUsers(users), nil
	})
	if err != nil {
		return nil, err
	}
	s.markPulled(server)
	return value.([]User), nil
}

func (s *Service) loadUsers(ctx context.Context, groupIDs []int64, protocol node.Protocol) ([]User, error) {
	args := make([]any, len(groupIDs))
	for i, id := range groupIDs {
		args[i] = id
	}
	rows, err := s.store.DB.QueryContext(ctx, `
		SELECT u.id, u.uuid, COALESCE(u.speed_limit, 0), COALESCE(u.device_limit, p.device_limit, 0)
		FROM user u LEFT JOIN plan p ON p.id = u.plan_id
		WHERE u.plan_id IN (SELECT id FROM plan WHERE group_id IN (`+placeholders(len(groupIDs))+`))
		  AND NOT u.banned AND u.upload + u.download < u.traffic_limit
		  AND (u.expired_at IS NULL OR u.expired_at > UTC_TIMESTAMP())
		ORDER BY u.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.UUID, &u.SpeedLimit, &u.DeviceLimit); err != nil {
			return nil, err
		}
		if s.settings.Get().Server.DisableNodeDeviceLimit {
			u.DeviceLimit = 0
		}
		if protocol == node.Mieru {
			u.Username = strconv.FormatInt(u.ID, 10)
			u.Password = u.UUID
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Service) cachedUsers(key string, now time.Time) ([]User, bool) {
	s.usersMu.Lock()
	defer s.usersMu.Unlock()
	entry, ok := s.usersCache[key]
	if !ok {
		return nil, false
	}
	if !now.Before(entry.expiry) {
		delete(s.usersCache, key)
		return nil, false
	}
	return entry.users, true
}

func (s *Service) storeUsers(key string, users []User) {
	now := s.timeNow()
	s.usersMu.Lock()
	defer s.usersMu.Unlock()
	if s.usersCache == nil {
		s.usersCache = map[string]userCacheEntry{}
	}
	if len(s.usersCache) >= 128 {
		for k, entry := range s.usersCache {
			if !now.Before(entry.expiry) {
				delete(s.usersCache, k)
			}
		}
		if len(s.usersCache) >= 128 {
			for k := range s.usersCache {
				delete(s.usersCache, k)
				break
			}
		}
	}
	s.usersCache[key] = userCacheEntry{users: cloneUsers(users), expiry: now.Add(v2nodeUsersCacheTTL)}
}

func cloneUsers(in []User) []User {
	out := make([]User, len(in))
	copy(out, in)
	return out
}

func (s *Service) markPulled(server *db.Server) {
	if s.tracker != nil {
		s.tracker.Pulled(server.ID)
	}
}

// AliveList returns the current distinct-IP count per user from the online
// tracker. This is the same data that powers GoBoard's online device count;
// v2node uses it as its alive list instead of keeping a second counter. Only
// users visible to this node's permission groups are returned, so the report
// cannot be used to infer online activity of another group's users.
func (s *Service) AliveList(ctx context.Context, server *db.Server) (map[int64]int, error) {
	if s.tracker == nil {
		return map[int64]int{}, nil
	}
	counts := s.tracker.DeviceCounts()
	if len(counts) == 0 || server == nil {
		return counts, nil
	}
	users, err := s.Users(ctx, server)
	if err != nil {
		return nil, err
	}
	visible := make(map[int64]struct{}, len(users))
	for _, u := range users {
		visible[u.ID] = struct{}{}
	}
	for id := range counts {
		if _, ok := visible[id]; !ok {
			delete(counts, id)
		}
	}
	return counts, nil
}
