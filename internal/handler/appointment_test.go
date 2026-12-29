package handler_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/calnode/calnode/internal/handoff"
)

func TestAppointmentRemindersBookingAndReschedule(t *testing.T) {
	for _, answer := range []string{"true", "false", "null", "unselected"} {
		t.Run(answer, func(t *testing.T) {
			h, database, key, _ := setupWorkspaceWithDB(t)
			slug, id := seedEventTypeHTTP(t, h, key)
			if _, err := database.Exec("INSERT INTO event_type_reminders(id,event_type_id,hours_before) VALUES('other',?,8)", id); err != nil {
				t.Fatal(err)
			}
			selected := answer != "unselected"
			if selected {
				h.SetAppointmentReminders(map[string]bool{id: true})
			}
			if _, err := database.Exec("UPDATE event_types SET location_type='google_meet',location_value='https://meet.google.com/abc-defg-hij' WHERE id=?", id); err != nil {
				t.Fatal(err)
			}
			if answer == "true" || answer == "false" {
				h.SetHandoff(handoff.Config{Version: "example-v2", Operator: "Example", Events: map[string]string{id: "intro"}, PrivacyZH: "https://example.invalid/zh/privacy/"})
			}
			start := futureAt(10, 10, 0)
			choice := ""
			if answer == "true" || answer == "false" {
				choice = fmt.Sprintf(`,"booking_consent":{"accepted":%s,"notice_version":"example-v2","lang":"zh"}`, answer)
			}
			body := fmt.Sprintf(`{"event_type_slug":%q,"start_at":%q,"name":"Guest","email":"guest@example.invalid","timezone":"Europe/Vienna","language":"zh"%s}`, slug, start.Format(time.RFC3339), choice)
			for range 2 {
				req := httptest.NewRequest(http.MethodPost, "/v1/bookings", strings.NewReader(body))
				req.Header.Set("Idempotency-Key", "appointment-test")
				res := httptest.NewRecorder()
				h.CreateBooking(res, req)
				if res.Code != 201 {
					t.Fatalf("booking failed: %s", res.Body)
				}
			}
			var bookingID, lang string
			if err := database.QueryRow("SELECT booking_id,locale FROM booking_attendees WHERE is_organizer=1").Scan(&bookingID, &lang); err != nil {
				t.Fatal(err)
			}
			if lang != "zh" { // Language selection is independent of the reminder profile.
				t.Fatal("reminder language", lang)
			}
			check := func(start time.Time) {
				t.Helper()
				want := []int{24, 1}
				if !selected {
					want = []int{8}
				}
				deadline := time.Now().Add(3 * time.Second)
				for time.Now().Before(deadline) {
					var count int
					if err := database.QueryRow("SELECT COUNT(*) FROM jobs WHERE type='reminder.send' AND status='pending'").Scan(&count); err != nil {
						t.Fatal(err)
					}
					ok := count == len(want)
					for _, offset := range want {
						var matches int
						if err := database.QueryRow(`SELECT COUNT(*) FROM jobs WHERE type='reminder.send' AND status='pending' AND run_at=? AND json_extract(payload,'$.hours_before')=? AND json_extract(payload,'$.booking_id')=?`, start.Add(-time.Duration(offset)*time.Hour).Format(time.RFC3339), offset, bookingID).Scan(&matches); err != nil {
							t.Fatal(err)
						}
						ok = ok && matches == 1
					}
					if ok {
						return
					}
					time.Sleep(10 * time.Millisecond)
				}
				t.Fatal("wrong native reminder plan")
			}
			check(start)
			newStart := futureAt(11, 14, 0)
			rec := patchReschedule(t, h, bookingID, newStart.Format(time.RFC3339), key)
			if rec.Code != 200 {
				t.Fatal(rec.Body)
			}
			check(newStart)
		})
	}
}
