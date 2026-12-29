package worker_test

import (
	"context"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/calnode/calnode/internal/booking"
	"github.com/calnode/calnode/internal/reminder"
	"github.com/calnode/calnode/internal/worker"
)

func TestAppointmentReminderSchedule(t *testing.T) {
	db, _ := setup(t)
	ctx := context.Background()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO event_types(id,user_id,slug,name,duration_minutes) VALUES('et','host-01','intro','Call',30)")
	start := time.Date(2030, 3, 31, 9, 0, 0, 0, time.UTC)
	exec("INSERT INTO bookings(id,event_type_id,host_id,start_at,end_at,status) VALUES('bk','et','host-01',?,?,'confirmed')", start.Format(time.RFC3339), start.Add(30*time.Minute).Format(time.RFC3339))
	plan := func(at, now time.Time) {
		t.Helper()
		if err := reminder.Schedule(ctx, db, "et", "bk", at, now); err != nil {
			t.Fatal(err)
		}
	}
	check := func(expected ...time.Time) {
		t.Helper()
		rows, err := db.Query("SELECT run_at FROM jobs WHERE type='reminder.send' AND status='pending' ORDER BY run_at")
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		count := 0
		for rows.Next() {
			var run string
			if err := rows.Scan(&run); err != nil {
				t.Fatal(err)
			}
			if count >= len(expected) || run != expected[count].Format(time.RFC3339) {
				t.Fatalf("unexpected run time %s, expected %v", run, expected)
			}
			count++
		}
		if rows.Err() != nil || count != len(expected) {
			t.Fatalf("jobs=%d want %d, err=%v", count, len(expected), rows.Err())
		}
	}
	for _, tc := range []struct {
		lead  time.Duration
		hours []int
	}{
		{48 * time.Hour, []int{24, 1}}, {26 * time.Hour, []int{24, 1}}, {26*time.Hour - time.Second, []int{1}},
		{24 * time.Hour, []int{1}}, {3 * time.Hour, []int{1}}, {3*time.Hour - time.Second, nil}, {30 * time.Minute, nil}, {-time.Hour, nil},
	} {
		exec("DELETE FROM jobs")
		plan(start, start.Add(-tc.lead))
		plan(start, start.Add(-tc.lead))
		var want []time.Time
		for _, h := range tc.hours {
			want = append(want, start.Add(-time.Duration(h)*time.Hour))
		}
		check(want...)
	}
	now := start.Add(-48 * time.Hour)
	plan(start, now)
	exec("UPDATE jobs SET status='done' WHERE json_extract(payload,'$.hours_before')=24")
	plan(start, now)
	check(start.Add(-time.Hour))
	exec("INSERT INTO jobs(id,type,payload,run_at,status) VALUES('old','reminder.send','{\"booking_id\":\"bk\"}',?,'pending')", start.Format(time.RFC3339))
	moved := start.Add(3 * time.Hour)
	exec("UPDATE bookings SET start_at=? WHERE id='bk'", moved.Format(time.RFC3339))
	plan(moved, now)
	plan(start, now) // delayed original goroutine
	check(moved.Add(-24*time.Hour), moved.Add(-time.Hour))
	exec("UPDATE bookings SET start_at=?,payment_status='pending' WHERE id='bk'", start.Format(time.RFC3339))
	exec("DELETE FROM jobs")
	plan(start, now)
	check()
	exec("UPDATE bookings SET payment_status='paid' WHERE id='bk'")
	plan(start, now)
	check(start.Add(-24*time.Hour), start.Add(-time.Hour))
}

