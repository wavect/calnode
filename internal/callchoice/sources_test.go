package callchoice

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/calnode/calnode/internal/booking"
	"github.com/calnode/calnode/internal/db"
	"github.com/calnode/calnode/internal/handoff"
	"github.com/calnode/calnode/internal/uid"
)

type calendarMock struct{ items []Event }

func (m calendarMock) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Host != "www.googleapis.com" || req.Method != "GET" || !strings.Contains(req.URL.Query().Get("fields"), "organizer(self,email)") {
		return nil, invalid
	}
	b, _ := json.Marshal(map[string]any{"items": m.items})
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(b)))}, nil
}
func fixture(t *testing.T) *sql.DB {
	t.Helper()
	d, err := db.Open(filepath.Join(t.TempDir(), "cal.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	if err = db.Migrate(d); err != nil {
		t.Fatal(err)
	}
	return d
}
func TestRealBookingsAndCalendar(t *testing.T) {
	yes, no := true, false
	for _, answer := range []*bool{&yes, &no, nil} {
		ctx := context.Background()
		d := fixture(t)
		host, et := uid.New(), uid.New()
		if _, err := d.Exec("INSERT INTO users (id,email,name,iana_timezone) VALUES (?,?, 'Host','UTC')", host, owner); err != nil {
			t.Fatal(err)
		}
		if _, err := d.Exec("INSERT INTO event_types (id,user_id,slug,name,duration_minutes,location_type) VALUES (?,?,'demo','Call',30,'google_meet')", et, host); err != nil {
			t.Fatal(err)
		}
		cfg := handoff.Config{Version: "example-v4", Events: map[string]string{et: "intro"}}
		apt := sample("https://meet.google.com/abc-defg-hij")
		hc := &http.Client{Transport: calendarMock{[]Event{apt}}}
		ext, err := Calendar(ctx, hc, d, owner, now)
		if err != nil || len(ext) != 1 || len(ext[0].External) != 2 {
			t.Fatal("external", err)
		}
		start := now.Add(2 * time.Hour)
		b, err := booking.New(d).Create(ctx, booking.CreateParams{PresentationHash: make([]byte, 32), OfferHash: cfg.OfferHash("de"), EventTypeID: et, HostIDs: []string{host}, StartAt: start, EndAt: start.Add(30 * time.Minute), LocationType: "google_meet", HandoffKind: "intro", ConsentVersion: cfg.Version, ConsentLang: "de", ConsentAccepted: answer, Organizer: booking.Attendee{Name: "Example", Email: "caller@outside.invalid", Locale: "de"}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = d.Exec("UPDATE bookings SET location_value=?,created_at=? WHERE id=?", apt.Location, now.Add(-4*time.Hour).Format(time.RFC3339), b.ID); err != nil {
			t.Fatal(err)
		}
		if _, err = d.Exec("UPDATE booking_handoff SET revision=1,fingerprint=zeroblob(32) WHERE booking_id=?", b.ID); err != nil {
			t.Fatal(err)
		}
		ext, err = Calendar(ctx, hc, d, owner, now)
		if err != nil || len(ext) != 0 {
			t.Fatal("double dispatch", err)
		}
		booked, err := Bookings(ctx, d, owner, cfg, now)
		if err != nil || len(booked) != 1 || booked[0].Lang != "de" {
			t.Fatalf("booked count %d err %v", len(booked), err)
		}
		l := Ledger{DB: d, Owner: owner}
		requests, err := l.Refresh(ctx, booked, now, true)
		if err != nil || answer == nil && len(requests) != 1 || answer != nil && len(requests) != 0 {
			t.Fatal("unexpected request", err)
		}
		state, err := l.State(ctx, booked[0].Room, start.Unix(), start.Add(30*time.Minute).Unix(), now)
		if err != nil || answer == nil && state != "pending" || answer != nil && *answer && state != "yes" || answer != nil && !*answer && state != "no" {
			t.Fatal("wrong state", state, err)
		}
		if err = booking.New(d).CancelByID(ctx, b.ID, "test"); err != nil {
			t.Fatal(err)
		}
		booked, err = Bookings(ctx, d, owner, cfg, now)
		if err != nil || len(booked) != 0 {
			t.Fatal("cancelled booking", err)
		}
	}
}

func TestConflictingCalendarCopies(t *testing.T) {
	a := sample("https://meet.google.com/abc-defg-hij")
	b := a
	b.ID = "another"
	d := fixture(t)
	for _, want := range []int{0, 2} {
		h := &http.Client{Transport: calendarMock{[]Event{a, b}}}
		calls, err := Calendar(context.Background(), h, d, owner, now)
		if err != nil || len(calls) != want {
			t.Fatal(err, len(calls), want)
		}
		b.Start.DateTime = a.End.DateTime
		b.End.DateTime = now.Add(4 * time.Hour).Format(time.RFC3339)
	}
}

func TestEarlyBookingRequest(t *testing.T) {
	ctx := context.Background()
	d := fixture(t)
	host, et := uid.New(), uid.New()
	if _, err := d.Exec("INSERT INTO users (id,email,name,iana_timezone) VALUES (?,?, 'Host','UTC')", host, owner); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec("INSERT INTO event_types (id,user_id,slug,name,duration_minutes,location_type) VALUES (?,?,'demo','Call',30,'google_meet')", et, host); err != nil {
		t.Fatal(err)
	}
	cfg := handoff.Config{Version: "example-v4", Events: map[string]string{et: "intro"}}
	start := now.Add(14 * 24 * time.Hour)
	b, err := booking.New(d).Create(ctx, booking.CreateParams{
		PresentationHash: make([]byte, 32), OfferHash: cfg.OfferHash("en"), EventTypeID: et, HostIDs: []string{host},
		StartAt: start, EndAt: start.Add(30 * time.Minute), LocationType: "google_meet", HandoffKind: "intro",
		ConsentVersion: cfg.Version, ConsentLang: "en", Organizer: booking.Attendee{Name: "Example", Email: "caller@outside.invalid", Locale: "en"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = d.Exec("UPDATE bookings SET location_value='https://meet.google.com/abc-defg-hij',created_at=? WHERE id=?", now.Format(time.RFC3339), b.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = d.Exec("UPDATE booking_handoff SET revision=1,fingerprint=zeroblob(32) WHERE booking_id=?", b.ID); err != nil {
		t.Fatal(err)
	}
	refresh := func(at time.Time, send bool, want int) []Request {
		t.Helper()
		booked, err := Bookings(ctx, d, owner, cfg, at)
		if err != nil {
			t.Fatal(err)
		}
		req, err := (Ledger{DB: d, Owner: owner}).Refresh(ctx, booked, at, send)
		if err != nil || len(req) != want {
			t.Fatalf("at %v got %d requests, want %d, err=%v", at, len(req), want, err)
		}
		return req
	}
	due := now.Add(time.Hour)
	refresh(due.Add(-time.Second), true, 0)
	refresh(due, false, 0)
	r := refresh(due, true, 1)[0]
	l := Ledger{DB: d, Owner: owner}
	if !l.CanSend(ctx, r, due) {
		t.Fatal("request suppressed")
	}
	later := due.Add(24 * time.Hour)
	refresh(later, true, 0)
	if _, err := l.Respond(ctx, r.Token, "yes", later); err != nil {
		t.Fatal("link before calendar window", err)
	}
	refresh(start.Add(-4*time.Hour), true, 0)
	if err := booking.New(d).CancelByID(ctx, b.ID, "test"); err != nil {
		t.Fatal(err)
	}
	refresh(start.Add(-3*time.Hour), true, 0)
	if state, err := l.State(ctx, Hash("https://meet.google.com/abc-defg-hij"), start.Unix(), start.Add(30*time.Minute).Unix(), start.Add(-3*time.Hour)); err != nil || state != "closed" {
		t.Fatal("cancellation did not invalidate the early choice", state, err)
	}
}

func TestCalendarWindowAndLastMinuteCutoff(t *testing.T) {
	ctx := context.Background()
	c, _ := sample("https://meet.google.com/abc-defg-hij").Resolve(owner)
	origin := time.Unix(c.Start, 0)
	for _, step := range []struct {
		lead    time.Duration
		booking bool
		want    int
	}{
		{6 * time.Hour, false, 0},
		{4*time.Hour + time.Second, false, 0},
		{4 * time.Hour, false, 2},
		{time.Minute, true, 0},
	} {
		l := ledger(t)
		c.fromBooking = step.booking
		req, err := l.Refresh(ctx, []Call{c}, origin.Add(-step.lead), true)
		if err != nil || len(req) != step.want {
			t.Fatal(step, len(req), err)
		}
	}
}
