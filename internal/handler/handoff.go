package handler

import (
	"bytes"
	"context"

	"github.com/calnode/calnode/internal/booking"
	"github.com/calnode/calnode/internal/handoff"
	"github.com/calnode/calnode/internal/i18n"
	"github.com/calnode/calnode/internal/mailer"
)

// SetHandoff is configured once, before serving requests.
func (h *Handler) SetHandoff(cfg handoff.Config) { h.handoff = cfg }

func (h *Handler) handoffKind(et *bookableEventType) string {
	if et.PriceCents != 0 || et.LocationType != "google_meet" {
		return ""
	}
	return h.handoff.Events[et.ID]
}

// Non-interactive clients never saw a signed offer. Missing or invalid
// responses must not create even an unanswered schedule entry.
func (h *Handler) enrolledKind(et *bookableEventType, presentation []byte) string {
	if h.handoff.Optional() && presentation == nil {
		return ""
	}
	return h.handoffKind(et)
}

// Check actual enrolment, including on reschedule. Enabling a type later
// must never imply that an older booking is part of the handoff.
func (h *Handler) handoffNotice(ctx context.Context, id, lang string) *handoff.Notice {
	if len(h.handoff.Events) == 0 {
		return nil
	}
	var eventID, kind, version, originalLang string
	var hash []byte
	err := h.db.QueryRowContext(ctx, `
        SELECT b.event_type_id, h.kind, h.consent_version, h.consent_lang, h.offer_hash FROM booking_handoff h JOIN bookings b ON b.id=h.booking_id
        WHERE h.booking_id=? AND h.retired=0 AND b.status='confirmed'`, id).Scan(&eventID, &kind, &version, &originalLang, &hash)
	if err != nil || h.handoff.Events[eventID] != kind {
		return nil
	}
	// A prior booking must not receive the current policy on a later move.
	if h.handoff.Optional() || len(hash) > 0 {
		if version != h.handoff.Version || len(hash) == 0 || !bytes.Equal(hash, h.handoff.OfferHash(originalLang)) {
			return nil
		}
	}
	return h.handoff.Notice(lang)
}

func (h *Handler) inviteDescription(ctx context.Context, id string, loc *i18n.Locale) string {
	d := mailer.BookingData{BookingID: id, Locale: loc}
	d.Notice = h.handoffNotice(ctx, id, d.LocaleCode())
	return d.InviteDescription()
}

// currentNotification discards a delayed callback after another reschedule
// or cancellation. Compare instants as the DB can store fractional seconds.
func (h *Handler) currentNotification(ctx context.Context, b *booking.Booking) bool {
	if !h.appointmentReminders[b.EventTypeID] && h.handoff.Events[b.EventTypeID] == "" {
		return true
	}
	current, err := h.bookingSvc.Get(ctx, b.ID)
	return err == nil && current.Status == "confirmed" && current.StartAt.Equal(b.StartAt) && current.EndAt.Equal(b.EndAt) && current.UpdatedAt.Equal(b.UpdatedAt)
}
