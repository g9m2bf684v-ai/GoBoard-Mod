package pay

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestEPayCreateUsesConfiguredReturnURL(t *testing.T) {
	cfg := Config{"url": "https://pay.example.com", "pid": "1001", "key": "secret", "type": "alipay", "return_url": "https://site.example.com/thanks"}
	order := Order{No: "checkout-1", Amount: "9.90", NotifyURL: "https://site.example.com/notify", ReturnURL: "https://site.example.com/orders"}
	checkout, err := (EPay{}).Create(context.Background(), nil, cfg, order)
	if err != nil {
		t.Fatal(err)
	}
	if checkout.Kind != Redirect || !strings.HasPrefix(checkout.Target, "https://pay.example.com/submit.php?") {
		t.Fatalf("checkout = %+v", checkout)
	}
	parsed, err := url.Parse(checkout.Target)
	if err != nil {
		t.Fatal(err)
	}
	query := parsed.Query()
	if query.Get("return_url") != "https://site.example.com/thanks" || query.Get("notify_url") != order.NotifyURL || query.Get("money") != "9.90" {
		t.Fatalf("query = %v", query)
	}
	unsigned := map[string]string{}
	for key := range query {
		if key != "sign" && key != "sign_type" {
			unsigned[key] = query.Get(key)
		}
	}
	if query.Get("sign") != (EPay{}).sign(unsigned, cfg["key"]) {
		t.Fatal("signature mismatch")
	}
	cfg["return_url"] = ""
	checkout, err = (EPay{}).Create(context.Background(), nil, cfg, order)
	if err != nil {
		t.Fatal(err)
	}
	parsed, _ = url.Parse(checkout.Target)
	if got := parsed.Query().Get("return_url"); got != order.ReturnURL {
		t.Fatalf("fallback return_url = %q", got)
	}
}

func signedEPayParams(key string, extra map[string]string) url.Values {
	params := map[string]string{
		"pid": "1001", "trade_status": "TRADE_SUCCESS", "out_trade_no": "checkout-1",
		"trade_no": "trade-1", "money": "9.90", "type": "alipay", "name": "checkout-1",
	}
	for k, v := range extra {
		if v == "" {
			delete(params, k)
		} else {
			params[k] = v
		}
	}
	sign := (EPay{}).sign(params, key)
	values := url.Values{"sign": {sign}, "sign_type": {"MD5"}}
	for k, v := range params {
		values.Set(k, v)
	}
	return values
}

func TestEPayNotifySignatureAndReceipt(t *testing.T) {
	cfg := Config{"url": "https://pay.example.com", "pid": "1001", "key": "secret"}
	query := signedEPayParams("secret", nil)
	receipt, err := (EPay{}).Notify(context.Background(), nil, cfg, &Notification{Method: http.MethodGet, Query: query})
	if err != nil {
		t.Fatal(err)
	}
	if receipt.CheckoutNo != "checkout-1" || receipt.TransactionNo != "trade-1" || receipt.Amount != "9.90" || receipt.Currency != "CNY" {
		t.Fatalf("receipt = %+v", receipt)
	}
	bad := signedEPayParams("wrong", nil)
	if _, err := (EPay{}).Notify(context.Background(), nil, cfg, &Notification{Method: http.MethodGet, Query: bad}); err != errSignature {
		t.Fatalf("bad signature err = %v", err)
	}
	wrongType := signedEPayParams("secret", nil)
	wrongType.Set("sign_type", "RSA")
	if _, err := (EPay{}).Notify(context.Background(), nil, cfg, &Notification{Method: http.MethodGet, Query: wrongType}); err != errSignature {
		t.Fatalf("wrong sign_type err = %v", err)
	}
	// POST callbacks are parsed as a form body.
	body := signedEPayParams("secret", nil).Encode()
	if _, err := (EPay{}).Notify(context.Background(), nil, cfg, &Notification{Method: http.MethodPost, Body: []byte(body)}); err != nil {
		t.Fatalf("POST callback: %v", err)
	}
	// A valid signature but a different merchant is rejected as a merchant mismatch.
	wrongMerchant := signedEPayParams("secret", map[string]string{"pid": "9999"})
	_, err = (EPay{}).Notify(context.Background(), nil, cfg, &Notification{Method: http.MethodGet, Query: wrongMerchant})
	var rejection *Rejection
	if !errors.As(err, &rejection) || rejection.Reason != WrongMerchant {
		t.Fatalf("wrong merchant err = %v", err)
	}
	// Valid signature but incomplete payload is not accepted as a receipt.
	missingTrade := signedEPayParams("secret", map[string]string{"trade_no": ""})
	if _, err := (EPay{}).Notify(context.Background(), nil, cfg, &Notification{Method: http.MethodGet, Query: missingTrade}); err != errSignature {
		t.Fatalf("missing trade_no err = %v", err)
	}
	// Non-success status is acknowledged without a receipt.
	pending := signedEPayParams("secret", map[string]string{"trade_status": "WAIT_BUYER_PAY"})
	if receipt, err := (EPay{}).Notify(context.Background(), nil, cfg, &Notification{Method: http.MethodGet, Query: pending}); err != nil || receipt != nil {
		t.Fatalf("non-success callback = %+v, %v", receipt, err)
	}
}
