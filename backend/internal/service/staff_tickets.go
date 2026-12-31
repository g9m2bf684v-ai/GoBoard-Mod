package service

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"goboard/internal/httpx"
	"goboard/internal/store/db"
)

// StaffTicket is a ticket belonging to the current staff member's client.
type StaffTicket struct {
	ID            int64      `json:"id"`
	ClientPubID   int64      `json:"client_id"`
	Email         string     `json:"email"`
	Subject       string     `json:"subject"`
	Level         string     `json:"level"`
	Status        string     `json:"status"`
	ReplyStatus   string     `json:"reply_status"`
	CreatedAt     time.Time  `json:"created_at"`
	LastMessageAt time.Time  `json:"last_message_at"`
	WaitingSince  *time.Time `json:"waiting_since"`
}

// StaffTickets lists tickets of clients managed by the staff. status accepts
// waiting (待处理), replied (已回复), closed (已关闭), or empty for all.
func (t *Tickets) StaffTickets(ctx context.Context, staffID int64, status, query string, page httpx.Page) ([]StaffTicket, int64, error) {
	if staffID < 0 {
		return []StaffTicket{}, 0, nil
	}
	where := `u.is_admin = FALSE AND u.is_staff = FALSE`
	args := []any{}
	if staffID > 0 {
		where = `u.inviter_id = ? AND ` + where
		args = append(args, staffID)
	}
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "":
	case "waiting":
		where += ` AND t.status = 'open' AND t.reply_status = 'waiting'`
	case "replied":
		where += ` AND t.status = 'open' AND t.reply_status = 'replied'`
	case "closed":
		where += ` AND t.status = 'closed'`
	default:
		return nil, 0, httpx.Invalid("工单状态不正确")
	}
	if q := strings.TrimSpace(query); q != "" {
		pattern := "%" + likeEscaper.Replace(q) + "%"
		where += ` AND (t.subject LIKE ? OR u.email LIKE ?)`
		args = append(args, pattern, pattern)
	}
	var total int64
	if err := t.store.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM ticket t JOIN user u ON u.id = t.user_id WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := t.store.DB.QueryContext(ctx, `
		SELECT t.id, u.pubid, u.email, t.subject, t.level, t.status, t.reply_status,
		       t.created_at, t.last_message_at, t.waiting_since
		FROM ticket t JOIN user u ON u.id = t.user_id
		WHERE `+where+` ORDER BY t.last_message_at DESC, t.id DESC LIMIT ? OFFSET ?`, append(args, page.Limit, page.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]StaffTicket, 0, page.Limit)
	for rows.Next() {
		var item StaffTicket
		var waiting sql.NullTime
		if err := rows.Scan(&item.ID, &item.ClientPubID, &item.Email, &item.Subject, &item.Level, &item.Status,
			&item.ReplyStatus, &item.CreatedAt, &item.LastMessageAt, &waiting); err != nil {
			return nil, 0, err
		}
		if waiting.Valid {
			v := waiting.Time
			item.WaitingSince = &v
		}
		out = append(out, item)
	}
	return out, total, rows.Err()
}

// StaffTicketDetail returns a ticket and messages only when its user is in the
// current staff member's inviter scope.
func (t *Tickets) StaffTicketDetail(ctx context.Context, staffID, id, after int64) (*StaffTicket, []db.TicketMessagesRow, error) {
	if staffID < 0 || id <= 0 {
		return nil, nil, httpx.ErrNotFound
	}
	where, args := ticketAccessScope(staffID, id)
	var item StaffTicket
	var waiting sql.NullTime
	err := t.store.DB.QueryRowContext(ctx, `
		SELECT t.id, u.pubid, u.email, t.subject, t.level, t.status, t.reply_status,
		       t.created_at, t.last_message_at, t.waiting_since
		FROM ticket t JOIN user u ON u.id = t.user_id
		WHERE `+where, args...).Scan(&item.ID, &item.ClientPubID, &item.Email, &item.Subject, &item.Level, &item.Status,
		&item.ReplyStatus, &item.CreatedAt, &item.LastMessageAt, &waiting)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, httpx.ErrNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	if waiting.Valid {
		v := waiting.Time
		item.WaitingSince = &v
	}
	messages, err := t.store.TicketMessages(ctx, db.TicketMessagesParams{TicketID: id, ID: after})
	return &item, messages, err
}

func ticketAccessScope(staffID, id int64) (string, []any) {
	where := `t.id = ? AND u.is_admin = FALSE AND u.is_staff = FALSE`
	args := []any{id}
	if staffID > 0 {
		where = `t.id = ? AND u.inviter_id = ? AND u.is_admin = FALSE AND u.is_staff = FALSE`
		args = []any{id, staffID}
	}
	return where, args
}

func (t *Tickets) staffTicketAccess(ctx context.Context, staffID, id int64) error {
	if staffID < 0 || id <= 0 {
		return httpx.ErrNotFound
	}
	where, args := ticketAccessScope(staffID, id)
	var owner int64
	err := t.store.DB.QueryRowContext(ctx, `
		SELECT t.id FROM ticket t JOIN user u ON u.id = t.user_id
		WHERE `+where, args...).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return httpx.ErrNotFound
	}
	return err
}

// StaffReplyTicket writes a support reply after verifying the ticket belongs to
// a managed client. Idempotency uses the same request-id protocol as admin.
func (t *Tickets) StaffReplyTicket(ctx context.Context, staffID, id int64, request RequestID, content string) error {
	return t.StaffReplyTicketAs(ctx, staffID, staffID, id, request, content)
}

// StaffReplyTicketAs separates the visibility scope from the operator ID so an
// Admin using the Staff API replies as themselves while seeing all tickets.
func (t *Tickets) StaffReplyTicketAs(ctx context.Context, staffID, operatorID, id int64, request RequestID, content string) error {
	if err := t.staffTicketAccess(ctx, staffID, id); err != nil {
		return err
	}
	return t.AnswerNow(ctx, operatorID, id, request, content)
}

// StaffCloseTicket closes a managed client's ticket.
func (t *Tickets) StaffCloseTicket(ctx context.Context, staffID, id int64) error {
	if err := t.staffTicketAccess(ctx, staffID, id); err != nil {
		return err
	}
	return t.Close(ctx, id)
}
