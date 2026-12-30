package callchoice

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPageAndEmail(t *testing.T) {
	for lang := range copyByLang {
		l := ledger(t)
		ctx := context.Background()
		current := time.Now()
		c, _ := sample("https://meet.google.com/abc-defg-hij").Resolve(owner)
		c.Start = current.Unix() + 600
		c.End = c.Start + 600
		c.Lang = lang
		requests, err := l.Refresh(ctx, []Call{c}, current, true)
		if err != nil || len(requests) != 2 {
			t.Fatal(err)
		}
		ui := UI{Origin: "https://calendar.example.invalid", Name: "Example & Company", Privacy: map[string]string{lang: "https://example.invalid/privacy"}, Ledger: l}
		a, b := requests[0], requests[1]
		letter, err := ui.Message(a)
		if err != nil || len(letter.To) != 1 || letter.To[0] != a.To || !strings.Contains(letter.HTML, Path+"#"+a.Token) || !strings.Contains(letter.Text, Path+"#"+a.Token) || strings.Contains(letter.HTML, b.Token) || strings.Contains(letter.HTML, "abc-defg-hij") || strings.Contains(letter.HTML, "<img") {
			t.Fatal("unexpected recipient, link or content")
		}
		get := httptest.NewRecorder()
		ui.ServeHTTP(get, httptest.NewRequest("GET", ui.Origin+Path, nil))
		if get.Code != http.StatusOK || !strings.Contains(get.Body.String(), "decide(\"view\")") || strings.Contains(get.Body.String(), a.Token) || !strings.Contains(get.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
			t.Fatal("page incomplete")
		}
		post := func(origin, action, token string, want int) Response {
			t.Helper()
			r := httptest.NewRequest("POST", ui.Origin+Path, strings.NewReader(action+" "+token))
			r.Header.Set("Content-Type", "text/plain")
			r.Header.Set("Origin", origin)
			w := httptest.NewRecorder()
			ui.ServeHTTP(w, r)
			if w.Code != want || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
				t.Fatalf("status %d expected %d", w.Code, want)
			}
			var result Response
			if want == 200 && json.Unmarshal(w.Body.Bytes(), &result) != nil {
				t.Fatal("bad response")
			}
			return result
		}
		post("https://other.invalid", "yes", a.Token, 403)
		post(ui.Origin, "yes", strings.Repeat("x", 43), 404)
		if got := post(ui.Origin, "view", a.Token, 200); got.Status != "pending" || got.Lang != lang {
			t.Fatal("premature decision")
		}
		post(ui.Origin, "yes", a.Token, 200)
		if l.CanSend(ctx, b, current) {
			t.Fatal("still mailing")
		}
		if got := post(ui.Origin, "no", b.Token, 200); got.Status != "no" {
			t.Fatal("veto")
		}
		post(ui.Origin, "yes", a.Token, 404)
		post(ui.Origin, "yes", b.Token, 404)
		if status, _ := l.State(ctx, c.Room, c.Start, c.End, current); status != "no" {
			t.Fatal("refusal lost")
		}
	}
}
func TestConcurrentReplies(t *testing.T) {
	l := ledger(t)
	l.DB.SetMaxOpenConns(1)
	c, _ := sample("https://meet.google.com/abc-defg-hij").Resolve(owner)
	ctx := context.Background()
	reqs, err := l.Refresh(ctx, []Call{c}, now, true)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 2)
	go func() { _, _ = l.Respond(ctx, reqs[0].Token, "yes", now); done <- nil }()
	go func() { _, err := l.Respond(ctx, reqs[1].Token, "no", now); done <- err }()
	for range 2 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	if status, _ := l.State(ctx, c.Room, c.Start, c.End, now); status != "no" {
		t.Fatal("concurrent yes beat no")
	}
}
