package handoff

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/calnode/calnode/internal/booking"
)

func TestPresentedChoiceProof(t *testing.T) {
	cfg := Config{Operator: "Example", Version: "example-v3"}
	for _, lang := range []string{"en", "de", "es", "zh"} {
		offer := cfg.Present("first", lang)
		if offer == nil || offer.Details == "" {
			t.Fatal(lang)
		}
		raw := json.RawMessage(fmt.Sprintf(`{"notice_version":"example-v3","lang":%q,"accepted":null,"presentation_token":%q}`, lang, offer.PresentationToken))
		if v, l, a, h := cfg.PresentedChoice("first", raw); v != cfg.Version || l != lang || a != nil || len(h) != 32 {
			t.Fatal("missing valid blank")
		}
		// Even a genuine, unexpired token from an earlier wording must be
		// rejected when the operator kept the same version identifier.
		data, err := base64.RawURLEncoding.DecodeString(offer.PresentationToken)
		check(t, err)
		prior := cfg.Offer(lang)
		prior.Details = "Earlier notice"
		old := signedOffer("first", prior, data[:24])
		changed := cfg
		changed.Operator = "Different"
		expired := signedOffer("first", cfg.Offer(lang), make([]byte, 24))
		for _, c := range []struct {
			cfg Config
			id  string
			raw json.RawMessage
		}{
			{cfg, "first", bytes.Replace(raw, []byte(offer.PresentationToken), []byte(old), 1)},
			{cfg, "second", raw}, {changed, "first", raw}, {cfg, "first", bytes.Replace(raw, []byte(offer.PresentationToken), []byte(expired), 1)},
			{cfg, "first", bytes.Replace(raw, []byte(`"accepted"`), []byte(`"accepted":true,"accepted"`), 1)},
		} {
			if v, _, _, h := c.cfg.PresentedChoice(c.id, c.raw); v != "" || h != nil {
				t.Fatal("unexpected presentation")
			}
		}
	}
}

func TestSameBookingChoice(t *testing.T) {
	for _, version := range []string{"example-v3", "example-v4"} {
		t.Run(version, func(t *testing.T) { checkSameBookingChoice(t, version) })
	}
}

func checkSameBookingChoice(t *testing.T, version string) {
	yes, no := true, false
	for _, answer := range []*bool{&yes, &no, nil} {
		for _, early := range []bool{false, true} {
			f := setupChoice(t, "intro", version, "de", answer)
			f.setURL(t, "https://meet.google.com/abc-defg-hij")
			now := f.start.Add(-time.Hour)
			if !early {
				f.sync(t, now)
			}
			for i := range 2 {
				next := f.start.Add(time.Duration(i+1) * time.Hour)
				_, err := booking.New(f.db).Reschedule(t.Context(), f.id, next, next.Add(30*time.Minute))
				check(t, err)
				f.setURL(t, "https://meet.google.com/xyz-uvwx-rst")
				for range 2 {
					f.sync(t, now)
					raw, err := os.ReadFile(f.path)
					check(t, err)
					var e event
					check(t, json.Unmarshal(raw, &e))
					want := int64(2 + i)
					if early {
						want--
					}
					if e.Revision != want || e.Cancelled || e.ID != f.id || e.Consent == nil || e.Consent.Verified || e.Start != next.UTC().Format(time.RFC3339) || e.URL != "https://meet.google.com/xyz-uvwx-rst" || !bytes.Contains(raw, []byte(`"accepted":`)) || bytes.Contains(raw, []byte("token")) {
						t.Fatal("lost booking binding", early, want)
					}
					got := e.Consent.Accepted
					if (got == nil) != (answer == nil) || got != nil && *got != *answer {
						t.Fatal("mutated answer")
					}
				}
			}
			check(t, booking.New(f.db).CancelByID(t.Context(), f.id, "test"))
			f.sync(t, now)
			want := int64(4)
			if early {
				want--
			}
			f.verifyRetired(t, want)
		}
	}
}

