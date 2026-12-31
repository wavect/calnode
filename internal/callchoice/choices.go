package callchoice

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"strings"
	"time"
)

// A pending reply never counts as a yes. Refusal is terminal, including
// after a restart or an update to the time of the same appointment.
type Ledger struct {
	DB    *sql.DB
	Owner string
}
type Request struct {
	To, Token, Lang, Provider string
	Start                     int64
}

func (l Ledger) Refresh(ctx context.Context, calls []Call, now time.Time, dispatch bool) ([]Request, error) {
	owner := Address(l.Owner)
	if owner == "" {
		return nil, invalid
	}
	_, domain, _ := strings.Cut(owner, "@")
	tx, err := l.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	n := now.Unix()
	if _, err = tx.ExecContext(ctx, "DELETE FROM call_decisions WHERE ends<?", n-7*86400); err != nil {
		return nil, err
	}
	// A complete refresh makes absent events immediately ineligible.
	if _, err = tx.ExecContext(ctx, "UPDATE call_decisions SET checked=0 WHERE checked<>0"); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []Request
	for _, c := range calls {
		if c.End <= n || (!c.fromBooking && c.Start > n+18000) {
			continue
		}
		if seen[c.Key] || len(c.Key) != 64 || len(c.Room) != 64 || len(c.Scope) != 64 || c.Start >= c.End || len(c.External) == 0 || len(c.External) > 24 {
			return nil, invalid
		}
		seen[c.Key] = true
		for _, a := range c.External {
			if Address(a) != a || a == "" || internal(a, domain) {
				return nil, invalid
			}
		}
		initial := "pending"
		if c.Booked != nil {
			if *c.Booked {
				initial = "yes"
			} else {
				initial = "no"
			}
		}
		// Never reuse a grant across organizer/roster changes. A move keeps the
		// original decision and contact allowance but invalidates the former slot.
		_, err = tx.ExecContext(ctx, `INSERT INTO call_decisions(call_key,scope,room,starts,ends,checked,status,changed) VALUES(?,?,?,?,?,?,?,?)
 ON CONFLICT(call_key) DO UPDATE SET room=excluded.room,starts=excluded.starts,ends=excluded.ends,checked=excluded.checked,
 status=CASE WHEN status='no' OR excluded.status='no' THEN 'no'
 WHEN status='closed' OR scope<>excluded.scope THEN 'closed'
 WHEN excluded.status='yes' THEN 'yes' ELSE status END`,
			c.Key, c.Scope, c.Room, c.Start, c.End, n, initial, n)
		if err != nil {
			return nil, err
		}
		if !dispatch || c.Start <= n+60 || (!c.fromBooking && c.Start > n+14400) {
			continue
		}
		// Reserve every recipient before transport. Lost acknowledgements cannot
		// generate a second invitation or reset an existing decision.
		result, err := tx.ExecContext(ctx, `UPDATE call_decisions SET sent=? WHERE call_key=? AND sent=0 AND status='pending'`, n, c.Key)
		if err != nil {
			return nil, err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return nil, err
		}
		if count != 1 {
			continue
		}
		for _, a := range c.External {
			var b [32]byte
			if _, err := rand.Read(b[:]); err != nil {
				return nil, err
			}
			token := base64.RawURLEncoding.EncodeToString(b[:])
			_, err = tx.ExecContext(ctx, `INSERT INTO call_responses(token_hash,call_key,recipient_hash,lang) VALUES(?,?,?,?)`, Hash(token), c.Key, Hash(c.Key, a), c.Lang)
			if err != nil {
				return nil, err
			}
			out = append(out, Request{a, token, c.Lang, c.Provider, c.Start})
		}
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return out, nil
}

func (l Ledger) CanSend(ctx context.Context, r Request, now time.Time) bool {
	var key, recipient string
	err := l.DB.QueryRowContext(ctx, `SELECT call_key,recipient_hash FROM call_responses JOIN call_decisions USING(call_key)
 WHERE token_hash=? AND status='pending' AND answer IS NULL AND starts=? AND starts>? AND checked BETWEEN ? AND ?`,
		Hash(r.Token), r.Start, now.Unix()+60, now.Unix()-90, now.Unix()).Scan(&key, &recipient)
	_, domain, _ := strings.Cut(Address(l.Owner), "@")
	return err == nil && domain != "" && !internal(r.To, domain) && Hash(key, r.To) == recipient
}

// GET and view never decide. Only explicit POST can register a decision.
type Response struct {
	Status string `json:"status"`
	Start  int64  `json:"start"`
	Lang   string `json:"lang"`
}

func (l Ledger) Respond(ctx context.Context, token, action string, now time.Time) (Response, error) {
	var r Response
	if len(token) != 43 {
		return r, invalid
	}
	if _, err := base64.RawURLEncoding.Strict().DecodeString(token); err != nil {
		return r, invalid
	}
	tx, err := l.DB.BeginTx(ctx, nil)
	if err != nil {
		return r, err
	}
	defer tx.Rollback()
	var key, own string
	var checked int64
	n := now.Unix()
	err = tx.QueryRowContext(ctx, `SELECT call_key,status,starts,lang,checked,COALESCE(answer,'') FROM call_responses JOIN call_decisions USING(call_key)
 WHERE token_hash=? AND ends>? AND status<>'closed' AND (checked BETWEEN ? AND ? OR ? IN ('no','view'))`, Hash(token), n, n-90, n, action).Scan(&key, &r.Status, &r.Start, &r.Lang, &checked, &own)
	if err != nil {
		return Response{}, invalid
	}
	switch action {
	case "view":
		if r.Status == "pending" && (r.Start <= n || checked < n-90 || checked > n) {
			r.Status = "expired"
		}
		return r, nil
	case "yes":
		if r.Start <= n || own != "" || r.Status != "pending" {
			return Response{}, invalid
		}
	case "no":
		if r.Status == "no" {
			return r, nil
		}
	default:
		return Response{}, invalid
	}
	if _, err = tx.ExecContext(ctx, "UPDATE call_responses SET answer=? WHERE token_hash=?", action, Hash(token)); err != nil {
		return Response{}, err
	}
	res, err := tx.ExecContext(ctx, `UPDATE call_decisions SET status=?,changed=? WHERE call_key=? AND status IN ('pending','yes')`, action, n, key)
	if err != nil {
		return Response{}, err
	}
	if count, err := res.RowsAffected(); err != nil || count != 1 {
		return Response{}, invalid
	}
	r.Status = action
	return r, tx.Commit()
}

// State is checked for the exact live room and time. Only fresh yes authorizes.
func (l Ledger) State(ctx context.Context, room string, start, end int64, now time.Time) (string, error) {
	var count int
	var status sql.NullString
	err := l.DB.QueryRowContext(ctx, `SELECT count(*),min(status) FROM call_decisions WHERE room=? AND starts=? AND ends=? AND checked BETWEEN ? AND ?`, room, start, end, now.Unix()-90, now.Unix()).Scan(&count, &status)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if count != 1 || !status.Valid {
		return "closed", nil
	}
	return status.String, nil
}
