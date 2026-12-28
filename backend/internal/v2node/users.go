package v2node

import (
	"context"
	"strconv"

	"goboard/internal/node"
	"goboard/internal/store/db"
)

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
	args := make([]any, len(groupIDs))
	for i, id := range groupIDs {
		args[i] = id
	}
	rows, err := s.store.DB.QueryContext(ctx, `
		SELECT id, uuid, COALESCE(speed_limit, 0), COALESCE(device_limit, 0)
		FROM user
		WHERE plan_id IN (SELECT id FROM plan WHERE group_id IN (`+placeholders(len(groupIDs))+`))
		  AND NOT banned AND upload + download < traffic_limit
		  AND (expired_at IS NULL OR expired_at > UTC_TIMESTAMP())
		ORDER BY id`, args...)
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
		if server.Protocol == node.Mieru {
			u.Username = strconv.FormatInt(u.ID, 10)
			u.Password = u.UUID
		}
		out = append(out, u)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if s.tracker != nil {
		s.tracker.Pulled(server.ID)
	}
	return out, nil
}

// AliveList returns the current distinct-IP count per user from the online
// tracker. This is the same data that powers GoBoard's online device count;
// v2node uses it as its alive list instead of keeping a second counter.
func (s *Service) AliveList(context.Context, *db.Server) (map[int64]int, error) {
	if s.tracker == nil {
		return map[int64]int{}, nil
	}
	return s.tracker.DeviceCounts(), nil
}
