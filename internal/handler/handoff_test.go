package handler_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/calnode/calnode/internal/calendar"
	"github.com/calnode/calnode/internal/handoff"
	"github.com/calnode/calnode/internal/mailer"
)

type handoffMail chan mailer.Message

func (m handoffMail) Send(_ context.Context, msg mailer.Message) error {
	if msg.To[0] == "booker@example.invalid" {
		m <- msg
	}
	return nil
}

func TestHandoffBooking(t *testing.T) {
	for _, tc := range []struct {
		name, lang, phone, link string
		enable                  bool
	}{
		{"off", "en", "", "", false},
		{"German", "de", "", "https://example.invalid/de/privacy/#meeting-recording", true},
		{"fallback", "es", "", "https://example.invalid/privacy/#meeting-recording", true},
		{"telephone", "en", "+43 123 456 789", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, database, key, host := setupWorkspaceWithDB(t)
			slug, id := seedEventTypeHTTP(t, h, key)
			if _, err := database.Exec("UPDATE event_types SET location_type='google_meet',allow_phone_call=1 WHERE id=?", id); err != nil {
				t.Fatal(err)
			}
			if _, err := database.Exec(`INSERT INTO calendar_connections (id,user_id,provider,access_token_enc,calendar_id,is_destination) VALUES ('conn',?,'google','test','primary',1)`, host); err != nil {
				t.Fatal(err)
			}
			if tc.enable {
				h.SetHandoff(handoff.Config{ToolName: "Example Notes", PrivacyEN: "https://example.invalid/privacy/#meeting-recording", PrivacyDE: "https://example.invalid/de/privacy/#meeting-recording", Events: map[string]string{id: "intro"}})
			}
			page := httptest.NewRequest(http.MethodGet, "/book/"+slug+"?lang="+tc.lang, nil)
			page.SetPathValue("slug", slug)
			out := httptest.NewRecorder()
			h.BookPage(out, page)
			if out.Code != 200 || strings.Contains(out.Body.String(), "Example Notes") != tc.enable || !strings.Contains(out.Body.String(), tc.link) {
				t.Fatal("incorrect hosted booking notice")
			}
			p := telephoneCalendar{events: make(chan calendar.CreateEventParams, 2)}
			cal := calendar.NewService(database)
			cal.Register(p)
			h.SetCalendar(cal)
			messages := make(handoffMail, 2)
			h.SetMailer(messages, "https://calendar.example.invalid")
			start := time.Now().UTC().AddDate(0, 0, 3).Format("2006-01-02") + "T10:00:00Z"
			body := fmt.Sprintf(`{"event_type_slug":%q,"start_at":%q,"name":"Booker","email":"booker@example.invalid","language":%q,"phone":%q}`, slug, start, tc.lang, tc.phone)
			for i := range 2 {
				req := httptest.NewRequest(http.MethodPost, "/v1/bookings", strings.NewReader(body))
				req.Header.Set("Idempotency-Key", "synthetic-booking-retry")
				rec := httptest.NewRecorder()
				h.CreateBooking(rec, req)
				if rec.Code != http.StatusCreated || (i == 1 && rec.Header().Get("Idempotency-Replayed") != "true") {
					t.Fatalf("booking %d: %s", rec.Code, rec.Body)
				}
			}
			var count int
			if err := database.QueryRow("SELECT count(*) FROM booking_handoff").Scan(&count); err != nil {
				t.Fatal(err)
			}
			if (count == 1) != (tc.link != "") || count > 1 {
				t.Fatalf("handoff count %d", count)
			}
			check := func(s string) {
				t.Helper()
				if tc.link == "" {
					if strings.Contains(s, "meeting-recording") || strings.Contains(s, "Example Notes") {
						t.Error("notice when off")
					}
				} else if !strings.Contains(s, tc.link) || !strings.Contains(s, "Example Notes") {
					t.Errorf("missing localized notice %s", tc.link)
				}
			}
			select {
			case ev := <-p.events:
				check(ev.Description)
			case <-time.After(3 * time.Second):
				t.Fatal("missing calendar invite")
			}
			select {
			case m := <-messages:
				check(m.Text)
				check(m.HTML)
			case <-time.After(3 * time.Second):
				t.Fatal("missing email")
			}
		})
	}
}

