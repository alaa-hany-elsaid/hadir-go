# Hadir Chat Go SDK

Official Go SDK for the [Hadir Chat API v1](https://hadir.chat/en/developers): commerce (your own store or system) and
messaging (automation). It signs every request, retries writes safely with the same `Idempotency-Key`, and verifies the
callbacks and events Hadir sends you. Standard library only.

- Docs: <https://hadir.chat/en/developers> (Arabic: <https://hadir.chat/ar/developers>)
- Contract: `spec/hadir-v1.openapi.yaml` (the frozen `api-v1` contract; methods and models are generated from it)

## Install

```bash
go get github.com/alaa-hany-elsaid/hadir-go
```

## Use

```go
import hadirchat "github.com/alaa-hany-elsaid/hadir-go"

c := hadirchat.New(os.Getenv("HADIR_KEY"), os.Getenv("HADIR_SECRET"))

answer, err := c.Commerce.PutOrder(ctx, "A-1001", hadirchat.OrderInput{
	Status:   "processing",
	Customer: &hadirchat.CustomerInput{Name: "سارة العتيبي", Phone: "+966555000111"},
}, "order-A-1001-v1")

var order hadirchat.Order
_ = hadirchat.Decode(answer["order"], &order)

_, err = c.Messaging.SendMessage(ctx, map[string]any{"conversation_id": 1842, "text": "أهلًا سارة، طلبك خرج للتوصيل اليوم."}, "")
```

## Automation key or signed key

```go
// An automation key («مفتاح الأتمتة», Settings → API keys): bearer only, nothing is signed.
client := hadir.NewAutomation(os.Getenv("HADIR_KEY"))

// A messaging, commerce or accounting key with its signing secret: every call is signed.
client := hadir.New(os.Getenv("HADIR_KEY"), os.Getenv("HADIR_SECRET"))
```

## Fallback send and transfer messages

```go
// When WhatsApp's 24-hour window is closed and there is no template, ask for another channel.
msg, err := client.Messaging.SendMessage(ctx, map[string]any{"conversation_id": 1842, "text": "طلبك جاهز.", "fallback": true}, "")

// Bank-transfer messages read by Hadir (needs the transfer_messages permission on the key).
page, err := client.Messaging.ListTransferMessages(ctx, url.Values{"limit": {"20"}})
```

## Accounting

Read invoices, balances and payments from the accounting systems connected to Hadir (Odoo, ERPNext, Daftra, Qoyod, Zoho Books) with an **accounting** key, and record a payment on an invoice with a write key. **Writes work for Odoo and ERPNext only, for now.**

```go
conns, _ := client.Accounting.ListAccountingConnections(ctx)
// pick the Odoo or ERPNext connection from conns, then:
balance, _ := client.Accounting.GetAccountingBalance(ctx, connID, customerID)
_ = balance

// Always pass your own idempotency key for a payment, and reuse it on a retry:
// a 503 system_unavailable means it may have been written.
_, err := client.Accounting.RecordAccountingPayment(ctx, connID, "881",
	map[string]any{"amount_minor": 35000, "currency": "SAR", "reference": "FT2612300001"}, "bank-FT2612300001")
```

A payment may be any part of the open amount: more than it is refused as `payment_refused` with `details.reason` `amount_exceeds_due` and the open amount in `details.amount_due`. The answer also carries the invoice after the payment (`status`, `amount_due`). A retry with the same key returns the first answer unchanged. Events: `after` to page on from where you stopped, or `latest` for the newest N. Odoo, Zoho Books, Qoyod and Daftra ids are digits; an ERPNext id is the document name.

Docs: <https://hadir.chat/en/developers/accounting>

## Errors

Refusals return `*hadirchat.Error`. Branch on `Code` (`validation_failed`, `outside_window`, `template_daily_cap`, …);
`Details`, `MessageAr`, `MessageEn` and `RetryAfter` carry the rest. Every code: <https://hadir.chat/en/developers/errors>.

## Retries

Writes always carry an `Idempotency-Key` (yours, or one per call). Network errors, `409`, `429` and `5xx` are retried up
to 3 times (`WithMaxRetries`), with growing waits and `Retry-After`, signed again each time with the same key.

## Webhooks

```go
raw, _ := io.ReadAll(r.Body)
event, err := hadirchat.ConstructEvent(raw, r.Header.Get("X-Hadir-Timestamp"), r.Header.Get("X-Hadir-Signature"), os.Getenv("HADIR_WEBHOOK_SECRET"))
// Drop repeats by r.Header.Get("X-Hadir-Delivery").
```

## بالعربية

مكتبة رسمية لواجهة حاضر البرمجية (الإصدار الأول): التجارة (متجرك أو نظامك الخاص) والمراسلة (الأتمتة) والمحاسبة (الفواتير والأرصدة والدفعات؛ الكتابة حاليًا في Odoo وERPNext فقط). توقّع كل استدعاء،
وتعيد محاولة عمليات الكتابة بأمان بقيمة `Idempotency-Key` نفسها، وتتحقق من الإشعارات الراجعة والأحداث التي يرسلها حاضر.

- التوثيق بالعربية: <https://hadir.chat/ar/developers>
- كل رموز الأخطاء وطريقة حلها: <https://hadir.chat/ar/developers/errors>

## License

MIT
