// Package callchoice resolves one decision across the external participants of a call.
// The recording process never receives the invite text or recipient addresses.
package callchoice

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/mail"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
)

var invalid = errors.New("incomplete meeting source")

type Person struct {
	Email, ResponseStatus string
	Self, Resource        bool
}
type Event struct {
	ID, Status, HangoutLink, Location, Description string
	Organizer                                      Person
	Start, End                                     struct{ DateTime string }
	Attendees                                      []Person
	AttendeesOmitted                               bool
	ConferenceData                                 struct {
		EntryPoints []struct{ EntryPointType, URI string }
	}
}
type Call struct {
	Key, Scope, Room, Provider, Lang string
	Start, End                       int64
	External                         []string
	Booked                           *bool
	fromBooking                      bool
}

func Hash(values ...string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(values, "\x00"))))
}
func Address(raw string) string {
	a, err := mail.ParseAddress(raw)
	if err != nil || a.Address != raw || a.Name != "" || len(raw) > 254 || strings.ContainsAny(raw, " \t\r\n\"<>") || strings.Count(raw, "@") != 1 {
		return ""
	}
	return strings.ToLower(raw)
}
func internal(addr, domain string) bool {
	_, d, _ := strings.Cut(addr, "@")
	return d == domain || strings.HasSuffix(d, "."+domain)
}

var join = regexp.MustCompile(`^https://(meet\.google\.com/[a-z]{3}-[a-z]{4}-[a-z]{3}/?|([a-z0-9][a-z0-9-]{0,62}\.)?zoom\.us/j/[0-9]{9,11}(\?pwd=[A-Za-z0-9._~-]{1,512})?|(teams\.microsoft\.com|teams\.live\.com)/meet/[0-9]{9,16}\?p=[A-Za-z0-9_-]{1,256}|teams\.microsoft\.com/l/meetup-join/19%3[Aa]meeting_[A-Za-z0-9_-]+(%3[Dd]){0,2}%40thread\.v2/0(\?context=[a-zA-Z0-9%-]+)?)$`)
var boundary = regexp.MustCompile("[\\s<>\"'()]+")

func (e Event) room() (string, string) {
	if e.HangoutLink != "" && (!strings.HasPrefix(e.HangoutLink, "https://meet.google.com/") || !join.MatchString(e.HangoutLink)) {
		return "", ""
	}
	fields := []string{e.HangoutLink, e.Location, html.UnescapeString(e.Description)}
	for _, x := range e.ConferenceData.EntryPoints {
		if x.EntryPointType == "video" {
			if !join.MatchString(x.URI) {
				return "", ""
			}
			fields = append(fields, x.URI)
		}
	}
	var link string
	for _, field := range fields {
		for _, v := range boundary.Split(field, -1) {
			v = strings.TrimRight(v, ".,;")
			if !join.MatchString(v) || len(v) > 4095 {
				continue
			}
			v = strings.TrimSuffix(v, "/")
			if link != "" && link != v {
				return "", ""
			}
			link = v
		}
	}
	if link == "" {
		return "", ""
	}
	u, _ := url.Parse(link)
	switch {
	case u.Host == "meet.google.com":
		return link, "Google Meet"
	case u.Host == "zoom.us" || strings.HasSuffix(u.Host, ".zoom.us"):
		return link, "Zoom"
	}
	return link, "Microsoft Teams"
}

func (e Event) Resolve(owner string) (Call, bool) {
	owner = Address(owner)
	_, domain, _ := strings.Cut(owner, "@")
	org := Address(e.Organizer.Email)
	start, a := time.Parse(time.RFC3339, e.Start.DateTime)
	end, b := time.Parse(time.RFC3339, e.End.DateTime)
	if a != nil || b != nil || !end.After(start) || end.Sub(start) > 4*time.Hour || owner == "" || org == "" || e.ID == "" || e.Status != "confirmed" || e.AttendeesOmitted || e.Organizer.Self != (org == owner) {
		return Call{}, false
	}
	link, provider := e.room()
	if link == "" {
		return Call{}, false
	}
	seen := map[string]bool{}
	self := 0
	for _, p := range e.Attendees {
		if p.Resource || p.ResponseStatus == "declined" && !p.Self {
			continue
		}
		addr := Address(p.Email)
		if addr == "" || p.Self != (addr == owner) {
			return Call{}, false
		}
		if p.Self {
			if p.ResponseStatus == "declined" || !e.Organizer.Self && p.ResponseStatus != "accepted" {
				return Call{}, false
			}
			self++
		}
		if !internal(addr, domain) {
			seen[addr] = true
		}
	}
	if self > 1 || (!e.Organizer.Self && self != 1) {
		return Call{}, false
	}
	if !internal(org, domain) {
		seen[org] = true
	}
	var recipients []string
	for addr := range seen {
		recipients = append(recipients, addr)
	}
	sort.Strings(recipients)
	if len(recipients) == 0 || len(recipients) > 24 {
		return Call{}, false
	}
	return Call{Key: Hash("calendar", owner, e.ID), Scope: Hash("calendar", owner, org, provider, strings.Join(recipients, ",")), Room: Hash(link), Provider: provider, Lang: "en", Start: start.Unix(), End: end.Unix(), External: recipients}, true
}

// Read only accepted timed invitations and owner events. Reject partial pages.
func Calendar(ctx context.Context, h *http.Client, db *sql.DB, owner string, now time.Time) ([]Call, error) {
	q := url.Values{"timeMin": {now.UTC().Format(time.RFC3339)}, "timeMax": {now.Add(5 * time.Hour).UTC().Format(time.RFC3339)}, "singleEvents": {"true"}, "showDeleted": {"false"}, "maxResults": {"100"}, "fields": {"nextPageToken,items(id,status,start/dateTime,end/dateTime,organizer(self,email),attendeesOmitted,attendees(self,resource,email,responseStatus),hangoutLink,conferenceData/entryPoints(entryPointType,uri),location,description)"}}
	req, err := http.NewRequestWithContext(ctx, "GET", "https://www.googleapis.com/calendar/v3/calendars/"+url.PathEscape(owner)+"/events?"+q.Encode(), nil)
	if err != nil {
		return nil, invalid
	}
	res, err := h.Do(req)
	if err != nil {
		return nil, invalid
	}
	defer res.Body.Close()
	var page struct {
		NextPageToken string
		Items         []Event
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil || res.StatusCode != 200 || len(raw) >= 1<<20 || json.Unmarshal(raw, &page) != nil || page.Items == nil || page.NextPageToken != "" {
		return nil, invalid
	}
	var out []Call
	visits := map[string][]Call{}
	for _, e := range page.Items {
		c, ok := e.Resolve(owner)
		if !ok {
			continue
		}
		// Calnode remains authoritative even if a synced event appears under another ID.
		var reserved bool
		err = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM bookings b LEFT JOIN booking_hosts bh ON bh.booking_id=b.id
 WHERE b.external_event_id=? OR bh.external_event_id=? OR (b.status='confirmed' AND unixepoch(b.start_at)<? AND unixepoch(b.end_at)>?))`, e.ID, e.ID, c.End, c.Start).Scan(&reserved)
		if err != nil {
			return nil, err
		}
		if !reserved {
			visits[c.Room] = append(visits[c.Room], c)
		}
	}
	// Do not issue competing links for duplicate, overlapping invitations.
	for _, group := range visits {
		for i, c := range group {
			conflict := false
			for j, other := range group {
				if i != j && c.Start < other.End && other.Start < c.End {
					conflict = true
					break
				}
			}
			if !conflict {
				out = append(out, c)
			}
		}
	}
	return out, nil
}
