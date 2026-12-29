// Package reminder provides an optional schedule for selected event types.
// It uses the same durable reminder.send jobs and host preferences as the editor.
package reminder

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/calnode/calnode/internal/uid"
)

// StartAt binds an appointment reminder to a particular slot. Legacy jobs
// contain just the booking ID and optionally the hour offset.
type Job struct {
	BookingID   string `json:"booking_id"`
	HoursBefore int    `json:"hours_before"`
	StartAt     string `json:"start_at,omitempty"`
}

const (
	minNotice = 2 * time.Hour
	grace     = 10 * time.Minute
)

func (j Job) dueAt(start time.Time) time.Time {
	return start.UTC().Add(-time.Duration(j.HoursBefore) * time.Hour)
}

// Deadline is exclusive, including on SMTP retries.
func (j Job) Deadline(start time.Time) time.Time { return j.dueAt(start).Add(grace) }

// Eligible checks the booking timestamp again at dispatch. A meeting can
// move away and back to the same start while an old job is in flight.
func (j Job) Eligible(start, changed time.Time) bool {
	return !j.dueAt(start).Before(changed.Add(minNotice))
}

// Due rejects a stale retry, a missed window after downtime or an old slot
// already claimed by another worker when the booking moved.
func (j Job) Due(start, now time.Time) bool {
	if (j.HoursBefore != 24 && j.HoursBefore != 1) || j.StartAt != start.UTC().Format(time.RFC3339Nano) || !now.Before(start) {
		return false
	}
	late := now.Sub(j.dueAt(start))
	return late >= 0 && late < grace
}

// Schedule replaces outstanding reminders for the current slot atomically.
// A late confirmation or reschedule goroutine must never erase a newer plan.
func Schedule(ctx context.Context, db *sql.DB, eventID, bookingID string, start, now time.Time) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	slot := start.UTC().Format(time.RFC3339Nano)
	var current bool
	if err := tx.QueryRowContext(ctx, `
  SELECT EXISTS(SELECT 1 FROM bookings WHERE id=? AND event_type_id=? AND start_at=?
    AND status='confirmed' AND payment_status IN ('none','paid'))`, bookingID, eventID, slot).Scan(&current); err != nil {
		return err
	}
	if !current {
		return nil
	}

	if _, err = tx.ExecContext(ctx, `
  DELETE FROM jobs WHERE type='reminder.send' AND status='pending'
   AND json_extract(payload,'$.booking_id')=? AND json_extract(payload,'$.start_at') IS NOT ?`, bookingID, slot); err != nil {
		return err
	}
	for _, hours := range []int{24, 1} {
		j := Job{BookingID: bookingID, HoursBefore: hours, StartAt: slot}
		due := j.dueAt(start)
		if !j.Eligible(start, now) {
			continue
		}
		// The worker polls in whole seconds. Truncating fractional starts
		// would let it claim a job early and discard it as outside the window.
		if due.Nanosecond() != 0 {
			due = due.Truncate(time.Second).Add(time.Second)
		}
		payload, err := json.Marshal(j)
		if err != nil {
			return err
		}
		// The native unique index only covers pending/running jobs. Do not
		// re-enqueue an already completed slot on a replay either.
		if _, err = tx.ExecContext(ctx, `
   INSERT OR IGNORE INTO jobs(id,type,payload,run_at,status,attempts,max_attempts)
   SELECT ?, 'reminder.send', ?, ?, 'pending', 0, 3
   WHERE NOT EXISTS(SELECT 1 FROM jobs WHERE type='reminder.send' AND payload=?)`,
			uid.New(), string(payload), due.Format(time.RFC3339), string(payload)); err != nil {
			return fmt.Errorf("queue appointment reminder: %w", err)
		}
	}
	return tx.Commit()
}
