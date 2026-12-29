package service

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"time"

	"goboard/internal/publicnet"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

const (
	webhookJob          = "plugin.webhook"
	webhookEventOrder   = "order.created"
	webhookEventPayment = "payment.received"
	webhookTimeout      = 15 * time.Second
)

// Webhooks is the only built-in "plugin": it pushes selected events to one
// administrator-supplied HTTPS endpoint with an HMAC signature. It never loads
// arbitrary code. Delivery runs through the shared job queue for retries.
type Webhooks struct {
	store    *store.Store
	settings *SettingsStore
	jobs     *Jobs
	client   *http.Client
}

type webhookJobPayload struct {
	Event string          `json:"event"`
	Time  int64           `json:"time"`
	Data  json.RawMessage `json:"data"`
}

func NewWebhooks(s *store.Store, settings *SettingsStore, jobs *Jobs) *Webhooks {
	w := &Webhooks{
		store: s, settings: settings, jobs: jobs,
		client: &http.Client{
			Timeout: webhookTimeout,
			// Redirects could leave the private-address guard; fail instead of following.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
			Transport:     publicnet.NewTransport(),
		},
	}
	jobs.Handle(webhookJob, w.deliver)
	return w
}

func webhookKey(prefix, value string) string {
	sum := sha256.Sum256([]byte(prefix + ":" + value))
	return hex.EncodeToString(sum[:])
}

func (w *Webhooks) eventEnabled(settings *PluginSettings, event string) bool {
	return settings.WebhookEnabled && settings.WebhookURL != "" && settings.WebhookSecret != "" &&
		slices.Contains(settings.WebhookEvents, event)
}

func (w *Webhooks) enqueue(ctx context.Context, q *db.Queries, event, key string, data any) error {
	settings := w.settings.Get().Plugins
	if !w.eventEnabled(&settings, event) {
		return nil
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return w.jobs.Enqueue(ctx, q, webhookJob, webhookJobPayload{
		Event: event, Time: time.Now().UTC().Unix(), Data: raw,
	}, JobOptions{Key: webhookKey(event, key), Priority: JobNormal})
}

// EnqueueOrderCreated queues order.created after the order transaction commits.
func (w *Webhooks) EnqueueOrderCreated(ctx context.Context, q *db.Queries, o CreatedOrder) error {
	return w.enqueue(ctx, q, webhookEventOrder, o.OrderNo, map[string]any{
		"order_no": o.OrderNo, "user_email": o.UserEmail, "plan_name": o.PlanName,
		"type": string(o.Type), "period": string(o.Period), "amount": o.Amount,
		"source": o.Source, "raw_ua": o.RawUA,
	})
}

// EnqueuePayment queues payment.received inside the payment transaction.
func (w *Webhooks) EnqueuePayment(ctx context.Context, q *db.Queries, r PaymentReceived) error {
	return w.enqueue(ctx, q, webhookEventPayment, r.Gateway+":"+r.TransactionNo, map[string]any{
		"order_no": r.OrderNo, "gateway": r.Gateway, "transaction_no": r.TransactionNo,
		"amount": r.Amount, "handling": r.Handling, "credited": r.Credited, "usage": r.Usage,
	})
}

// Test sends a synchronous test event using the saved configuration. The same
// HMAC and SSRF checks as production delivery apply.
func (w *Webhooks) Test(ctx context.Context) error {
	settings := w.settings.Get().Plugins
	if settings.WebhookURL == "" || settings.WebhookSecret == "" {
		return errors.New("请先保存 Webhook 地址与签名密钥")
	}
	raw, _ := json.Marshal(map[string]any{"test": true})
	return w.send(ctx, settings, webhookJobPayload{Event: "webhook.test", Time: time.Now().UTC().Unix(), Data: raw})
}

func (w *Webhooks) deliver(ctx context.Context, payload webhookJobPayload) error {
	settings := w.settings.Get().Plugins
	if !w.eventEnabled(&settings, payload.Event) {
		return nil
	}
	return w.send(ctx, settings, payload)
}

func (w *Webhooks) send(ctx context.Context, settings PluginSettings, payload webhookJobPayload) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, webhookTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, settings.WebhookURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Event", payload.Event)
	mac := hmac.New(sha256.New, []byte(settings.WebhookSecret))
	mac.Write(body)
	req.Header.Set("X-Signature", hex.EncodeToString(mac.Sum(nil)))
	resp, err := w.client.Do(req)
	if err != nil {
		// url.Error also contains the administrator-supplied URL, which may carry
		// a token in its query string.
		var urlErr *url.Error
		if errors.As(err, &urlErr) && urlErr.Err != nil {
			err = urlErr.Err
		}
		return fmt.Errorf("Webhook 推送失败: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("Webhook 推送失败: HTTP %d", resp.StatusCode)
	}
	return nil
}
