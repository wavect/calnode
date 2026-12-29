package mailer

import (
	"html"
	"strings"
	"testing"
	"time"

	"github.com/calnode/calnode/internal/i18n"
)

func TestAppointmentLifecycleAlternatives(t *testing.T) {
	d, db := designFixture(t)
	d.StartAt = time.Date(2027, 1, 12, 9, 0, 0, 0, time.UTC)
	d.EndAt = d.StartAt.Add(30 * time.Minute)
	d.OrganizerTimezone = "Europe/Vienna"
	d.HostName = "Alex"
	d.LocationValue = "https://video.example.invalid/session"
	d.ManageURL = "https://book.example.invalid/manage"
	d.PreviousStartAt = d.StartAt.Add(-24 * time.Hour)
	d.EventTypeName = "Private event name"
	for _, lang := range []string{"en", "de", "es", "zh", "el", "fr", "fr-CA", "it", "nl", "pl", "pt", "sv"} {
		d.Locale = i18n.Get(lang)
		if d.LocaleCode() != lang {
			t.Fatal("missing translation", lang)
		}
		c := mailCopy(lang)
		for _, tc := range []struct{ kind, subject string }{{"confirmation", c.Confirmed}, {"reschedule", c.Moved}, {"cancellation", c.Cancelled}, {"reminder", c.Reminder}, {"24h", c.Day}, {"1h", c.Hour}} {
			msg := bookingMessage(tc.kind, d, false)
			if tc.kind == "24h" {
				msg = appointmentMessage(t, d, 24)
			}
			if tc.kind == "1h" {
				msg = appointmentMessage(t, d, 1)
			}
			if msg.Subject != tc.subject || strings.Contains(msg.Subject, d.EventTypeName) || strings.Contains(msg.Subject, d.HostName) || !strings.Contains(msg.HTML, `lang="`+lang+`"`) {
				t.Fatal("wrong language or subject", lang, tc.kind)
			}
			for _, body := range []string{msg.Text, html.UnescapeString(msg.HTML)} {
				if !strings.Contains(body, tc.subject) || !strings.Contains(body, "UTC+01:00") || !strings.Contains(body, d.EventTypeName) || strings.Contains(body, d.LocationValue) != (tc.kind != "cancellation") || strings.Contains(body, d.ManageURL) != (tc.kind != "cancellation") {
					t.Fatal("action or alternative mismatch", lang, tc.kind)
				}
				if lang == "de" && (!strings.Contains(body, "Di., 12. Jan. 2027, 10:00–10:30 Uhr") || !strings.Contains(body, "Mit Alex")) {
					t.Fatal("German copy", tc.kind)
				}
			}
			inspectAppointment(t, msg, false)
		}
	}
	if _, err := db.Exec(exampleGrant); err != nil {
		t.Fatal(err)
	}
	d.Locale = i18n.Get("de")
	d.Design.OperatorLanguage = "de"
	d.PrivateHostURL = "https://host.example.invalid/admin"
	d.Reassigned = true
	inspectAppointment(t, appointmentMessage(t, d, 0), false)
	d.OrganizerName = ""
	for _, kind := range []string{"confirmation", "reschedule", "cancellation"} {
		msg := bookingMessage(kind, d, true)
		for _, body := range []string{msg.Text, msg.HTML} {
			if !strings.Contains(body, d.OrganizerEmail) || strings.Contains(body, d.ManageURL) || strings.Contains(body, d.PrivateHostURL) != (kind == "confirmation") {
				t.Fatal(kind)
			}
		}
		inspectAppointment(t, msg, false)
	}
	d.Reassigned = false
	for _, kind := range []string{"confirmation", "reschedule", "cancellation", "reminder"} {
		preview := BookingPreview(kind, d)
		if !strings.HasPrefix(preview.Subject, "[TEST] ") || len(preview.Attachments) != 0 {
			t.Fatal(kind)
		}
		inspectAppointment(t, preview, false)
	}
}

func TestAccountMailAlternatives(t *testing.T) {
	d, db := designFixture(t)
	if _, err := db.Exec(exampleGrant); err != nil {
		t.Fatal(err)
	}
	for _, lang := range []string{"de", "en"} {
		design := d.Design
		design.OperatorLanguage = lang
		link := "https://example.invalid/account/one-time"
		to := d.OrganizerEmail
		variants := []Message{design.Login(to, link), design.PasswordReset(to, link), design.TeamInvite(to, link, "<Admin>"), design.DeliveryTest(to)}
		for i, msg := range variants {
			if len(msg.To) != 1 || msg.To[0] != to || strings.Contains(msg.Subject, "@") || strings.Contains(msg.Subject, "one-time") || strings.Contains(msg.HTML, "<Admin>") || !strings.Contains(msg.HTML, `lang="`+lang+`"`) {
				t.Fatal(lang, i)
			}
			for _, body := range []string{msg.Text, html.UnescapeString(msg.HTML)} {
				if strings.Contains(body, link) != (i < 3) || !strings.Contains(body, msg.Subject) {
					t.Fatal("account action mismatch", lang, i)
				}
			}
			inspectAppointment(t, msg, false)
		}
	}
}
