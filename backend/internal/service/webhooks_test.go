package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"goboard/internal/publicnet"
)

func TestWebhookSendSignsPayload(t *testing.T) {
	var body []byte
	var signature, event string
	var method, contentType string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, contentType, event = r.Method, r.Header.Get("Content-Type"), r.Header.Get("X-Event")
		signature = r.Header.Get("X-Signature")
		body, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	settings := &SettingsStore{}
	settings.current.Store(&Settings{Plugins: PluginSettings{
		WebhookEnabled: true, WebhookURL: srv.URL, WebhookSecret: "0123456789abcdef",
		WebhookEvents: []string{webhookEventOrder},
	}})
	wh := &Webhooks{settings: settings, client: srv.Client()}
	if err := wh.send(context.Background(), settings.Get().Plugins, webhookJobPayload{
		Event: webhookEventOrder, Time: 123, Data: json.RawMessage(`{"order_no":"O1"}`),
	}); err != nil {
		t.Fatal(err)
	}
	mac := hmac.New(sha256.New, []byte("0123456789abcdef"))
	mac.Write(body)
	if method != http.MethodPost || contentType != "application/json" || event != webhookEventOrder {
		t.Fatalf("request = %s %q %q", method, contentType, event)
	}
	if signature != hex.EncodeToString(mac.Sum(nil)) {
		t.Fatalf("signature = %q", signature)
	}
	var payload webhookJobPayload
	if err := json.Unmarshal(body, &payload); err != nil || payload.Event != webhookEventOrder {
		t.Fatalf("payload = %s, %v", body, err)
	}
}

func TestWebhookRejectsPrivateDestination(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	settings := &SettingsStore{}
	settings.current.Store(&Settings{Plugins: PluginSettings{
		WebhookEnabled: true, WebhookURL: srv.URL, WebhookSecret: "0123456789abcdef",
		WebhookEvents: []string{webhookEventOrder},
	}})
	wh := &Webhooks{
		settings: settings,
		client: &http.Client{
			Timeout:   time.Second,
			Transport: publicnet.NewTransport(),
		},
	}
	if err := wh.send(context.Background(), settings.Get().Plugins, webhookJobPayload{
		Event: webhookEventOrder, Data: json.RawMessage(`{}`),
	}); err == nil {
		t.Fatal("webhook test reached a loopback destination")
	}
}
