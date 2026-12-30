package handler

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/calnode/calnode/internal/calendar"
	"github.com/calnode/calnode/internal/db"
)

type testMeetProvider struct {
	calendar.Provider
	v     string
	count int
}

func (p *testMeetProvider) Name() string { return "google" }
func (p *testMeetProvider) MeetAuthURL(_ context.Context, id, email, state, verifier string) (string, error) {
	p.v = verifier
	return "https://example.invalid/?state=" + state, nil
}
func (p *testMeetProvider) ExchangeMeet(_ context.Context, id, email, code, verifier string) error {
	p.count++
	if code != "ok" || verifier != p.v || id != "owner" || email != "owner@example.invalid" {
		panic("unexpected exchange")
	}
	return nil
}
func TestMeetOwnerUpgrade(t *testing.T) {
	d, err := db.Open("sqlite://:memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err = db.Migrate(d); err != nil {
		t.Fatal(err)
	}
	h := New(d, slog.Default())
	p := &testMeetProvider{}
	svc := calendar.NewService(d)
	svc.Register(p)
	h.SetCalendar(svc)
	h.SetBaseURL("https://example.invalid")
	for _, id := range []string{"owner", "member"} {
		if _, err = d.Exec("INSERT INTO users (id,email,name,iana_timezone,is_owner) VALUES (?,?,?,'UTC',?)", id, id+"@example.invalid", id, id == "owner"); err != nil {
			t.Fatal(err)
		}
	}
	for _, session := range []string{"owner", "owner2", "member"} {
		if _, err = d.Exec("INSERT INTO sessions(id,user_id,expires_at) VALUES (?,?,?)", session, strings.TrimSuffix(session, "2"), time.Now().UTC().Add(time.Hour).Format(time.RFC3339)); err != nil {
			t.Fatal(err)
		}
	}
	run := func(s, path string, c *http.Cookie, fn http.HandlerFunc, want int) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		r.AddCookie(&http.Cookie{Name: sessionCookieName, Value: s})
		if c != nil {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		fn(w, r)
		if w.Code != want {
			t.Fatalf("status %d expected %d", w.Code, want)
		}
		return w
	}
	t.Setenv("GOOGLE_MEET_READ_UPGRADE", "")
	begin := h.RequireAuth(h.ConnectMeetReader)
	run("owner", "/", nil, begin, 404)
	t.Setenv("GOOGLE_MEET_READ_UPGRADE", "1")
	run("member", "/", nil, begin, 404)
	run("", "/", nil, begin, 401)
	h.demoMode = true
	run("owner", "/", nil, begin, 404)
	h.demoMode = false
	w := run("owner", "/", nil, begin, 302)
	c := w.Result().Cookies()[0]
	if c.Name != meetCookie || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.MaxAge != 600 {
		t.Fatal("missing cookie protections")
	}
	link, _ := url.Parse(w.Header().Get("Location"))
	state := link.Query().Get("state")
	path := "/?state=" + state + "&code=ok"
	cb := h.CalendarCallback
	run("owner2", path, c, cb, 400)
	run("owner", path, nil, cb, 400)
	run("owner", path+"&error=denied", c, cb, 400)
	run("owner", path+"&code=duplicate", c, cb, 400)
	run("owner", path+"&state=other", c, cb, 400)
	run("owner", strings.Replace(path, state, state+"x", 1), c, cb, 400)
	if p.count != 0 {
		t.Fatal("invalid request reached exchange")
	}
	w = run("owner", path, c, cb, 303)
	if p.count != 1 || w.Result().Cookies()[0].MaxAge != -1 || w.Header().Get("Cache-Control") != "private, no-store" || w.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatal("incomplete callback")
	}
	u := AuthUser{ID: "owner", Email: "owner@example.invalid"}
	now := time.Now().Unix()
	for _, age := range []int64{-1, 601} {
		if validMeetState(meetState("owner", u, c.Value, now-age), "owner", u, c.Value, now) {
			t.Fatal("invalid time")
		}
	}
}
