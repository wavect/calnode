package handler_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/calnode/calnode/internal/handler"
)

func receiptFixture(t *testing.T, slug string) string {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 20, 10))); err != nil {
		t.Fatal(err)
	}
	logo := base64.StdEncoding.EncodeToString(buf.Bytes())
	return fmt.Sprintf(`{"marks":[{"name":"One","png":%[1]q},{"name":"Two","png":%[1]q},{"name":"Three","png":%[1]q}],
 "events":{%[2]q:{"quote":"A sample quotation","quote_lang":"en","attribution":"Example reviewer",
 "locales":{"de":{"ranking":"Example · 2025","confirmed":"Bestätigt","back":"Kalender","clients":"Kunden"},
 "zh":{"ranking":"Example · 2025","confirmed":"已确认","back":"日历","clients":"客户"}}}}}`, logo, slug)
}

func TestReceiptValidation(t *testing.T) {
	var h handler.Handler
	if h.LoadReceiptFile("") != nil || h.LoadReceiptFile("relative.json") == nil {
		t.Fatal("path handling")
	}
	file := filepath.Join(t.TempDir(), "receipt.json")
	valid := receiptFixture(t, "intro")
	for _, bad := range []string{
		"{}", valid + "{}", strings.Repeat("x", 384<<10+1),
		strings.Replace(valid, "Example reviewer", "<script>", 1),
		strings.Replace(valid, "Example reviewer", strings.Repeat("a", 141), 1),
		strings.Replace(valid, "iVBOR", "https://example.invalid/", 1),
		strings.Replace(valid, "iVBOR", "aaaaa", 1),
		strings.Replace(valid, "intro", "*", 1),
		strings.Replace(valid, `"marks":`, `"html":"x","marks":`, 1),
		strings.Replace(valid, `"name":"Two"`, `"name":"Two","src":"https://example.invalid/"`, 1),
		strings.Replace(valid, "Kunden", "", 1),
	} {
		if err := os.WriteFile(file, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if h.LoadReceiptFile(file) == nil {
			t.Fatal("unexpectedly accepted invalid receipt")
		}
	}
}

func TestReceiptSurfaces(t *testing.T) {
	h, d, key, _ := setupWorkspaceWithDB(t)
	slug, id := seedEventTypeHTTP(t, h, key)
	query := func(hosted bool, params string) string {
		t.Helper()
		req := httptest.NewRequest("GET", "/test?"+params, nil)
		req.SetPathValue("slug", slug)
		rec := httptest.NewRecorder()
		if hosted {
			h.BookPage(rec, req)
		} else {
			h.PublicEventType(rec, req)
		}
		if rec.Code != 200 {
			t.Fatal(rec.Code)
		}
		return rec.Body.String()
	}
	check := func(want bool) {
		t.Helper()
		for _, hosted := range []bool{false, true} {
			for _, lang := range []string{"en", "de", "zh"} {
				raw := query(hosted, "receipt=1&lang="+lang)
				if strings.Contains(raw, "A sample quotation") != (want && lang != "en") {
					t.Fatalf("hosted=%v lang=%s enabled=%v", hosted, lang, want)
				}
			}
		}
		if strings.Contains(query(false, "lang=de"), "receipt_panel") {
			t.Fatal("ordinary public response enlarged")
		}
	}
	check(false)
	path := filepath.Join(t.TempDir(), "receipt.json")
	install := func(slug string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(receiptFixture(t, slug)), 0600); err != nil {
			t.Fatal(err)
		}
		if err := h.LoadReceiptFile(path); err != nil {
			t.Fatal(err)
		}
	}
	install("unselected")
	check(false)
	install(slug)
	check(true)
	var info struct {
		Panel struct {
			EventID string `json:"event_id"`
			Lang    string `json:"lang"`
		} `json:"receipt_panel"`
	}
	if err := json.Unmarshal([]byte(query(false, "receipt=1&lang=zh")), &info); err != nil || info.Panel.EventID != id || info.Panel.Lang != "zh" {
		t.Fatal("mismatched receipt")
	}
	body := fmt.Sprintf(`{"event_type_slug":%q,"start_at":%q,"name":"Guest","email":"guest@example.invalid","language":"de"}`, slug, futureAt(14, 10, 0).Format(time.RFC3339))
	for i := range 2 {
		req := httptest.NewRequest("POST", "/v1/bookings", strings.NewReader(body))
		req.Header.Set("Idempotency-Key", "synthetic")
		rec := httptest.NewRecorder()
		h.CreateBooking(rec, req)
		if rec.Code != 201 || strings.Contains(rec.Body.String(), "receipt_panel") || strings.Contains(rec.Body.String(), "sample quotation") {
			t.Fatal("unexpected create response", rec.Code)
		}
		if i == 1 && rec.Header().Get("Access-Control-Expose-Headers") != "Idempotency-Replayed" {
			t.Fatal("widget cannot see replay header")
		}
	}
	if _, err := d.Exec("UPDATE event_types SET price_cents=500"); err != nil {
		t.Fatal(err)
	}
	check(false)
	if _, err := d.Exec("UPDATE event_types SET price_cents=0"); err != nil {
		t.Fatal(err)
	}
	if h.LoadReceiptFile("relative.json") == nil {
		t.Fatal("bad replacement")
	}
	check(false)
}