func TestHandoffOptionalChoice(t *testing.T) {
	h, database, key, _ := setupWorkspaceWithDB(t)
	slug, id := seedEventTypeHTTP(t, h, key)
	if _, err := database.Exec(`UPDATE event_types SET location_type='google_meet',location_value='https://meet.google.com/abc-defg-hij',allow_phone_call=1 WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	cfg := handoff.Config{
		ToolName: "Example Notes", Operator: "Example", Version: "example-v1", Events: map[string]string{id: "intro"},
		PrivacyEN: "https://example.invalid/en", PrivacyDE: "https://example.invalid/de",
		PrivacyES: "https://example.invalid/es", PrivacyZH: "https://example.invalid/zh",
	}
	public := func(lang string) *handoff.Offer {
		req := httptest.NewRequest("GET", "/v1/event-types/"+slug+"/public?lang="+lang, nil)
		req.SetPathValue("slug", slug)
		rec := httptest.NewRecorder()
		h.PublicEventType(rec, req)
		var response struct {
			Offer *handoff.Offer `json:"booking_consent"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		return response.Offer
	}
	if public("de") != nil {
		t.Fatal("off by default")
	}
	h.SetHandoff(cfg)
	for _, lang := range []string{"en", "de", "es", "zh"} {
		offer := public(lang)
		if offer == nil || offer.Version != "example-v1" || offer.Lang != lang || offer.PrivacyURL != "https://example.invalid/"+lang || offer.Label == "" || offer.Details == "" {
			t.Fatalf("bad %s offer: %+v", lang, offer)
		}
		req := httptest.NewRequest("GET", "/book/"+slug+"?lang="+lang, nil)
		req.SetPathValue("slug", slug)
		rec := httptest.NewRecorder()
		h.BookPage(rec, req)
		html := rec.Body.String()
		start := strings.Index(html, `<input id="recording-choice"`)
		if start < 0 {
			t.Fatal("missing checkbox")
		}
		input, _, _ := strings.Cut(html[start:], ">")
		if strings.Contains(input, "checked") || strings.Contains(input, "required") || !strings.Contains(input, `data-lang="`+lang+`"`) {
			t.Fatalf("unexpected input %s", input)
		}
	}
	yes := `{"accepted":true,"notice_version":"example-v1","lang":"es"}`
	for i, tc := range []struct {
		raw, phone string
		want       bool
	}{
		{yes, "", true},
		{`null`, "", false},
		{`{"accepted":false,"notice_version":"example-v1","lang":"de"}`, "", false},
		{`{"accepted":true,"notice_version":"old","lang":"de"}`, "", false},
		{`{"accepted":true,"notice_version":"example-v1","lang":"de","verified":true}`, "", false},
		{yes, "+1 202 555 0100", false},
	} {
		start := time.Now().UTC().AddDate(0, 0, i+2).Format("2006-01-02") + "T10:00:00Z"
		body := fmt.Sprintf(`{"event_type_slug":%q,"start_at":%q,"name":"Booker","email":"booker%d@example.invalid","language":"es","booking_consent":%s,"phone":%q}`, slug, start, i, tc.raw, tc.phone)
		req := httptest.NewRequest(http.MethodPost, "/v1/bookings", strings.NewReader(body))
		rec := httptest.NewRecorder()
		h.CreateBooking(rec, req)
		mustStatus(t, rec, 201, "optional choice")
		if strings.Contains(rec.Body.String(), "booking_consent") {
			t.Fatal("choice exposed in booking response")
		}
		var got int
		if err := database.QueryRow(`
            SELECT count(*) FROM booking_handoff h JOIN bookings b ON b.id=h.booking_id
            WHERE b.start_at=? AND h.consent_version='example-v1' AND h.consent_lang='es'
              AND h.consent_revision=1`, start).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if (got == 1) != tc.want {
			t.Fatalf("case %d got %d choices", i, got)
		}
	}
	if _, err := database.Exec("UPDATE event_types SET price_cents=500"); err != nil {
		t.Fatal(err)
	}
	if public("en") != nil {
		t.Fatal("paid booking received an offer")
	}
}
