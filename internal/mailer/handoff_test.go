package mailer

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/calnode/calnode/internal/handoff"
	"github.com/calnode/calnode/internal/i18n"
)

func TestHandoffNotices(t *testing.T) {
	for _, tc := range []struct{ lang, link, phrase string }{
		{"de", "https://example.invalid/de/privacy/#meeting-recording", "keine Einwilligung"},
		{"en", "https://example.invalid/privacy/#meeting-recording", "does not give consent"},
	} {
		d := BookingData{Notice: (handoff.Config{ToolName: "Example Notes", PrivacyEN: "https://example.invalid/privacy/#meeting-recording", PrivacyDE: "https://example.invalid/de/privacy/#meeting-recording"}).Notice(tc.lang), Locale: i18n.Get(tc.lang), CustomNote: "Existing note", BookingID: "synthetic"}
		check := func(s string) {
			t.Helper()
			if !strings.Contains(s, tc.link) || !strings.Contains(s, tc.phrase) {
				t.Errorf("missing %s notice in %s", tc.lang, s)
			}
		}
		for _, typ := range []string{"confirmation", "reschedule"} {
			_, body, html, ok := RenderBody(typ, d)
			if !ok || !strings.Contains(body, d.CustomNote) || !strings.Contains(html, d.CustomNote) {
				t.Fatal("missing existing note")
			}
			check(body)
			check(html)
			if !strings.Contains(html, `href="`+tc.link+`"`) {
				t.Fatal("link is not clickable")
			}
		}
		check(d.InviteDescription())
		check(strings.ReplaceAll(string(BuildICS(d, "REQUEST")), "\r\n ", ""))
		for _, raw := range []string{d.GoogleCalURL(), d.OutlookCalURL()} {
			decoded, err := url.QueryUnescape(raw)
			if err != nil {
				t.Fatal(err)
			}
			check(decoded)
		}
	}
}

func TestHandoffPrivateLinksAndCalendarCopies(t *testing.T) {
	for _, lang := range []string{"de", "en", "es", "zh"} {
		cfg := handoff.Config{ToolName: "Test", PrivacyEN: "https://example.invalid/en", PrivacyDE: "https://example.invalid/de", PrivacyES: "https://example.invalid/es", PrivacyZH: "https://example.invalid/zh"}
		d := BookingData{BookingID: "synthetic", Notice: cfg.Notice(lang), Locale: i18n.BookingLocale(lang), HostEmail: "host@example.invalid", OrganizerEmail: "guest@example.invalid", EventTypeName: strings.Repeat("测试", 27), OrganizerName: "Guest", HostName: "Host", ManageURL: "https://example.invalid/manage/private-action", LocationValue: "https://example.invalid/join", PrivateHostURL: "https://example.invalid/private-controls", AttachICS: true}
		for _, fn := range []func(context.Context, Mailer, BookingData) error{SendConfirmationToAttendee, SendRescheduleToAttendee, SendConfirmationToHost, SendRescheduleToHost, SendCancellationToHost, SendCancellationToAttendee} {
			m := &appointmentCapture{}
			if err := fn(t.Context(), m, d); err != nil {
				t.Fatal(err)
			}
			msg := m.msg
			if len(msg.To) != 1 || len(msg.Attachments) != 1 {
				t.Fatal("wrong recipients or invitation count")
			}
			ics := string(msg.Attachments[0].Content)
			for _, line := range strings.Split(ics, "\r\n") {
				if len(line) > 75 || !utf8.ValidString(line) {
					t.Fatal("broken multilingual calendar fold")
				}
			}
			full := strings.ReplaceAll(ics, "\r\n ", "")
			if strings.Contains(full, "private-") {
				t.Fatal("private link in ICS")
			}
			cancel := strings.Contains(full, "STATUS:CANCELLED")
			if cancel && strings.Contains(full, "LOCATION:") {
				t.Fatal("cancelled invite still includes meeting link")
			}
			host := msg.To[0] == d.HostEmail
			for _, body := range []string{msg.Text, msg.HTML} {
				if strings.Contains(body, "template render error") || body == "" {
					t.Fatal("render failed")
				}
				if host && strings.Contains(body, "private-action") || !host && strings.Contains(body, "private-controls") {
					t.Fatal("recipient crossed")
				}
				if !host && !cancel && (strings.Count(body, "private-action") != 1 || !strings.Contains(body, "https://example.invalid/"+lang)) {
					t.Fatal("missing or repeated management or privacy link", lang)
				}
			}
			if !host && !strings.Contains(msg.HTML, `lang="`+lang+`"`) {
				t.Fatal("wrong email locale")
			}
		}
		for _, raw := range []string{d.GoogleCalURL(), d.OutlookCalURL(), d.InviteDescription()} {
			body, err := url.QueryUnescape(raw)
			if err != nil || strings.Contains(body, "private-") {
				t.Fatal("exported private link")
			}
		}
	}
}