func TestAppointmentReminderDelivery(t *testing.T) {
	for _, tc := range []struct {
		name, lang, subject, action string
		hours                       int
	}{
		{"German", "de", "Automatische Terminerinnerung", "Am Gespräch teilnehmen", 24},
		{"English", "en", "Automated reminder", "Join meeting", 1},
		{"Spanish", "es", "Recordatorio automático", "Unirse a la reunión", 24},
		{"Chinese", "zh", "自动会议提醒", "加入会议", 1},
		{"phone", "de", "Automatische Terminerinnerung", "Wir rufen dich", 1},
		{"missing", "en", "Automated reminder", "check your invitation", 1},
		{"unsafe", "en", "Automated reminder", "check your invitation", 1},
		{"cancel", "en", "", "", 1}, {"stale", "en", "", "", 24}, {"moved back", "en", "", "", 1}, {"late", "en", "", "", 1}, {"past", "en", "", "", 1},
		{"duplicate booker", "en", "", "", 1}, {"archived host", "de", "", "", 24}, {"host off", "en", "", "", 24}, {"profile off", "en", "", "", 1}, {"unpaid", "en", "", "", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, svc := setup(t)
			ctx := context.Background()
			exec := func(q string, args ...any) {
				t.Helper()
				if _, err := db.Exec(q, args...); err != nil {
					t.Fatal(err)
				}
			}
			start := time.Now().UTC().Truncate(time.Second).Add(time.Duration(tc.hours)*time.Hour - time.Minute)
			if tc.name == "late" {
				start = start.Add(-9 * time.Minute)
			}
			if tc.name == "past" {
				start = start.Add(-time.Hour)
			}
			exec("INSERT INTO event_types(id,user_id,slug,name,duration_minutes,location_type,msg_reminder,subj_reminder) VALUES('et','host-01','intro','Call & Review',30,'google_meet','custom-note','custom-subject')")
			exec("INSERT INTO bookings(id,event_type_id,host_id,start_at,end_at,status,location_value) VALUES('bk','et','host-01',?,?,'confirmed','https://meet.example.invalid/room')", start.Format(time.RFC3339), start.Add(30*time.Minute).Format(time.RFC3339))
			exec("INSERT INTO booking_attendees(id,booking_id,name,email,iana_timezone,is_organizer,locale) VALUES('a','bk','Guest','guest@example.invalid','Europe/Vienna',1,?)", tc.lang)
			exec("UPDATE bookings SET updated_at=?", start.Add(-48*time.Hour).Format(time.RFC3339))
			if err := reminder.Schedule(ctx, db, "et", "bk", start, start.Add(-48*time.Hour)); err != nil {
				t.Fatal(err)
			}
			// For the 1h case the worker also sees a missed 24h job. It must not catch up.
			switch tc.name {
			case "duplicate booker":
				exec("INSERT INTO booking_attendees(id,booking_id,name,email,is_organizer) VALUES('b','bk','Other','other@example.invalid',1)")
			case "archived host":
				exec("UPDATE users SET archived_at=CURRENT_TIMESTAMP")
			case "host off":
				exec("UPDATE users SET notify_reminder=0")
			case "cancel":
				exec("UPDATE bookings SET status='cancelled'")
			case "unpaid":
				exec("UPDATE bookings SET payment_status='pending'")
			case "moved back":
				exec("UPDATE bookings SET updated_at=?", time.Now().UTC().Format(time.RFC3339Nano))
			case "stale":
				exec("UPDATE bookings SET start_at=?", start.Add(time.Hour).Format(time.RFC3339))
			case "phone":
				exec("UPDATE bookings SET location_type='phone',location_value='tel:+43123456789'")
			case "missing":
				exec("UPDATE bookings SET location_value=NULL")
			case "unsafe":
				exec("UPDATE bookings SET location_value='javascript:invalid'")
			}
			original, err := booking.New(db).IssueManageToken(ctx, "bk")
			if err != nil {
				t.Fatal(err)
			}
			m := &captureMailer{}
			w := worker.New(db, svc, slog.Default(), worker.WithMailer(m), worker.WithPublicURL("https://book.example.invalid"), worker.WithAppointmentReminders(map[string]bool{"et": tc.name != "profile off"}))
			w.Poll(ctx)
			w.Poll(ctx)
			if tc.subject == "" {
				if len(m.sent) != 0 {
					t.Fatal("unexpected email")
				}
				return
			}
			if len(m.sent) != 1 {
				t.Fatalf("sent %d, want 1", len(m.sent))
			}
			msg := m.sent[0]
			if len(msg.To) != 1 || msg.To[0] != "guest@example.invalid" || strings.Contains(msg.Subject, "Call & Review") || !strings.Contains(msg.Text, msg.Subject) || !strings.Contains(msg.HTML, msg.Subject) {
				t.Error("wrong recipient or subject")
			}
			zone := "Europe/Vienna"
			if tc.lang == "de" {
				zone = "Wien"
			}
			for _, body := range []string{msg.Text, msg.HTML} {
				for _, need := range []string{tc.action, tc.subject, zone, "https://book.example.invalid/manage/"} {
					if !strings.Contains(body, need) {
						t.Errorf("missing %s", need)
					}
				}
				for _, bad := range []string{"custom-", "javascript:", "tel:+", "recording", "consent", "meeting-recording", original} {
					if strings.Contains(body, bad) {
						t.Error("unexpected content")
					}
				}
				if strings.HasPrefix(tc.name, "English") && strings.Contains(body, "What would you like") {
					t.Error("prep repeated")
				}
			}
			if !strings.Contains(msg.HTML, `lang="`+tc.lang+`"`) || !strings.Contains(msg.HTML, "Call &amp; Review") {
				t.Error("HTML locale or escaping")
			}
			link := regexp.MustCompile(`https://book\.example\.invalid/manage/([0-9a-f]{64})`).FindStringSubmatch(msg.Text)
			if len(link) != 2 {
				t.Fatal("no management link")
			}
			for _, token := range []string{original, link[1]} {
				if _, err := booking.New(db).ValidateManageToken(ctx, token); err != nil {
					t.Error("invalid token")
				}
			}
			var exposed int
			if err := db.QueryRow("SELECT COUNT(*) FROM jobs WHERE instr(payload,?)>0", link[1]).Scan(&exposed); err != nil || exposed != 0 {
				t.Fatal("unexpected token in queue")
			}
		})
	}
}

