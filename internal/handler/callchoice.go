package handler

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/calnode/calnode/internal/callchoice"
)

type destinationReader interface {
	DestinationClient(context.Context, string) (*http.Client, string, error)
}

// StartCallChoices belongs to the single HTTP process, never an MCP or demo server.
// Preview refreshes the ledger without allocating links or sending any messages.
func (h *Handler) StartCallChoices(ctx context.Context, mux *http.ServeMux) func() {
	noop := func() {}
	owner := callchoice.Address(os.Getenv("RECORDING_REQUEST_ACCOUNT"))
	mode := os.Getenv("RECORDING_REQUEST_MODE")
	base := strings.TrimSuffix(h.publicURL(), "/")
	origin, err := url.Parse(base)
	if h.demoMode || owner == "" || (mode != "send" && mode != "preview") || !h.handoff.Optional() || !strings.HasSuffix(h.handoff.Version, "-v4") || err != nil || origin.Scheme != "https" || origin.Host == "" || origin.User != nil || base != "https://"+origin.Host {
		return noop
	}
	ui := callchoice.UI{Name: h.handoff.Operator, Origin: base, Ledger: callchoice.Ledger{DB: h.db, Owner: owner}, Privacy: map[string]string{"de": h.handoff.PrivacyDE, "en": h.handoff.PrivacyEN, "es": h.handoff.PrivacyES, "zh": h.handoff.PrivacyZH}}
	mux.Handle(callchoice.Path, ui)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
			poll, cancel := context.WithTimeout(ctx, 25*time.Second)
			err := h.pollRecordingChoices(poll, ui, mode == "send")
			cancel()
			if err != nil && ctx.Err() == nil {
				h.logger.Warn("recording request refresh incomplete")
			}
		}
	}()
	return func() { <-done }
}

func (h *Handler) pollRecordingChoices(ctx context.Context, ui callchoice.UI, send bool) error {
	owner := ui.Ledger.Owner
	svc := h.getCal()
	if svc == nil {
		return fmt.Errorf("calendar unavailable")
	}
	provider, ok := svc.Provider("google").(destinationReader)
	if !ok {
		return fmt.Errorf("calendar unavailable")
	}
	var uid string
	err := h.db.QueryRowContext(ctx, `SELECT u.id FROM users u JOIN calendar_connections c ON c.user_id=u.id
 WHERE u.archived_at IS NULL AND u.email=? COLLATE NOCASE AND c.provider='google' AND c.account_email=? AND c.is_destination=1 AND c.check_conflicts=1 AND c.calendar_id=?
 AND (SELECT count(*) FROM calendar_connections cc WHERE cc.user_id=u.id AND cc.provider='google' AND cc.is_destination=1)=1`, owner, owner, owner).Scan(&uid)
	if err != nil {
		return err
	}
	client, id, err := provider.DestinationClient(ctx, uid)
	if err != nil || client == nil || id != owner {
		return fmt.Errorf("calendar identity unavailable")
	}
	safe := *client
	safe.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	now := time.Now()
	external, err := callchoice.Calendar(ctx, &safe, h.db, owner, now)
	if err != nil {
		return err
	}
	booked, err := callchoice.Bookings(ctx, h.db, owner, h.handoff, now)
	if err != nil {
		return err
	}
	pending, err := ui.Ledger.Refresh(ctx, append(external, booked...), now, send && h.live != nil && h.live.IsEnabled())
	if err != nil {
		return err
	}
	var failed bool
	for _, r := range pending {
		if !ui.Ledger.CanSend(ctx, r, time.Now()) {
			continue
		}
		msg, err := ui.Message(r)
		if err != nil {
			return err
		}
		if err = h.mailer.Send(ctx, msg); err != nil {
			failed = true
		}
	}
	if failed {
		return fmt.Errorf("recording request delivery incomplete")
	}
	return nil
}
