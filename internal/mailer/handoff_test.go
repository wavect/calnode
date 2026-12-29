package mailer

import (
	"net/url"
	"strings"
	"testing"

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
