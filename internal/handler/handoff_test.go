package handler_test

import (
	"context"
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
