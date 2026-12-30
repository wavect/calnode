package callchoice

import (
	"context"
	"database/sql"
	_ "modernc.org/sqlite"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const owner = "kevin@example.invalid"

var now = time.Date(2031, 1, 1, 10, 0, 0, 0, time.UTC)

func sample(link string) Event {
	e := Event{ID: "first", Status: "confirmed", Location: link, Organizer: Person{Email: "external@company.test"}, Attendees: []Person{
		{Email: owner, Self: true, ResponseStatus: "accepted"}, {Email: "someone@EXAMPLE.invalid"}, {Email: "visitor@company.test"}, {Email: "VISITOR@company.test"}, {Email: "away@company.test", ResponseStatus: "declined"}, {Email: "room@company.test", Resource: true}}}
	e.Start.DateTime = now.Add(2 * time.Hour).Format(time.RFC3339)
	e.End.DateTime = now.Add(3 * time.Hour).Format(time.RFC3339)
	return e
}
func ledger(t *testing.T) Ledger {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "test.db")+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(3000)&_txlock=immediate")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	raw, err := os.ReadFile("../db/migrations/00079_call_decisions.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(strings.Split(string(raw), "-- +goose Down")[0]); err != nil {
		t.Fatal(err)
	}
	return Ledger{db, owner}
}
func TestRoles(t *testing.T) {
	for _, link := range []string{"https://meet.google.com/abc-defg-hij", "https://eu01.zoom.us/j/123456789?pwd=example", "https://teams.microsoft.com/meet/123456789012?p=Example"} {
		for _, host := range []bool{false, true} {
			e := sample(link)
			if host {
				e.Organizer = Person{Email: owner, Self: true}
			}
			c, ok := e.Resolve(owner)
			if !ok {
				t.Fatal(link)
			}
			want := "external@company.test,visitor@company.test"
			if host {
				want = "visitor@company.test"
			}
			if strings.Join(c.External, ",") != want {
				t.Fatal(c.External)
			}
			e.AttendeesOmitted = true
			if _, ok = e.Resolve(owner); ok {
				t.Fatal("partial roster")
			}
			e.AttendeesOmitted = false
			e.Organizer = Person{Email: owner, Self: true}
			e.Attendees = e.Attendees[:2]
			if _, ok = e.Resolve(owner); ok {
				t.Fatal("internal-only email")
			}
		}
	}
}
func TestDecision(t *testing.T) {
	for _, tt := range []struct{ a, b, want string }{
		{"", "", "pending"}, {"yes", "", "yes"}, {"no", "", "no"}, {"yes", "no", "no"}, {"no", "yes", "no"}, {"yes", "yes", "yes"},
	} {
		t.Run(tt.a+"-"+tt.b, func(t *testing.T) {
			ctx := context.Background()
			l := ledger(t)
			c, _ := sample("https://meet.google.com/abc-defg-hij").Resolve(owner)
			req, err := l.Refresh(ctx, []Call{c}, now, true)
			if err != nil || len(req) != 2 {
				t.Fatal(err, len(req))
			}
			for i, r := range req {
				if !l.CanSend(ctx, r, now) {
					t.Fatal(i)
				}
				if _, err = l.Respond(ctx, r.Token, "view", now); err != nil {
					t.Fatal(err)
				}
			}
			for i, a := range []string{tt.a, tt.b} {
				if a != "" {
					_, err = l.Respond(ctx, req[i].Token, a, now)
					if err != nil && !(i == 1 && a == "yes") {
						t.Fatal(err)
					}
				}
			}
			check := func(want string) {
				t.Helper()
				state, err := l.State(ctx, c.Room, c.Start, c.End, now)
				if err != nil || state != want {
					t.Fatalf("state=%s want=%s error=%v", state, want, err)
				}
			}
			check(tt.want)
			if _, err = l.Refresh(ctx, nil, now, false); err != nil {
				t.Fatal(err)
			}
			check("closed")
			c.Start += 600
			c.End += 600
			if next, err := l.Refresh(ctx, []Call{c}, now, true); err != nil || len(next) != 0 {
				t.Fatal("duplicate mail or lost session", err)
			}
			check(tt.want)
			if status, _ := l.State(ctx, c.Room, c.Start, c.End, now.Add(92*time.Second)); status != "closed" {
				t.Fatal("stale")
			}
			if _, err = l.Respond(ctx, req[0].Token, "no", now.Add(92*time.Second)); err != nil {
				t.Fatal("stop unavailable", err)
			}
			_, err = l.Refresh(ctx, []Call{c}, now, false)
			if err != nil {
				t.Fatal(err)
			}
			check("no")
		})
	}
}
func TestBookingAndSilentFallback(t *testing.T) {
	for _, b := range []bool{true, false} {
		ctx := context.Background()
		l := ledger(t)
		c, _ := sample("https://meet.google.com/abc-defg-hij").Resolve(owner)
		c.Booked = &b
		req, err := l.Refresh(ctx, []Call{c}, now, true)
		if err != nil || len(req) != 0 {
			t.Fatal("unnecessary contact", err)
		}
		status, err := l.State(ctx, c.Room, c.Start, c.End, now)
		if err != nil || b != (status == "yes") || !b != (status == "no") {
			t.Fatal(status)
		}
		c.External = []string{owner}
		if _, err = l.Refresh(ctx, []Call{c}, now, true); err == nil {
			t.Fatal("internal address")
		}
	}
}
