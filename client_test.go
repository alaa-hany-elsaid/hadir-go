package hadirchat

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

type step struct {
	status  int
	body    string
	headers map[string]string
	err     error
}

type fake struct {
	steps  []step
	reqs   []*http.Request
	bodies []string
}

func (f *fake) RoundTrip(r *http.Request) (*http.Response, error) {
	b := ""
	if r.Body != nil {
		d, _ := io.ReadAll(r.Body)
		b = string(d)
	}
	f.reqs = append(f.reqs, r)
	f.bodies = append(f.bodies, b)
	s := f.steps[0]
	f.steps = f.steps[1:]
	if s.err != nil {
		return nil, s.err
	}
	h := http.Header{}
	for k, v := range s.headers {
		h.Set(k, v)
	}
	return &http.Response{StatusCode: s.status, Body: io.NopCloser(strings.NewReader(s.body)), Header: h}, nil
}

func hm(secret, msg string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(msg))
	return "sha256=" + hex.EncodeToString(m.Sum(nil))
}

func client(f *fake, opts ...Option) *Client {
	return New("hdr_test_key", "test-secret", append([]Option{WithHTTPClient(&http.Client{Transport: f}), WithSleep(func(time.Duration) {})}, opts...)...)
}

func TestSignsTheExactBytesItSends(t *testing.T) {
	f := &fake{steps: []step{{status: 201, body: `{"order":{"id":"A-1001","status":"confirmed"}}`}}}
	answer, err := client(f).Commerce.PutOrder(context.Background(), "A-1001", map[string]any{"status": "confirmed", "customer": map[string]any{"name": "سارة", "phone": "+966555000111"}}, "")
	if err != nil {
		t.Fatal(err)
	}
	r, body := f.reqs[0], f.bodies[0]
	ts := r.Header.Get("X-Hadir-Timestamp")
	if r.URL.Path != "/api/v1/hadir/commerce/orders/A-1001" || r.Method != "PUT" {
		t.Fatalf("unexpected %s %s", r.Method, r.URL.Path)
	}
	if got, want := r.Header.Get("X-Hadir-Signature"), hm("test-secret", ts+".PUT./api/v1/hadir/commerce/orders/A-1001."+body); got != want {
		t.Fatalf("signature %s != %s", got, want)
	}
	if !strings.Contains(body, "سارة") || !strings.HasPrefix(r.Header.Get("Idempotency-Key"), "sdk-go-") {
		t.Fatal("utf-8 or idempotency key missing")
	}
	var o Order
	if err := Decode(answer["order"], &o); err != nil || o.Status != "confirmed" {
		t.Fatalf("decode: %v %q", err, o.Status)
	}
}

func TestQueryIsSignedAndReadsHaveNoKey(t *testing.T) {
	f := &fake{steps: []step{{status: 200, body: `{"events":[]}`}}}
	if _, err := client(f).Commerce.CommerceEvents(context.Background(), url.Values{"limit": {"10"}}); err != nil {
		t.Fatal(err)
	}
	r := f.reqs[0]
	if r.URL.RawQuery != "limit=10" || r.Header.Get("Idempotency-Key") != "" {
		t.Fatal("query or key wrong")
	}
	if got, want := r.Header.Get("X-Hadir-Signature"), hm("test-secret", r.Header.Get("X-Hadir-Timestamp")+".GET./api/v1/hadir/commerce/events?limit=10."); got != want {
		t.Fatalf("signature %s != %s", got, want)
	}
}

func TestRetriesKeepTheKeyAndSignAgain(t *testing.T) {
	clock := int64(1700000000)
	f := &fake{steps: []step{{err: errors.New("reset")}, {status: 503, body: "{}"}, {status: 429, body: "{}", headers: map[string]string{"Retry-After": "1"}}, {status: 200, body: "{}"}}}
	_, err := client(f, WithClock(func() int64 { clock++; return clock })).Commerce.PutOrder(context.Background(), "A-1", map[string]any{"status": "shipped"}, "order-A-1-v2")
	if err != nil {
		t.Fatal(err)
	}
	if len(f.reqs) != 4 {
		t.Fatalf("attempts %d", len(f.reqs))
	}
	sigs := map[string]bool{}
	for _, r := range f.reqs {
		if r.Header.Get("Idempotency-Key") != "order-A-1-v2" {
			t.Fatal("key changed")
		}
		sigs[r.Header.Get("X-Hadir-Signature")] = true
	}
	if len(sigs) != 4 {
		t.Fatal("not signed again")
	}
}

