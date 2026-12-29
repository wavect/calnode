package handler_test

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/calnode/calnode/internal/handoff"
)

func TestOptionalPresentation(t *testing.T) {
	for _, version := range []string{"example-v3", "example-v4"} {
		t.Run(version, func(t *testing.T) { checkOptionalPresentation(t, version) })
	}
}

func checkOptionalPresentation(t *testing.T, version string) {
	h, db, key, _ := setupWorkspaceWithDB(t)
	slug, id := seedEventTypeHTTP(t, h, key)
	if _, err := db.Exec("UPDATE event_types SET location_type='google_meet',allow_phone_call=1 WHERE id=?", id); err != nil {
		t.Fatal(err)
	}
	cfg := handoff.Config{Version: version, Operator: "Example", ToolName: "Test", Events: map[string]string{id: "intro"}, PrivacyDE: "https://example.invalid/de/"}
	h.SetHandoff(cfg)
	get := func(page bool) string {
		path := "/v1/event-types/" + slug + "/public?lang=de"
		if page {
			path = "/book/" + slug + "?lang=de"
		}
		req := httptest.NewRequest("GET", path, nil)
		req.SetPathValue("slug", slug)
		w := httptest.NewRecorder()
		if page {
			h.BookPage(w, req)
		} else {
			h.PublicEventType(w, req)
		}
		if w.Code != 200 || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
			t.Fatal("unexpected offer response")
		}
		return w.Body.String()
	}
	page := get(true)
	if version == "example-v4" {
		_, form, ok := strings.Cut(page, `<form id="booking-form"`)
		form, _, _ = strings.Cut(form, "</form>")
		_, control, found := strings.Cut(form, `id="booking-choice"`)
		control, _, submit := strings.Cut(control, `type="submit"`)
		offer := cfg.Offer("de")
		if !ok || !found || !submit || strings.Count(control, `type="checkbox"`) != 1 ||
			!strings.Contains(control, offer.Label) || !strings.Contains(control, `</label>`) ||
			strings.Index(control, "</label>") > strings.Index(control, `<a href="https://example.invalid/de/"`) {
			t.Fatal("missing standalone optional checkbox and independent privacy link")
		}
		for _, bad := range []string{offer.Details, "checked", "required", "radio", "<legend", "<fieldset", offer.YesLabel, offer.NoLabel} {
			if strings.Contains(control, bad) {
				t.Fatal("unexpected checkbox content", bad)
			}
		}
	} else {
		for _, v := range []string{"yes", "no"} {
			_, rest, ok := strings.Cut(page, `name="recording-choice" value="`+v+`"`)
			attrs, _, _ := strings.Cut(rest, ">")
			if !ok || strings.Contains(attrs, "checked") || strings.Contains(attrs, "required") {
				t.Fatal("choice must be optional and empty")
			}
		}
		if !strings.Contains(page, "Bei Nein oder ohne Auswahl") || !strings.Contains(page, "Verschiebung derselben Buchung") || !strings.Contains(page, "fünf Minuten") || !strings.Contains(page, "sieben Tage nach Freigabe") {
			t.Fatal("missing disclosure")
		}
	}
	var reused string
	for i, test := range []struct {
		name, accept string
		want         int
	}{
		{"yes", "true", 1}, {"no", "false", 0}, {"blank", "null", -1}, {"absent", "null", -2}, {"reused", "true", -2}, {"wrong-language", "true", -2}, {"phone", "true", -2}, {"missing-answer", "null", -2}, {"injected", "null", -2}, {"duplicate", "false", -2}, {"unknown", "1", -2},
	} {
		var info struct {
			Offer handoff.Offer `json:"booking_consent"`
		}
		if err := json.Unmarshal([]byte(get(false)), &info); err != nil {
			t.Fatal(err)
		}
		o := info.Offer
		if len(o.PresentationToken) != 75 || o.Version != cfg.Version || o.Lang != "de" {
			t.Fatal("unexpected token")
		}
		if i == 0 {
			reused = o.PresentationToken
		}
		if test.name == "reused" {
			o.PresentationToken = reused
		}
		extra := fmt.Sprintf(`,"booking_consent":{"notice_version":%q,"lang":"de","presentation_token":%q,"accepted":%s}`, o.Version, o.PresentationToken, test.accept)
		switch test.name {
		case "absent":
			extra = ""
		case "wrong-language":
			extra = strings.Replace(extra, `"de"`, `"es"`, 1)
		case "phone":
			extra += `,"phone":"+43 123 456 789"`
		case "missing-answer":
			extra = strings.Replace(extra, `,"accepted":null`, "", 1)
		case "injected":
			extra = strings.Replace(extra, `"accepted"`, `"verified":true,"accepted"`, 1)
		case "duplicate":
			extra += extra
		}
		body := fmt.Sprintf(`{"event_type_slug":%q,"start_at":%q,"name":"Guest","email":"trial%d@example.invalid","language":"de"%s}`, slug, futureAt(5+i, 9, 0).Format(time.RFC3339), i, extra)
		for retry := range 2 {
			r := httptest.NewRequest("POST", "/v1/bookings", strings.NewReader(body))
			r.Header.Set("Idempotency-Key", "presentation-"+test.name)
			w := httptest.NewRecorder()
			h.CreateBooking(w, r)
			if w.Code != 201 || retry == 1 && w.Header().Get("Idempotency-Replayed") != "true" || strings.Contains(w.Body.String(), o.PresentationToken) || strings.Contains(w.Body.String(), "booking_consent") {
				t.Fatal(test.name, w.Code)
			}
			var b struct{ ID string }
			if err := json.Unmarshal(w.Body.Bytes(), &b); err != nil {
				t.Fatal(err)
			}
			var got int
			if err := db.QueryRow(`SELECT CASE WHEN h.booking_id IS NULL THEN -2 WHEN h.consent_revision=1 AND length(h.presentation_hash)=32 AND length(h.offer_hash)=32 THEN coalesce(h.consent_accepted,-1) ELSE -3 END FROM bookings b LEFT JOIN booking_handoff h ON h.booking_id=b.id WHERE b.id=?`, b.ID).Scan(&got); err != nil || got != test.want {
				t.Fatal(test.name, got, err)
			}
		}
	}
}
