package handoff

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/calnode/calnode/internal/booking"
	"github.com/calnode/calnode/internal/db"
	"github.com/calnode/calnode/internal/uid"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestHandoffOptIn(t *testing.T) {
	dir := t.TempDir()
	id := uid.New()
	t.Setenv("BOOKING_HANDOFF_DIR", dir)
	t.Setenv("BOOKING_HANDOFF_TOOL", "Example Notes")
	t.Setenv("BOOKING_HANDOFF_PRIVACY_EN", "https://example.invalid/privacy")
	t.Setenv("BOOKING_HANDOFF_PRIVACY_DE", "https://example.invalid/de/privacy")
	t.Setenv("BOOKING_HANDOFF_EVENTS", id+"=technical")
	t.Setenv("BOOKING_HANDOFF_ENABLED", "")
	t.Setenv("BOOKING_HANDOFF_LOCAL_CONSENT", "false")
	c, err := Load()
	check(t, err)
	if c.Dir != "" || len(c.Events) > 0 {
		t.Fatal("enabled without opt-in")
	}
	t.Setenv("BOOKING_HANDOFF_ENABLED", "true")
	c, err = Load()
	check(t, err)
	if c.Events[id] != "technical" {
		t.Fatal("missing mapping")
	}
	if c.Offer("de") != nil {
		t.Fatal("choice requires separate activation")
	}
	t.Setenv("BOOKING_HANDOFF_LOCAL_CONSENT", "true")
	for _, bad := range []string{"", "example-v1", "invalid", "example-v2-extra"} {
		t.Setenv("BOOKING_HANDOFF_CONSENT_VERSION", bad)
		legacy, err := Load()
		check(t, err)
		if legacy.Offer("de") != nil || legacy.Events[id] != "technical" {
			t.Fatal("old disclosure should disable only the choice")
		}
	}
	t.Setenv("BOOKING_HANDOFF_CONSENT_VERSION", "example-v2")
	t.Setenv("BOOKING_HANDOFF_OPERATOR", "Example")
	t.Setenv("BOOKING_HANDOFF_PRIVACY_ES", "https://example.invalid/es/privacy")
	t.Setenv("BOOKING_HANDOFF_PRIVACY_ZH", "https://example.invalid/zh/privacy")
	c, err = Load()
	check(t, err)
	if c.Offer("de") == nil || c.Offer("zh") == nil || c.Offer("unknown") != nil {
		t.Fatal("choice languages")
	}
	for _, link := range []string{"", "javascript:alert(1)", "https://user@example.invalid/path", "https://example.invalid/?private"} {
		t.Setenv("BOOKING_HANDOFF_PRIVACY_EN", link)
		if _, err := Load(); err == nil {
			t.Fatal("unsafe privacy URL")
		}
	}
	t.Setenv("BOOKING_HANDOFF_PRIVACY_EN", "https://example.invalid/privacy")
	for _, bad := range []string{"", "*=intro", id + "=other", id + "=intro," + id + "=technical"} {
		t.Setenv("BOOKING_HANDOFF_EVENTS", bad)
		if _, err := Load(); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	link := filepath.Join(t.TempDir(), "link")
	check(t, os.Symlink(dir, link))
	for _, bad := range []string{"relative", link, dir + "/.."} {
		if checkDir(bad) == nil {
			t.Fatal("unsafe outbox")
		}
	}
}

type fixture struct {
	db    *sql.DB
	cfg   Config
	id    string
	start time.Time
	path  string
}

func setup(t *testing.T, kind string) fixture {
	t.Helper()
	return setupChoice(t, kind, "", "", nil)
}

func setupChoice(t *testing.T, kind, version, lang string, accepted *bool) fixture {
	t.Helper()
	database, err := db.Open("sqlite://:memory:")
	check(t, err)
	t.Cleanup(func() { database.Close() })
	check(t, db.Migrate(database))
	host, et := uid.New(), uid.New()
	_, err = database.Exec("INSERT INTO users (id,email,name,iana_timezone) VALUES (?,'host@example.invalid','Host','UTC')", host)
	check(t, err)
	_, err = database.Exec("INSERT INTO event_types (id,user_id,slug,name,duration_minutes) VALUES (?,?,'demo','Call',30)", et, host)
	check(t, err)
	start := time.Date(2030, 4, 4, 10, 0, 0, 0, time.FixedZone("CEST", 7200))
	b, err := booking.New(database).Create(t.Context(), booking.CreateParams{
		EventTypeID: et, HostIDs: []string{host}, StartAt: start, EndAt: start.Add(30 * time.Minute),
		LocationType: "google_meet", HandoffKind: kind, ConsentVersion: version, ConsentLang: lang, ConsentAccepted: accepted,
		Organizer: booking.Attendee{Name: "Private name", Email: "booker@example.invalid", Locale: "de"},
	})
	check(t, err)
	cfg := Config{Dir: t.TempDir(), Version: version, Events: map[string]string{et: kind}}
	return fixture{database, cfg, b.ID, start, filepath.Join(cfg.Dir, b.ID+".json")}
}

func (f fixture) setURL(t *testing.T, url string) {
	t.Helper()
	_, err := f.db.Exec("UPDATE bookings SET location_value=? WHERE id=?", url, f.id)
	check(t, err)
}

func (f fixture) sync(t *testing.T, now time.Time) {
	t.Helper()
	check(t, syncOutbox(t.Context(), f.db, f.cfg, now))
	stamp, err := os.ReadFile(filepath.Join(f.cfg.Dir, ".ready"))
	check(t, err)
	if strings.TrimSpace(string(stamp)) != now.UTC().Format(time.RFC3339Nano) {
		t.Fatal("missing freshness timestamp")
	}
}

func (f fixture) verify(t *testing.T, file string) {
	t.Helper()
	data, err := os.ReadFile(f.path)
	check(t, err)
	info, err := os.Stat(f.path)
	check(t, err)
	if info.Mode().Perm() != 0600 {
		t.Fatal("outbox file is not private")
	}
	want, err := os.ReadFile("testdata/" + file + ".json")
	check(t, err)
	if !bytes.Equal(bytes.ReplaceAll(data, []byte(f.id), []byte("d80a3346-25a4-4f34-9295-13d79fc32ea8")), want) {
		t.Fatalf("unexpected %s snapshot %s", file, data)
	}
}

func (f fixture) absent(t *testing.T) {
	t.Helper()
	files, err := os.ReadDir(f.cfg.Dir)
	check(t, err)
	if len(files) != 0 && (len(files) != 1 || files[0].Name() != ".ready") {
		t.Fatalf("unexpected files %v", files)
	}
}

func TestHandoffLifecycle(t *testing.T) {
	f := setup(t, "intro")
	now := f.start.Add(-time.Hour)
	f.sync(t, now)
	f.absent(t) // link pending
	f.setURL(t, "https://meet.google.com/abc-defg-hij")
	// Simulate a failed publish after the database reserved revision 1.
	check(t, os.Mkdir(f.path, 0700))
	if syncOutbox(t.Context(), f.db, f.cfg, now) == nil {
		t.Fatal("expected rename failure")
	}
	if _, err := os.Stat(filepath.Join(f.cfg.Dir, ".ready")); !os.IsNotExist(err) {
		t.Fatal("failed pass marked ready")
	}
	check(t, os.Remove(f.path))
	f.sync(t, now)
	f.verify(t, "booked")
	check(t, os.Remove(f.path))
	f.sync(t, now)
	f.verify(t, "booked")
	svc := booking.New(f.db)
	_, err := svc.Reschedule(t.Context(), f.id, f.start.Add(time.Hour), f.start.Add(90*time.Minute))
	check(t, err)
	f.sync(t, now)
	f.verify(t, "rescheduled")
	token, err := svc.IssueManageToken(t.Context(), f.id)
	check(t, err)
	_, err = svc.CancelByToken(t.Context(), token, "private cancellation reason")
	check(t, err)
	f.sync(t, now)
	f.verify(t, "cancelled")
	f.sync(t, now.Add(6*24*time.Hour))
	f.verify(t, "cancelled")
	f.sync(t, now.Add(7*24*time.Hour))
	f.absent(t)
	var n int
	check(t, f.db.QueryRow("SELECT count(*) FROM booking_handoff").Scan(&n))
	if n != 0 {
		t.Fatal("handoff row retained")
	}
}

func TestHandoffNoBackfillAndExpiry(t *testing.T) {
	f := setup(t, "")
	f.setURL(t, "https://meet.google.com/abc-defg-hij")
	for id := range f.cfg.Events {
		f.cfg.Events[id] = "intro"
	}
	f.sync(t, f.start)
	f.absent(t)
	f = setup(t, "intro")
	f.setURL(t, "https://meet.google.com/abc-defg-hij")
	f.sync(t, f.start)
	f.verify(t, "booked")
	f.sync(t, f.start.Add(25*time.Hour))
	f.absent(t)
}

func TestHandoffSafety(t *testing.T) {
	f := setup(t, "technical")
	for _, bad := range []string{"https://meet.google.com.evil.invalid/abc-defg-hij", "https://meet.google.com/abc-defg-hij?token=private", "tel:123"} {
		f.setURL(t, bad)
		if syncOutbox(t.Context(), f.db, f.cfg, f.start) == nil {
			t.Fatal("unexpected link accepted")
		}
		f.absent(t)
	}
	f.setURL(t, "https://meet.google.com/abc-defg-hij")
	_, err := f.db.Exec("UPDATE booking_attendees SET locale='es'")
	check(t, err)
	f.sync(t, f.start)
	data, err := os.ReadFile(f.path)
	check(t, err)
	var e event
	check(t, json.Unmarshal(data, &e))
	if e.Kind != "technical" || len(e.Attendees) != 2 || e.Attendees[0].Lang != "en" {
		t.Fatal("invalid fallback")
	}
	_, err = f.db.Exec("UPDATE users SET email='BOOKER@example.invalid'")
	check(t, err)
	f.sync(t, f.start)
	data, err = os.ReadFile(f.path)
	check(t, err)
	check(t, json.Unmarshal(data, &e))
	if e.Revision != 2 || len(e.Attendees) != 1 {
		t.Fatal("roster change or deduplication failed")
	}
	clear(f.cfg.Events)
	f.sync(t, f.start)
	f.verify(t, "cancelled")
}

func TestHandoffCancelBeforeMint(t *testing.T) {
	f := setup(t, "technical")
	check(t, booking.New(f.db).CancelByID(t.Context(), f.id, "test"))
	f.sync(t, f.start)
	data, err := os.ReadFile(f.path)
	check(t, err)
	if !strings.Contains(string(data), `"revision":2,"cancelled":true`) {
		t.Fatal("missing tombstone")
	}
}

func TestHandoffUnverifiedChoice(t *testing.T) {
	for _, change := range []string{"reschedule", "before first publish", "new version", "host contact", "cancel"} {
		t.Run(change, func(t *testing.T) {
			yes := true
			f := setupChoice(t, "intro", "example-v2", "zh", &yes)
			f.setURL(t, "https://meet.google.com/abc-defg-hij")
			now := f.start.Add(-time.Hour)
			read := func() event {
				t.Helper()
				f.sync(t, now)
				raw, err := os.ReadFile(f.path)
				check(t, err)
				var e event
				check(t, json.Unmarshal(raw, &e))
				return e
			}
			if change != "before first publish" {
				for range 2 {
					e := read()
					if e.Revision != 1 || e.Consent == nil || e.Consent.Verified || !e.Consent.Accepted || e.Consent.Email != "booker@example.invalid" || e.Consent.Lang != "zh" || e.Consent.Version != "example-v2" {
						t.Fatalf("wrong choice %+v", e.Consent)
					}
					var created string
					check(t, f.db.QueryRow("SELECT created_at FROM bookings WHERE id=?", f.id).Scan(&created))
					if e.Consent.At != created || !strings.HasSuffix(created, "Z") {
						t.Fatal("not the server timestamp")
					}
				}
			}
			switch change {
			case "reschedule", "before first publish":
				_, err := booking.New(f.db).Reschedule(t.Context(), f.id, f.start.Add(time.Hour), f.start.Add(90*time.Minute))
				check(t, err)
			case "new version":
				f.cfg.Version = "revised-v2"
			case "host contact":
				_, err := f.db.Exec("UPDATE users SET email='other@example.invalid'")
				check(t, err)
			case "cancel":
				check(t, booking.New(f.db).CancelByID(t.Context(), f.id, "test"))
			}
			for range 2 {
				e := read()
				if e.Consent != nil || change != "before first publish" && e.Revision != 2 {
					t.Fatalf("choice survived %s: %+v", change, e)
				}
			}
		})
	}
}

func TestHandoffDeclineSuppression(t *testing.T) {
	for _, early := range []bool{false, true} {
		no := false
		f := setupChoice(t, "intro", "example-v2", "de", &no)
		now := f.start.Add(-time.Hour)
		// Fixed server timestamp makes the fixtures byte-for-byte testable.
		_, err := f.db.Exec("UPDATE bookings SET created_at='2030-04-01T10:20:30Z'")
		check(t, err)
		f.setURL(t, "https://meet.google.com/abc-defg-hij")
		if !early {
			f.sync(t, now)
			f.verify(t, "declined")
		}
		_, err = booking.New(f.db).Reschedule(t.Context(), f.id, f.start.Add(time.Hour), f.start.Add(90*time.Minute))
		check(t, err)
		for range 2 {
			f.sync(t, now)
			if !early {
				f.verify(t, "declined-rescheduled")
				continue
			}
			raw, err := os.ReadFile(f.path)
			check(t, err)
			var e event
			check(t, json.Unmarshal(raw, &e))
			if e.Consent == nil || e.Consent.Accepted || e.Consent.Verified || e.Revision != 1 {
				t.Fatal("lost early decline")
			}
		}
		// A different booker cannot inherit the first person's choice.
		_, err = f.db.Exec("UPDATE booking_attendees SET email='replacement@example.invalid'")
		check(t, err)
		f.sync(t, now)
		raw, err := os.ReadFile(f.path)
		check(t, err)
		if bytes.Contains(raw, []byte("booking_consent")) {
			t.Fatal("decline moved to another booker")
		}
	}
}

func TestHandoffChoiceFixture(t *testing.T) {
	yes := true
	f := setupChoice(t, "intro", "example-v2", "de", &yes)
	_, err := f.db.Exec("UPDATE bookings SET created_at='2030-04-01T10:20:30Z'")
	check(t, err)
	f.setURL(t, "https://meet.google.com/abc-defg-hij")
	f.sync(t, f.start)
	f.verify(t, "choice")
}

func TestHandoffLegacyNeverAnAnswer(t *testing.T) {
	for _, version := range []string{"", "example-v1", "example-v2"} {
		cfg := Config{Version: version}
		for _, raw := range []string{`{}`, `{"accepted":true,"notice_version":"example-v1","lang":"en"}`, `{"accepted":false,"notice_version":"example-v2","lang":"fr"}`, `{"accepted":true,"lang":"de"}`, `{"accepted":"false","notice_version":"example-v2","lang":"de"}`} {
			if _, _, answer := cfg.Choice(json.RawMessage(raw)); answer != nil {
				t.Fatal("accepted invalid or legacy input")
			}
		}
	}
}
