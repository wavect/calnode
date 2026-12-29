package mailer

import (
	"context"
	"html"
	"strings"
	"testing"
	"time"

	"github.com/calnode/calnode/internal/i18n"
)

type appointmentCapture struct{ msg Message }

func (m *appointmentCapture) Send(_ context.Context, msg Message) error { m.msg = msg; return nil }

func TestAppointmentReminderTimeZones(t *testing.T) {
	for _, tc := range []struct{ utc, zone, lang, clock, offset string }{
		{"2030-03-30T09:00:00Z", "Europe/Vienna", "de", "10:00", "UTC+01:00"},
		{"2030-03-31T09:00:00Z", "Europe/Vienna", "de", "11:00", "UTC+02:00"},
		{"2030-03-31T00:50:00Z", "Europe/Vienna", "de", "01:50 UTC+01:00", "03:20 UTC+02:00"},
		{"2030-03-31T09:00:00Z", "Asia/Shanghai", "zh", "2030年3月31日 17:00", "UTC+08:00"},
		{"2030-03-31T09:00:00Z", "unknown", "en", "9:00 AM", "UTC+00:00"},
	} {
		start, err := time.Parse(time.RFC3339, tc.utc)
		if err != nil {
			t.Fatal(err)
		}
		d := BookingData{StartAt: start, EndAt: start.Add(30 * time.Minute), OrganizerTimezone: tc.zone, Locale: i18n.Get(tc.lang), LocationValue: "https://meet.example.invalid/room"}
		for _, hours := range []int{24, 1} {
			m := &appointmentCapture{}
			if err := SendAppointmentReminder(context.Background(), m, d, tc.lang, "google_meet", hours); err != nil {
				t.Fatal(err)
			}
			for _, body := range []string{m.msg.Text, html.UnescapeString(m.msg.HTML)} {
				if !strings.Contains(body, tc.clock) || !strings.Contains(body, tc.offset) || !strings.Contains(body, d.LocationValue) || strings.Contains(body, appointmentText[tc.lang].Preparation) != (hours == 24) {
					t.Errorf("wrong time, join link or prep line for %s in %s at %dh: %s", tc.utc, tc.zone, hours, body)
				}
			}
		}
	}
}
