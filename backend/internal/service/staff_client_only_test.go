package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"goboard/internal/httpx"
)

func staffDetailSettings(clientOnly bool) *SettingsStore {
	settings := defaultSettings()
	settings.Site.SiteURL = "https://example.com"
	settings.Client.ClientOnlyMode = clientOnly
	store := &SettingsStore{}
	store.current.Store(settings)
	return store
}

func expectStaffClientDetail(mock sqlmock.Sqlmock, staffID, userID, pubid int64, token string) {
	mock.ExpectQuery(`SELECT id FROM user WHERE pubid = \?`).WithArgs(pubid).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(userID))
	mock.ExpectQuery(`(?s)SELECT u\.id, u\.pubid, u\.email.*WHERE u\.id = \? AND u\.inviter_id = \? AND u\.is_admin = FALSE AND u\.is_staff = FALSE`).
		WithArgs(userID, staffID).WillReturnRows(sqlmock.NewRows([]string{
		"id", "pubid", "email", "plan_name", "banned", "expired_at", "active_devices",
		"plan_id", "upload", "download", "traffic_limit", "device_limit", "remarks",
		"created_at", "last_online_at", "subscribe_token",
	}).AddRow(
		userID, pubid, "client@example.com", "Plan A", false, nil, int64(0),
		nil, int64(0), int64(0), int64(0), int64(5), "note",
		time.Now(), nil, token,
	))
}

func TestStaffClientDetailHidesSubscribeURLInClientOnlyMode(t *testing.T) {
	for _, tc := range []struct {
		name       string
		clientOnly bool
		wantURL    string
	}{
		{name: "client only", clientOnly: true, wantURL: ""},
		{name: "normal mode", clientOnly: false, wantURL: "https://example.com/s/tok_123"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st, mock := newTestStore(t)
			a := &Accounts{store: st, settings: staffDetailSettings(tc.clientOnly)}
			expectStaffClientDetail(mock, 7, 42, 9001, "tok_123")
			detail, err := a.StaffClientDetail(context.Background(), 7, 9001)
			if err != nil {
				t.Fatal(err)
			}
			if detail.SubscribeURL != tc.wantURL {
				t.Fatalf("subscribe_url = %q, want %q", detail.SubscribeURL, tc.wantURL)
			}
			body, err := json.Marshal(detail)
			if err != nil {
				t.Fatal(err)
			}
			if tc.clientOnly && containsSubscribeURL(body) {
				t.Fatalf("client-only detail leaked subscribe_url: %s", body)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func containsSubscribeURL(body []byte) bool {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil {
		return false
	}
	_, ok := fields["subscribe_url"]
	return ok
}

func TestStaffClientSubscribeURLBlockedInClientOnlyMode(t *testing.T) {
	st, mock := newTestStore(t)
	a := &Accounts{store: st, settings: staffDetailSettings(true)}
	if _, err := a.StaffClientSubscribeURL(context.Background(), 7, 9001); err == nil {
		t.Fatal("client-only subscribe URL lookup succeeded")
	} else {
		var apiErr *httpx.Error
		if !errors.As(err, &apiErr) || apiErr.Status != http.StatusForbidden {
			t.Fatalf("error = %v, want 403", err)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestStaffClientSubscribeURLAllowedWhenClientOnlyDisabled(t *testing.T) {
	st, mock := newTestStore(t)
	a := &Accounts{store: st, settings: staffDetailSettings(false)}
	expectStaffClientDetail(mock, 7, 42, 9001, "tok_123")
	link, err := a.StaffClientSubscribeURL(context.Background(), 7, 9001)
	if err != nil {
		t.Fatal(err)
	}
	if link != "https://example.com/s/tok_123" {
		t.Fatalf("link = %q", link)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