func TestOptionalRetiresUnsupportedRoster(t *testing.T) {
	yes := true
	for _, stmt := range []string{
		"UPDATE booking_attendees SET email='host@example.invalid'",
		"UPDATE booking_attendees SET email='changed@example.invalid'",
		"UPDATE bookings SET location_type='phone'",
		"UPDATE bookings SET payment_status='pending'",
		"UPDATE users SET archived_at=CURRENT_TIMESTAMP",
		"UPDATE event_types SET archived_at=CURRENT_TIMESTAMP",
		"UPDATE event_types SET price_cents=500",
		"UPDATE event_types SET location_type='zoom'",
		"UPDATE event_types SET price_cents=500; UPDATE event_types SET price_cents=0",
		"UPDATE booking_handoff SET offer_hash=NULL",
		"UPDATE users SET email='changed@example.invalid'",
		"INSERT INTO booking_attendees(id,booking_id,name,email) SELECT 'a',id,'Guest','other@example.invalid' FROM bookings",
		"UPDATE bookings SET location_value='https://example.invalid/'",
	} {
		f := setupChoice(t, "intro", "example-v3", "de", &yes)
		f.setURL(t, "https://meet.google.com/abc-defg-hij")
		f.sync(t, f.start)
		_, err := f.db.Exec(stmt)
		check(t, err)
		for range 2 {
			f.sync(t, f.start)
			f.verifyRetired(t, 2)
		}
	}
}

func TestOptionalTermsCannotRevive(t *testing.T) {
	yes, no := true, false
	for _, answer := range []*bool{&yes, &no, nil} {
		f := setupChoice(t, "intro", "example-v3", "de", answer)
		f.setURL(t, "https://meet.google.com/abc-defg-hij")
		f.sync(t, f.start)
		f.cfg.PrivacyDE = "https://example.invalid/new-terms"
		f.sync(t, f.start)
		f.verifyRetired(t, 2)
		f.cfg.PrivacyDE = ""
		f.sync(t, f.start)
		f.verifyRetired(t, 2)
	}
}

func TestOptionalLocalizedLimits(t *testing.T) {
	c := Config{Version: "example-v3", Operator: "Example"}
	for lang, words := range map[string][]string{
		"de": {"mindestens zwei Personen", "fünf Minuten", "sofort", "Empfängerprüfung", "sieben Tage nach Freigabe"},
		"en": {"at least two people", "five minutes", "immediately", "recipient check", "seven days from release"},
		"es": {"al menos dos personas", "cinco minutos", "de inmediato", "destinatario", "siete días desde su concesión"},
		"zh": {"至少有两人", "五分钟", "立即停止", "接收者身份", "从发布起最长七天"},
	} {
		o := c.Offer(lang)
		for _, word := range words {
			if !strings.Contains(o.Details, word) {
				t.Errorf("missing %s disclosure: %s", lang, word)
			}
		}
	}
}

func TestMeetingPolicyIsolation(t *testing.T) {
	v3 := Config{Version: "example-v3", Operator: "Example"}
	v4 := v3
	v4.Version = "example-v4"
	for _, lang := range []string{"de", "en", "es", "zh"} {
		old, current := v3.Present("first", lang), v4.Present("first", lang)
		if !current.Checkbox() || old.Checkbox() || current.Label == old.Label || current.Details == old.Details || current.PrivacyLabel == old.PrivacyLabel || v3.Notice(lang).Text == v4.Notice(lang).Text {
			t.Fatal(lang)
		}
		for _, token := range []string{old.PresentationToken, current.PresentationToken} {
			raw := json.RawMessage(fmt.Sprintf(`{"notice_version":"example-v4","lang":%q,"accepted":true,"presentation_token":%q}`, lang, token))
			v, _, answer, h := v4.PresentedChoice("first", raw)
			if (v != "" && answer != nil && *answer && len(h) == 32) != (token == current.PresentationToken) {
				t.Fatal("cross-policy token", lang)
			}
		}
	}
	yes, no := true, false
	for _, answer := range []*bool{&yes, &no, nil} {
		f := setupChoice(t, "intro", v3.Version, "de", answer)
		f.setURL(t, "https://meet.google.com/abc-defg-hij")
		f.sync(t, f.start)
		f.cfg.Version = v4.Version
		f.sync(t, f.start)
		f.verifyRetired(t, 2)
		f.cfg.Version = v3.Version
		f.sync(t, f.start)
		f.verifyRetired(t, 2)
	}
}