func TestAppointmentConcurrentScheduleAndPoll(t *testing.T) {
	db, svc := setup(t)
	ctx := context.Background()
	start := time.Now().UTC().Truncate(time.Second).Add(59*time.Minute + 500*time.Millisecond)
	created := start.Add(-48 * time.Hour)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO event_types(id,user_id,slug,name,duration_minutes) VALUES('et','host-01','intro','Call',30)")
	exec("INSERT INTO bookings(id,event_type_id,host_id,start_at,end_at,status,updated_at) VALUES('bk','et','host-01',?,?,'confirmed',?)", start.Format(time.RFC3339Nano), start.Add(30*time.Minute).Format(time.RFC3339Nano), created.Format(time.RFC3339Nano))
	exec("INSERT INTO booking_attendees(id,booking_id,name,email,iana_timezone,is_organizer) VALUES('a','bk','Guest','guest@example.invalid','UTC',1)")
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if err := reminder.Schedule(ctx, db, "et", "bk", start, created); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	var count int
	var runAt string
	if err := db.QueryRow("SELECT COUNT(*),max(run_at) FROM jobs WHERE type='reminder.send'").Scan(&count, &runAt); err != nil || count != 2 || runAt != start.Add(-time.Hour+time.Second).Format(time.RFC3339) {
		t.Fatal(count, runAt, err)
	}
	var inboxes [2]captureMailer
	for i := range inboxes {
		w := worker.New(db, svc, slog.Default(), worker.WithMailer(&inboxes[i]), worker.WithAppointmentReminders(map[string]bool{"et": true}))
		wg.Go(func() { w.Poll(ctx) })
	}
	wg.Wait()
	if len(inboxes[0].sent)+len(inboxes[1].sent) != 1 {
		t.Fatal("duplicate or lost reminder")
	}
}
