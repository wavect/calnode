package handoff

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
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
		changed := cfg
		changed.Operator = "Different"
		expired := signedOffer("first", cfg.Offer(lang), make([]byte, 24))
		for _, c := range []struct {
			cfg Config
			id  string
			raw json.RawMessage
		}{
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
	yes, no := true, false
	for _, answer := range []*bool{&yes, &no, nil} {
		for _, early := range []bool{false, true} {
			f := setupChoice(t, "intro", "example-v3", "de", answer)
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
