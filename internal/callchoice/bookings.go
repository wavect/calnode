package callchoice

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/calnode/calnode/internal/handoff"
)

// Bookings reads only already published, eligible v4 selections. A missing
// offer or a retired handoff is never treated as an unanswered question.
func Bookings(ctx context.Context, db *sql.DB, owner string, cfg handoff.Config, now time.Time) ([]Call, error) {
	_, domain, _ := strings.Cut(owner, "@")
	rows, err := db.QueryContext(ctx, `SELECT b.id,b.event_type_id,h.kind,b.location_value,unixepoch(b.start_at),unixepoch(b.end_at),a.email,
 h.consent_lang,h.consent_accepted,h.offer_hash
 FROM bookings b JOIN booking_handoff h ON h.booking_id=b.id
 JOIN booking_attendees a ON a.booking_id=b.id AND a.is_organizer=1
 JOIN users u ON u.id=b.host_id JOIN event_types e ON e.id=b.event_type_id
 WHERE b.status='confirmed' AND h.revision>=1 AND length(h.fingerprint)=32 AND h.retired=0 AND h.consent_revision=1
 AND h.consent_version=? AND h.presentation_hash IS NOT NULL AND u.email=? COLLATE NOCASE
 AND u.archived_at IS NULL AND e.archived_at IS NULL AND e.price_cents=0 AND b.payment_status='none'
 AND b.location_type='google_meet' AND e.location_type='google_meet'
 AND unixepoch(b.end_at)>?
 AND ((h.consent_accepted IS NULL AND unixepoch(b.created_at)<=?)
   OR (h.consent_accepted IS NOT NULL AND unixepoch(b.start_at)<=?))
 AND (SELECT count(*) FROM booking_attendees WHERE booking_id=b.id)=1
 AND EXISTS(SELECT 1 FROM booking_hosts bh WHERE bh.booking_id=b.id AND bh.user_id=u.id AND bh.is_primary=1)`, cfg.Version, owner, now.Unix(), now.Add(-time.Hour).Unix(), now.Add(5*time.Hour).Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var calls []Call
	for rows.Next() {
		var c Call
		var id, eventID, kind, link, addr string
		var offer []byte
		if err := rows.Scan(&id, &eventID, &kind, &link, &c.Start, &c.End, &addr, &c.Lang, &c.Booked, &offer); err != nil {
			return nil, err
		}
		addr = Address(addr)
		if addr == "" || internal(addr, domain) || !strings.HasSuffix(cfg.Version, "-v4") || cfg.Events[eventID] != kind || !cfg.MatchesStoredOffer(c.Lang, offer) || !strings.HasPrefix(link, "https://meet.google.com/") || !join.MatchString(link) {
			continue
		}
		c.Key = Hash("booking", owner, id)
		c.Scope = Hash("booking", owner, id, addr, cfg.Version, kind)
		c.Provider = "Google Meet"
		c.Room = Hash(strings.TrimSuffix(link, "/"))
		c.External = []string{addr}
		// Calnode owns the booking timestamp. Keep reconciling an unanswered
		// booking after its first hour so an early link stays usable until the call.
		c.fromBooking = true
		calls = append(calls, c)
	}
	return calls, rows.Err()
}
