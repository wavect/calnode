package handler

import (
	"context"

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

// Check actual enrolment, including on reschedule. Enabling a type later
// must never imply that an older booking is part of the handoff.
func (h *Handler) handoffNotice(ctx context.Context, id, lang string) *handoff.Notice {
	if len(h.handoff.Events) == 0 {
		return nil
	}
	var eventID, kind string
	err := h.db.QueryRowContext(ctx, `
        SELECT b.event_type_id, h.kind FROM booking_handoff h JOIN bookings b ON b.id=h.booking_id
        WHERE h.booking_id=? AND h.retired=0 AND b.status='confirmed'`, id).Scan(&eventID, &kind)
	if err != nil || h.handoff.Events[eventID] != kind {
		return nil
	}
	return h.handoff.Notice(lang)
}

func (h *Handler) inviteDescription(ctx context.Context, id string, loc *i18n.Locale) string {
	d := mailer.BookingData{BookingID: id, Locale: loc}
	d.Notice = h.handoffNotice(ctx, id, d.LocaleCode())
	return d.InviteDescription()
}
