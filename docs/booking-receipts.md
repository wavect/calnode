# Optional booking receipt panel

The hosted form, inline widget and popup can show one attributed quotation, one dated ranking and three to five client marks below an independently confirmed appointment. The panel has no links, secondary call to action, remote resource, script configuration or analytics. It does not modify invitations, mail, payment, recording decisions or the booking response.

## Setup

Leave `BOOKING_RECEIPT_FILE` empty to keep the original receipt. To opt in, set it to the absolute path of a local regular JSON file and restart the HTTP server. Demo mode ignores it. A missing or invalid file disables the panel and logs a warning without the file contents. To turn the panel off, clear the setting and restart. Reload any open forms and let embedded script caches refresh.

Use **public material only**. Obtain permission for the marks and attribution and keep the dated evidence for every claim. The following structure is illustrative. Replace each PNG placeholder with the base64 encoding of a complete local PNG, without a data URL prefix.

```json
{
  "marks": [
    {"name":"Client A","png":"<base64 PNG>"},
    {"name":"Client B","png":"<base64 PNG>"},
    {"name":"Client C","png":"<base64 PNG>"}
  ],
  "events": {
    "intro": {
      "quote":"A short, approved quotation.",
      "quote_lang":"en",
      "attribution":"Name, role and organization",
      "locales": {
        "en": {
          "confirmed":"Booking confirmed",
          "back":"Back to calendar",
          "clients":"Selected clients",
          "ranking":"Directory · position, country and category · date checked"
        }
      }
    }
  }
}
```

- The file limit is 384 KiB. Provide three to five named marks. Each PNG can be at most 48 KiB and 1024 × 512 pixels. The server decodes and re-encodes each image, discarding metadata and limiting the output to 64 KiB per mark. The browser builds only PNG data URLs. Sites embedding the widget must permit `data:` for images.
- Up to 32 exact event slugs and 32 locales per event are supported. Language keys and the original quotation language use two or three lowercase letters. Provide the quotation once in its original language, a named attribution and localized labels. Use an explicit `lang=zh` for Chinese. An event or resolved language without a matching entry shows the ordinary confirmation.
- Use plain text. Unknown fields, control characters, angle brackets and blank labels are rejected. Limits in characters are 280 for the quotation, 140 for attribution, 160 for ranking, 80 per mark name and 64 for other labels. No URL field or HTML snippet is supported.

## Delivery and checks

The server includes the public data in the selected free event’s hosted page or in a widget’s existing public event lookup with `receipt=1`. No new endpoint is required. Ordinary API lookups omit the panel. Assets therefore reach matching forms before a booking, but the client only inserts the section on a fresh HTTP 201 with a confirmed matching event, start and end. No receipt panel is shown on checkout, payment return, replay, assistant chat, errors or management pages. Returning to the calendar clears it. This is a point-in-time receipt, with no background polling for subsequent booking changes.

Selected hosted pages disable injected tracking and use private, non-cacheable responses. On external embeds the operator must keep third-party tracking away from the booking form and receipt. The existing booking callback remains unchanged.

Use synthetic appointments to check short viewports, keyboard navigation, cancelled or stale responses, returning to the picker and a second booking. Automated checks include `go test ./internal/handler -run TestReceipt` and `node --test internal/handler/assets/receipt.test.js`.
