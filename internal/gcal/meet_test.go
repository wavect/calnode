package gcal

import (
	"encoding/json"
	"golang.org/x/oauth2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestMeetUpgrade(t *testing.T) {
	for _, mode := range []string{"success", "wrong-account", "partial", "no-calendar", "no-refresh", "replaced", "disconnected"} {
		t.Run(mode, func(t *testing.T) {
			ctx := t.Context()
			c := newTestClient(t)
			const email = "owner@test.example"
			seedUser(t, c.db, "owner")
			if err := c.saveToken(ctx, "owner", email, email, &oauth2.Token{AccessToken: "old", RefreshToken: "before", Expiry: time.Now().Add(-time.Hour)}); err != nil {
				t.Fatal(err)
			}
			insertConnCal(t, c.db, "owner", email, "sub", true)
			id, prev, err := c.meetTarget(ctx, "owner", email)
			if err != nil {
				t.Fatal(err)
			}
			v := oauth2.GenerateVerifier()
			link, err := c.MeetAuthURL(ctx, "owner", email, "state", v)
			if err != nil {
				t.Fatal(err)
			}
			u, err := url.Parse(link)
			if err != nil {
				t.Fatal(err)
			}
			q := u.Query()
			if q.Get("code_challenge") != oauth2.S256ChallengeFromVerifier(v) || q.Get("login_hint") != email || q.Get("scope") != c.config.Scopes[0]+" "+meetReadScope || strings.Contains(c.AuthURL("regular"), "meetings.space") {
				t.Fatal("unexpected OAuth parameters")
			}
			if _, err := c.MeetAuthURL(ctx, "owner", "other@test.example", "s", v); err == nil {
				t.Fatal("wrong owner")
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/token":
					data := map[string]any{"expires_in": 3600, "token_type": "Bearer", "access_token": "new", "scope": q.Get("scope")}
					if r.FormValue("grant_type") == "authorization_code" {
						if r.FormValue("code_verifier") != v {
							t.Error("wrong verifier")
						}
						if mode != "no-refresh" {
							data["refresh_token"] = "after"
						}
					} else if r.FormValue("refresh_token") == "before" {
						data["access_token"] = "late"
					} else {
						if r.FormValue("refresh_token") != "after" {
							t.Error("bad refresh")
						}
						if mode == "partial" {
							data["scope"] = q.Get("scope") + ".suffix"
						}
						if mode == "no-calendar" {
							data["scope"] = meetReadScope
						}
					}
					_ = json.NewEncoder(w).Encode(data)
				case "/calendars/primary":
					if r.Header.Get("Authorization") != "Bearer new" {
						t.Error("bad account check")
					}
					who := email
					if mode == "wrong-account" {
						who = "other@test.example"
					}
					if mode == "replaced" {
						if _, err := c.db.Exec("UPDATE calendar_connections SET refresh_token_enc='changed'"); err != nil {
							t.Error(err)
						}
					}
					if mode == "disconnected" {
						if err := c.Disconnect(ctx, "owner"); err != nil {
							t.Error(err)
						}
					}
					_ = json.NewEncoder(w).Encode(map[string]string{"id": who})
				case "/late":
					w.WriteHeader(200)
				default:
					t.Error("unexpected route")
					w.WriteHeader(400)
				}
			}))
			defer server.Close()
			c.apiBase = server.URL
			c.config.Endpoint.TokenURL = server.URL + "/token"
			old, _, err := c.DestinationClient(ctx, "owner")
			if err != nil || old == nil {
				t.Fatal("old client")
			}
			err = c.ExchangeMeet(ctx, "owner", email, "code", v)
			if (mode == "success") != (err == nil) {
				t.Fatalf("exchange result: %v", err)
			}
			if mode == "disconnected" || mode == "success" {
				resp, err := old.Get(server.URL + "/late")
				if err != nil {
					t.Fatal(err)
				}
				resp.Body.Close()
			}
			newID, enc, err := c.meetTarget(ctx, "owner", email)
			if mode == "disconnected" {
				if ok, e := c.Connected(ctx, "owner"); ok || e != nil {
					t.Fatal("disconnect lost")
				}
				return
			}
			if err != nil || id != newID {
				t.Fatal("destination changed")
			}
			var n int
			if err := c.db.QueryRow("SELECT count(*) FROM connection_calendars WHERE calendar_id='sub' AND check_conflicts=1").Scan(&n); err != nil || n != 1 {
				t.Fatal("sub-calendar changed")
			}
			switch mode {
			case "success":
				b, e := c.decrypt(enc)
				if e != nil || string(b) != "after" {
					t.Fatal("new grant lost")
				}
			case "replaced":
				if enc != "changed" {
					t.Fatal("concurrent change lost")
				}
			default:
				if prev != enc {
					t.Fatal("failed upgrade overwrote calendar")
				}
			}
		})
	}
}
