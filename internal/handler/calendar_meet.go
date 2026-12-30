package handler

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/oauth2"
)

const meetCookie = "__Host-calnode-meet"
const meetPrefix = "meet."
const meetTTL = 600

type meetConnector interface {
	MeetAuthURL(context.Context, string, string, string, string) (string, error)
	ExchangeMeet(context.Context, string, string, string, string) error
}

func meetState(session string, u AuthUser, verifier string, issued int64) string {
	t := strconv.FormatInt(issued, 10)
	mac := hmac.New(sha256.New, []byte(session))
	mac.Write([]byte(strings.Join([]string{meetPrefix, t, u.ID, u.Email, verifier}, "\x00")))
	return meetPrefix + t + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func validMeetState(state, session string, u AuthUser, v string, now int64) bool {
	part := strings.Split(state, ".")
	if len(part) != 3 || len(v) != 43 || session == "" {
		return false
	}
	ts, err := strconv.ParseInt(part[1], 10, 64)
	return err == nil && ts <= now && ts >= now-meetTTL && hmac.Equal([]byte(state), []byte(meetState(session, u, v, ts)))
}

func (h *Handler) meetOwner(r *http.Request) (meetConnector, AuthUser, string, bool) {
	u, ok := userFromContext(r.Context())
	cookie, err := r.Cookie(sessionCookieName)
	svc := h.getCal()
	if !ok || !u.IsOwner || u.Email == "" || h.demoMode || os.Getenv("GOOGLE_MEET_READ_UPGRADE") != "1" || !strings.HasPrefix(h.baseURL, "https://") || svc == nil || extractAPIKey(r) != "" || err != nil || cookie.Value == "" {
		return nil, u, "", false
	}
	client, ok := svc.Provider("google").(meetConnector)
	return client, u, cookie.Value, ok
}

func meetHeaders(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
}

func meetVerifier(value string, age int) *http.Cookie {
	return &http.Cookie{Name: meetCookie, Value: value, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode, MaxAge: age}
}

// ConnectMeetReader is a separate, opt-in upgrade. Regular calendar connections
// never ask for Meet permissions.
func (h *Handler) ConnectMeetReader(w http.ResponseWriter, r *http.Request) {
	meetHeaders(w)
	c, u, s, ok := h.meetOwner(r)
	if !ok || r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	v := oauth2.GenerateVerifier()
	link, err := c.MeetAuthURL(r.Context(), u.ID, u.Email, meetState(s, u, v, time.Now().Unix()), v)
	if err != nil {
		h.writeError(w, 409, "no matching Google calendar destination")
		return
	}
	http.SetCookie(w, meetVerifier(v, meetTTL))
	http.Redirect(w, r, link, http.StatusFound)
}

func (h *Handler) finishGoogleMeet(w http.ResponseWriter, r *http.Request) {
	c, u, s, ok := h.meetOwner(r)
	v, err := r.Cookie(meetCookie)
	q := r.URL.Query()
	if !ok || err != nil || len(q["state"]) != 1 || !validMeetState(q.Get("state"), s, u, v.Value, time.Now().Unix()) {
		h.writeError(w, 400, "invalid or expired Meet request")
		return
	}
	http.SetCookie(w, meetVerifier("", -1))
	if q.Has("error") || len(q["code"]) != 1 || q.Get("code") == "" || c.ExchangeMeet(r.Context(), u.ID, u.Email, q.Get("code"), v.Value) != nil {
		h.writeError(w, 400, "Meet access not verified. Calendar unchanged.")
		return
	}
	http.Redirect(w, r, "/admin/calendar?connected=true", http.StatusSeeOther)
}