func TestRefusalsAreTypedWithoutRetrying4xx(t *testing.T) {
	f := &fake{steps: []step{{status: 422, body: `{"error":{"code":"outside_window","message":"x","message_en":"The reply window has closed.","details":{"conversation_id":1842}}}`}}}
	_, err := client(f).Messaging.SendMessage(context.Background(), map[string]any{"conversation_id": 1842, "text": "مرحبا"}, "")
	var he *Error
	if !errors.As(err, &he) || he.Code != "outside_window" || he.Status != 422 || he.Details["conversation_id"].(float64) != 1842 {
		t.Fatalf("unexpected error %v", err)
	}
	if len(f.reqs) != 1 {
		t.Fatal("4xx was retried")
	}
}

func TestWebhookVerification(t *testing.T) {
	body := []byte(`{"event":"order.cod_confirmed","data":{"note":"تم"}}`)
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	sig := SignWebhook("cb", ts, string(body))
	if !VerifyWebhook(body, ts, sig, "cb") || VerifyWebhook(append(body, ' '), ts, sig, "cb") {
		t.Fatal("verify")
	}
	old := strconv.FormatInt(time.Now().Unix()-600, 10)
	if VerifyWebhook(body, old, SignWebhook("cb", old, string(body)), "cb") {
		t.Fatal("old timestamp accepted")
	}
	if ev, err := ConstructEvent(body, ts, sig, "cb"); err != nil || ev["event"] != "order.cod_confirmed" {
		t.Fatal("construct")
	}
	if _, err := ConstructEvent(body, ts, "sha256=00", "cb"); err == nil {
		t.Fatal("bad signature accepted")
	}
}

func TestAccountingPaymentSignedUnderAccountingWithCallersKey(t *testing.T) {
	f := &fake{steps: []step{{status: 201, body: `{"payment":{"id":"PBNK1/2026/00004","duplicate":false}}`}}}
	answer, err := client(f).Accounting.RecordAccountingPayment(context.Background(), "7", "INV/2026/00013",
		map[string]any{"amount_minor": 35000, "currency": "SAR", "reference": "FT1"}, "bank-FT1")
	if err != nil {
		t.Fatal(err)
	}
	r, body := f.reqs[0], f.bodies[0]
	path := "/api/v1/hadir/accounting/connections/7/invoices/INV%2F2026%2F00013/payments"
	if r.URL.EscapedPath() != path || r.Method != "POST" {
		t.Fatalf("unexpected %s %s", r.Method, r.URL.EscapedPath())
	}
	if r.Header.Get("Idempotency-Key") != "bank-FT1" {
		t.Fatalf("idempotency key %q", r.Header.Get("Idempotency-Key"))
	}
	if got, want := r.Header.Get("X-Hadir-Signature"), hm("test-secret", r.Header.Get("X-Hadir-Timestamp")+".POST."+path+"."+body); got != want {
		t.Fatalf("signature %s != %s", got, want)
	}
	if p, ok := answer["payment"].(map[string]any); !ok || p["duplicate"] != false {
		t.Fatalf("answer %v", answer)
	}
}

func TestAccountingCustomerSearchSendsOneFilter(t *testing.T) {
	f := &fake{steps: []step{{status: 200, body: `{"customers":[]}`}}}
	if _, err := client(f).Accounting.FindAccountingCustomers(context.Background(), "7", url.Values{"phone": {"+966500000009"}}); err != nil {
		t.Fatal(err)
	}
	if q := f.reqs[0].URL.RawQuery; q != "phone=%2B966500000009" {
		t.Fatalf("query %q", q)
	}
}

// 0.2.0: an automation key («مفتاح الأتمتة») is bearer only — no secret, no signature headers.
func TestAutomationKeySendsTheBearerAlone(t *testing.T) {
	f := &fake{steps: []step{{status: 201, body: `{"message":{"id":1}}`}}}
	c := NewAutomation("hdr_test_auto", WithHTTPClient(&http.Client{Transport: f}))
	if _, err := c.Messaging.SendMessage(context.Background(), map[string]any{"conversation_id": 7, "text": "hi"}, ""); err != nil {
		t.Fatal(err)
	}
	h := f.reqs[0].Header
	if h.Get("Authorization") != "Bearer hdr_test_auto" {
		t.Fatalf("authorization %q", h.Get("Authorization"))
	}
	if h.Get("X-Hadir-Signature") != "" || h.Get("X-Hadir-Timestamp") != "" {
		t.Fatal("an automation key must not be signed")
	}
	if h.Get("Idempotency-Key") == "" {
		t.Fatal("a write needs an idempotency key")
	}
}
