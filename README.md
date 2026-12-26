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

مكتبة رسمية لواجهة حاضر البرمجية (الإصدار الأول): التجارة (متجرك أو نظامك الخاص) والمراسلة (الأتمتة). توقّع كل استدعاء،
وتعيد محاولة عمليات الكتابة بأمان بقيمة `Idempotency-Key` نفسها، وتتحقق من الإشعارات الراجعة والأحداث التي يرسلها حاضر.

- التوثيق بالعربية: <https://hadir.chat/ar/developers>
- كل رموز الأخطاء وطريقة حلها: <https://hadir.chat/ar/developers/errors>

## License

MIT