func TestLocalizedCaptionsPreserveOnlyExactStoredTerms(t *testing.T) {
	for _, tc := range []struct{ lang, label, link, previous, priorLink string }{
		{"de", "Auf Example-Servern für Transkript und KI-Zusammenfassung aufzeichnen", "Datenschutz", "Gespräch für eine kostenlose KI-Zusammenfassung aufzeichnen", "Details & Datenschutz"},
		{"en", "Record for a transcript and AI summary on Example servers", "Privacy", "Record this meeting for a free AI summary", "Details & privacy"},
		{"es", "Grabar para obtener la transcripción y el resumen de IA en servidores de Example", "Privacidad", "Grabar la reunión para obtener un resumen gratuito con IA", "Detalles y privacidad"},
		{"zh", "在 Example 服务器上录制会议并生成转写文本和 AI 摘要", "隐私政策", "录制本次会议以生成免费 AI 摘要", "详情与隐私"},
	} {
		t.Run(tc.lang, func(t *testing.T) {
			yes, no := true, false
			for _, answer := range []*bool{&yes, &no, nil} {
				f := setupChoice(t, "intro", "example-v4", tc.lang, answer)
				f.cfg.Operator = "Example"
				privacy := map[string]*string{"de": &f.cfg.PrivacyDE, "en": &f.cfg.PrivacyEN, "es": &f.cfg.PrivacyES, "zh": &f.cfg.PrivacyZH}[tc.lang]
				*privacy = "https://example.invalid/" + tc.lang + "/privacy"
				o := f.cfg.Offer(tc.lang)
				if o.Label != tc.label || o.PrivacyLabel != tc.link {
					t.Fatal("wrong caption")
				}
				if !restoreSummaryOnly(o) {
					t.Fatal("missing transcript offer")
				}
				summaryOnly := hashOffer(o)
				if bytes.Equal(summaryOnly, f.cfg.OfferHash(tc.lang)) || !f.cfg.MatchesStoredOffer(tc.lang, summaryOnly) {
					t.Fatal("summary-only evidence lost")
				}
				if !restoreReviewedTerms(o) {
					t.Fatal("missing recipient notice")
				}
				previous := hashOffer(o)
				if bytes.Equal(previous, f.cfg.OfferHash(tc.lang)) || !f.cfg.MatchesStoredOffer(tc.lang, previous) {
					t.Fatal("historical review clause lost")
				}
				o.Label, o.PrivacyLabel = tc.previous, tc.priorLink
				prior := hashOffer(o)
				if bytes.Equal(prior, f.cfg.OfferHash(tc.lang)) || !f.cfg.MatchesStoredOffer(tc.lang, prior) {
					t.Fatal("wrong proof scope")
				}
				for _, lang := range []string{"de", "en", "es", "zh"} {
					if lang != tc.lang && f.cfg.MatchesStoredOffer(lang, prior) {
						t.Fatal("cross-language match")
					}
				}
				current := f.cfg.Present("first", tc.lang)
				data, err := base64.RawURLEncoding.DecodeString(current.PresentationToken)
				check(t, err)
				raw := json.RawMessage(fmt.Sprintf(`{"notice_version":"example-v4","lang":%q,"accepted":true,"presentation_token":%q}`, tc.lang, signedOffer("first", o, data[:24])))
				if v, _, _, _ := f.cfg.PresentedChoice("first", raw); v != "" {
					t.Fatal("accepted a stale presentation")
				}
				_, err = f.db.Exec("UPDATE booking_attendees SET locale=? WHERE booking_id=?", tc.lang, f.id)
				check(t, err)
				_, err = f.db.Exec("UPDATE booking_handoff SET offer_hash=? WHERE booking_id=?", prior, f.id)
				check(t, err)
				f.setURL(t, "https://meet.google.com/abc-defg-hij")
				f.sync(t, f.start)
				var retired, revision int
				var stored []byte
				check(t, f.db.QueryRow("SELECT retired,revision,offer_hash FROM booking_handoff WHERE booking_id=?", f.id).Scan(&retired, &revision, &stored))
				if retired != 0 || revision != 1 || !bytes.Equal(stored, prior) {
					t.Fatal("caption change affected a booking")
				}
				changed := f.cfg
				changed.Operator = "Other"
				if changed.MatchesStoredOffer(tc.lang, prior) {
					t.Fatal("accepted a different operator")
				}
				*privacy += "/changed"
				f.sync(t, f.start)
				f.verifyRetired(t, 2)
			}
		})
	}
}
