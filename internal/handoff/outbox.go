package handoff

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/mail"
	"os"
	"regexp"
	"strings"
	"time"
)

type attendee struct {
	Email string `json:"email"`
	Lang  string `json:"lang"`
}

type event struct {
	ID        string          `json:"id"`
	Revision  int64           `json:"revision"`
	Cancelled bool            `json:"cancelled,omitempty"`
	Start     string          `json:"start,omitempty"`
	End       string          `json:"end,omitempty"`
	URL       string          `json:"url,omitempty"`
	Kind      string          `json:"kind,omitempty"`
	Attendees []attendee      `json:"attendees,omitempty"`
	Consent   *bookingConsent `json:"booking_consent,omitempty"`
}

// Only canonical Meet join links. Never forward arbitrary URLs, query strings,
// host credentials, dial-in details or booking management tokens.
var meet = regexp.MustCompile(`^https://meet\.google\.com/[a-z]{3}-[a-z]{4}-[a-z]{3}$`)

func Run(ctx context.Context, db *sql.DB, cfg Config, log *slog.Logger) {
	if cfg.Dir == "" {
		return
	}
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		if err := syncOutbox(ctx, db, cfg, time.Now()); err != nil && ctx.Err() == nil {
			// Errors can contain addresses or filesystem paths.
			log.Error("booking handoff incomplete; check outbox, meeting links and attendee data; retrying")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func syncOutbox(ctx context.Context, db *sql.DB, cfg Config, now time.Time) error {
	if err := checkDir(cfg.Dir); err != nil {
		return err
	}
	root, err := os.OpenRoot(cfg.Dir)
	if err != nil {
		return err
	}
	defer root.Close()
	// A forced read-only exporter can reject an interrupted, stale or failed
	// pass. This marker is never a booking or an indication of consent.
	if err := remove(root, ".ready"); err != nil {
		return err
	}
	rows, err := db.QueryContext(ctx, "SELECT booking_id FROM booking_handoff")
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	var failed error
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !uuid.MatchString(id) {
			failed = errors.New("invalid booking ID")
			continue
		}
		if err := publish(ctx, db, cfg, root, id, now); err != nil {
			failed = err
		}
	}
	if failed != nil {
		return failed
	}
	return root.WriteFile(".ready", []byte(now.UTC().Format(time.RFC3339Nano)+"\n"), 0600)
}

func publish(ctx context.Context, db *sql.DB, cfg Config, root *os.Root, id string, now time.Time) error {
	// A single publisher owns this directory. Remove remnants of an interrupted
	// write before retrying, including when the booking has since expired.
	tmp := "." + id + ".tmp"
	if err := remove(root, tmp); err != nil {
		return err
	}
	e, expired, err := snapshot(ctx, db, cfg, id, now)
	if err != nil {
		return err
	}
	name := id + ".json"
	if expired {
		if err := remove(root, name); err != nil {
			return err
		}
		_, err = db.ExecContext(ctx, `
            DELETE FROM booking_handoff WHERE booking_id=? AND expires_at<=?
              AND (retired=1 OR NOT EXISTS (
                  SELECT 1 FROM bookings WHERE id=? AND unixepoch(end_at)+86400>?
              ))`, id, now.Unix(), id, now.Unix())
		return err
	}
	// Calendar provider has not minted the link yet.
	if e.Revision == 0 {
		return nil
	}
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if info, err := root.Lstat(name); err == nil && info.Mode().IsRegular() && info.Mode().Perm() == 0600 && info.Size() == int64(len(data)) {
		if prev, err := root.ReadFile(name); err == nil && bytes.Equal(prev, data) {
			return nil
		}
	}
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer root.Remove(tmp)
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return root.Rename(tmp, name)
}

func remove(root *os.Root, name string) error {
	err := root.Remove(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// Read the authoritative state in one transaction. Reserve a revision before
// publishing, so a failed rename, restart or repeated poll reuses the same
// revision. Changes between polls coalesce to the latest state.
func snapshot(ctx context.Context, db *sql.DB, cfg Config, id string, now time.Time) (event, bool, error) {
	var e event
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return e, false, err
	}
	defer tx.Rollback()
	var revision, expires int64
	var retired bool
	var previous []byte
	var eventID, status, start, end string
	var choice bookingConsent
	var consentRevision int64
	var accepted sql.NullBool
	e.ID = id
	err = tx.QueryRowContext(ctx, `
        SELECT h.kind, h.revision, h.fingerprint, h.expires_at, h.retired,
               COALESCE(b.event_type_id,''), COALESCE(b.status,''), COALESCE(b.start_at,''),
               COALESCE(b.end_at,''), COALESCE(b.location_value,''),
               h.consent_version,h.consent_lang,h.consent_revision,h.consent_accepted,COALESCE(b.created_at,'')
        FROM booking_handoff h LEFT JOIN bookings b ON b.id=h.booking_id
        WHERE h.booking_id=?`, id).
		Scan(&e.Kind, &revision, &previous, &expires, &retired, &eventID, &status, &start, &end, &e.URL, &choice.Version, &choice.Lang, &consentRevision, &accepted, &choice.At)
	if err != nil {
		return e, false, err
	}
	cancel := retired || status != "confirmed" || cfg.Events[eventID] != e.Kind
	if !cancel {
		s, err := time.Parse(time.RFC3339, start)
		if err != nil {
			return e, false, err
		}
		t, err := time.Parse(time.RFC3339, end)
		if err != nil {
			return e, false, err
		}
		e.Start, e.End = s.UTC().Format(time.RFC3339Nano), t.UTC().Format(time.RFC3339Nano)
		expires = t.Add(24 * time.Hour).Unix()
	}
	if expires <= now.Unix() && (!cancel || retired) {
		if _, err := tx.ExecContext(ctx, "UPDATE booking_handoff SET expires_at=? WHERE booking_id=?", expires, id); err != nil {
			return e, false, err
		}
		return e, true, tx.Commit()
	}
	if !cancel {
		if e.URL == "" && revision == 0 {
			return event{}, false, nil
		}
		e.Attendees, err = participants(ctx, tx, id)
		if err != nil {
			return e, false, err
		}
		if !meet.MatchString(e.URL) || len(e.Attendees) == 0 {
			if revision == 0 {
				return event{}, false, errors.New("invalid meeting details")
			}
			cancel = true // Never leave an older actionable file after losing a valid roster/link.
		}
	}
	if cancel {
		if !retired {
			// Keep the tombstone across reader outages and the last known slot.
			expires = max(expires, now.Add(7*24*time.Hour).Unix())
		}
		e = event{ID: id, Cancelled: true}
	}
	// A no remains a suppression signal. Never reuse an earlier yes on a new revision.
	if !cancel && consentRevision == 1 && accepted.Valid && (!accepted.Bool || revision <= 1) &&
		choice.Version == cfg.Version && cfg.Offer(choice.Lang) != nil {
		choice.Accepted = accepted.Bool
		// participants orders the booker first. Only the server supplies the
		// address, creation timestamp and verification status.
		choice.Email = e.Attendees[0].Email
		e.Consent = &choice
	}
	payload, err := json.Marshal(e)
	if err != nil {
		return e, false, err
	}
	digest := sha256.Sum256(payload)
	if !bytes.Equal(previous, digest[:]) {
		revision++
		if revision > 1 && e.Consent != nil && e.Consent.Accepted {
			e.Consent = nil
			payload, err = json.Marshal(e)
			if err != nil {
				return e, false, err
			}
			digest = sha256.Sum256(payload)
		}
		if cancel {
			revision = max(revision, 2)
		}
		if consentRevision != 0 && e.Consent == nil {
			if _, err = tx.ExecContext(ctx, `UPDATE booking_handoff SET consent_version='',consent_lang='',consent_revision=0 WHERE booking_id=?`, id); err != nil {
				return e, false, err
			}
		}
		if _, err = tx.ExecContext(ctx, `UPDATE booking_handoff SET revision=?,fingerprint=?,expires_at=?,retired=? WHERE booking_id=?`,
			revision, digest[:], expires, cancel, id); err != nil {
			return e, false, err
		}
	}
	e.Revision = revision
	return e, false, tx.Commit()
}

func participants(ctx context.Context, tx *sql.Tx, id string) ([]attendee, error) {
	rows, err := tx.QueryContext(ctx, `
        SELECT email, locale, 'booker' AS role FROM booking_attendees WHERE booking_id=? AND is_organizer=1
        UNION ALL
        SELECT u.email, 'en', 'host' FROM booking_hosts bh JOIN users u ON u.id=bh.user_id
        WHERE bh.booking_id=? ORDER BY role, email`, id, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[string]bool{}
	var list []attendee
	var booker, host bool
	for rows.Next() {
		var a attendee
		var role string
		if err := rows.Scan(&a.Email, &a.Lang, &role); err != nil {
			return nil, err
		}
		addr, err := mail.ParseAddress(a.Email)
		if err != nil || addr.Address != a.Email {
			return nil, nil
		}
		booker = booker || role == "booker"
		host = host || role == "host"
		key := strings.ToLower(a.Email)
		if seen[key] {
			continue
		}
		seen[key] = true
		if a.Lang != "de" {
			a.Lang = "en"
		}
		list = append(list, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if !booker || !host {
		return nil, nil
	}
	return list, nil
}
