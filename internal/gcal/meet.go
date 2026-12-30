package gcal

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"golang.org/x/oauth2"
)

const meetReadScope = "https://www.googleapis.com/auth/meetings.space.readonly"

var errGrant = errors.New("Google Meet read access could not be verified")

// Only upgrade an existing owner destination. Never create or reselect a calendar.
func (c *Client) meetTarget(ctx context.Context, user, email string) (id, refresh string, err error) {
	err = c.db.QueryRowContext(ctx, `SELECT id,refresh_token_enc FROM calendar_connections
 WHERE provider='google' AND user_id=? AND account_email=? AND account_email<>''
 AND calendar_id=account_email AND is_destination=1 AND check_conflicts=1 AND refresh_token_enc<>''`, user, email).Scan(&id, &refresh)
	return
}

func (c *Client) meetConfig() oauth2.Config {
	cfg := *c.config
	cfg.Scopes = append(slices.Clone(cfg.Scopes), meetReadScope)
	return cfg
}

func (c *Client) MeetAuthURL(ctx context.Context, user, email, state, verifier string) (string, error) {
	if _, _, err := c.meetTarget(ctx, user, email); err != nil {
		return "", errGrant
	}
	cfg := c.meetConfig()
	return cfg.AuthCodeURL(state, oauth2.AccessTypeOffline, oauth2.SetAuthURLParam("prompt", "consent"), oauth2.SetAuthURLParam("login_hint", email), oauth2.S256ChallengeOption(verifier)), nil
}

// Check the renewable credentials, including the primary calendar identity,
// before replacing anything. Never propagate a provider response to logs.
func (c *Client) ExchangeMeet(ctx context.Context, user, email, code, verifier string) error {
	id, prev, err := c.meetTarget(ctx, user, email)
	if err != nil {
		return errGrant
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	ctx = context.WithValue(ctx, oauth2.HTTPClient, &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }})
	cfg := c.meetConfig()
	tok, err := cfg.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil || tok.RefreshToken == "" {
		return errGrant
	}
	fresh, err := cfg.TokenSource(ctx, &oauth2.Token{RefreshToken: tok.RefreshToken}).Token()
	if err != nil || fresh.RefreshToken == "" || fresh.Expiry.IsZero() || !fresh.Valid() {
		return errGrant
	}
	granted, _ := fresh.Extra("scope").(string)
	for _, scope := range cfg.Scopes {
		if !slices.Contains(strings.Fields(granted), scope) {
			return errGrant
		}
	}
	if c.fetchAccountEmail(ctx, fresh) != email {
		return errGrant
	}
	a, err := c.encrypt([]byte(fresh.AccessToken))
	if err != nil {
		return errGrant
	}
	r, err := c.encrypt([]byte(fresh.RefreshToken))
	if err != nil {
		return errGrant
	}
	res, err := c.db.ExecContext(ctx, `UPDATE calendar_connections SET access_token_enc=?,refresh_token_enc=?,expiry_at=?
 WHERE id=? AND provider='google' AND user_id=? AND account_email=? AND calendar_id=account_email
 AND is_destination=1 AND check_conflicts=1 AND refresh_token_enc=?`, a, r, fresh.Expiry.UTC().Format(time.RFC3339), id, user, email, prev)
	if err != nil {
		return errGrant
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return errGrant
	}
	return nil
}
