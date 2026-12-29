package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"goboard/internal/billing"
	"goboard/internal/store"
	storedb "goboard/internal/store/db"
)

func TestNotifyOrderCreatedHTTP(t *testing.T) {
	var mu sync.Mutex
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		_ = json.Unmarshal(body, &gotBody)
		mu.Unlock()
		if r.URL.Path != "/bottoken/sendMessage" {
			t.Errorf("path = %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":7}}`))
	}))
	defer srv.Close()

	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	mock.ExpectQuery(regexp.QuoteMeta(`-- name: TelegramAdmins :many
SELECT telegram_id FROM user WHERE is_admin = TRUE AND telegram_id IS NOT NULL AND banned = FALSE ORDER BY id
`)).WillReturnRows(sqlmock.NewRows([]string{"telegram_id"}).AddRow(int64(12345)))

	st := &store.Store{Queries: storedb.New(sqlDB), DB: sqlDB}
	settings := &SettingsStore{}
	settings.current.Store(&Settings{
		Site:     SiteSettings{Currency: "USD", CurrencySymbol: "$"},
		Telegram: TelegramSettings{BotEnabled: true, BotToken: "token", OrderNotifyEnabled: true},
	})
	bot := &TelegramBot{
		store: st, settings: settings, APIURL: srv.URL, client: srv.Client(),
		turns: telegramTurns{chats: map[int64]telegramTurn{}},
	}
	bot.registered.Store(&storedb.TelegramBotRow{Token: "token"})

	err = bot.NotifyOrderCreated(context.Background(), CreatedOrder{
		OrderNo: "20261229000001", UserEmail: "u@example.com", PlanName: "Pro",
		Type: billing.OrderNew, Period: billing.Monthly, Amount: 12345,
		Source: "web:example.com", RawUA: "SomeClient/1.0 macOS",
	})
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	text, _ := gotBody["text"].(string)
	mu.Unlock()
	for _, want := range []string{"20261229000001", "Pro", "$123.45", "web:example.com", "SomeClient/1.0 macOS"} {
		if !strings.Contains(text, want) {
			t.Fatalf("notification missing %q:\n%s", want, text)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	_ = time.Second
}

func TestEnqueueOrderCreatedUsesSharedJobQueue(t *testing.T) {
	st, mock := newTestStore(t)
	settings := &SettingsStore{}
	settings.current.Store(&Settings{
		Telegram: TelegramSettings{BotEnabled: true, BotToken: "token", OrderNotifyEnabled: true},
	})
	jobs := NewJobs(st)
	jobs.Handle(telegramOrderJob, func(context.Context, CreatedOrder) error { return nil })
	bot := &TelegramBot{store: st, settings: settings, jobs: jobs}
	bot.registered.Store(&storedb.TelegramBotRow{Token: "token"})
	mock.ExpectExec(`(?s)INSERT INTO job \(kind, dedupe_key, payload, priority, run_at\) VALUES \(\?, \?, \?, \?, \?\) ON DUPLICATE KEY UPDATE id = id`).
		WithArgs("telegram.order", sql.NullString{String: "order:20261229000001", Valid: true}, sqlmock.AnyArg(), int8(0), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))
	err := bot.EnqueueOrderCreated(context.Background(), st.Queries, CreatedOrder{
		OrderNo: "20261229000001", UserEmail: "u@example.com", PlanName: "Pro",
		Type: billing.OrderNew, Period: billing.Monthly, Amount: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
