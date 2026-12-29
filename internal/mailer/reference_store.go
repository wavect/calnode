package mailer

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"fmt"
	"mime"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	_ "modernc.org/sqlite"
)

// Separate from the booking DB. Reopen for each operation so that missing
// storage never creates a fresh store without existing suppressions.
type referenceStore struct{ path, origin string }

func (d *AppointmentDesign) SetReferenceStore(path, origin string) bool {
	d.permissions = nil
	u, err := url.Parse(origin)
	if err != nil || !filepath.IsAbs(path) || u.Scheme != "https" ||
		u.Hostname() == "" || u.User != nil || !messageIDDomainOK(u.Hostname()) ||
		len(origin) > 255 || strings.TrimRight(origin, "/") != "https://"+u.Host ||
		strings.ContainsAny(origin, " <>\r\n\t") {
		return false
	}
	d.permissions = &referenceStore{path, "https://" + u.Host}
	return true
}

func (s *referenceStore) open() *sql.DB {
	st, err := os.Lstat(s.path)
	if err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 {
		return nil
	}
	u := url.URL{Scheme: "file", Path: s.path, RawQuery: "mode=rw&_pragma=busy_timeout(150)"}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil
	}
	db.SetMaxOpenConns(1)
	return db
}

func (s *referenceStore) issue(email, lang, kind string) string {
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || len(email) > 254 || strings.IndexFunc(email, func(r rune) bool { return r > 127 }) >= 0 {
		return ""
	}
	// A replaceable database cannot be evidence of permission. Leave
	// opt-outs available even when the directory policy has drifted.
	parent, err := os.Lstat(filepath.Dir(s.path))
	if err != nil || !parent.IsDir() || parent.Mode().Perm()&0077 != 0 {
		return ""
	}
	email = strings.ToLower(email)
	db := s.open()
	if db == nil {
		return ""
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ""
	}
	defer tx.Rollback()
	now := time.Now().Unix()
	// Count all normalized matches before checking the positive decision.
	var matches, allowed int
	var evidence string
	err = tx.QueryRowContext(ctx, `SELECT count(*), coalesce(sum(CASE WHEN purpose='appointment-references-v1' AND decision='allow' AND verified=1
 AND length(evidence) BETWEEN 1 AND 1024 AND checked_at BETWEEN ? AND ? AND expires_at>?
 AND CASE ? WHEN 'confirmation' THEN confirmation WHEN '24h' THEN day_before WHEN '1h' THEN hour_before ELSE 0 END = 1
 THEN 1 ELSE 0 END),0),coalesce(max(substr(evidence,1,1024)),'') FROM reference_grants WHERE email=? COLLATE NOCASE`, now-300, now, now, kind, email).Scan(&matches, &allowed, &evidence)
	if err != nil || matches != 1 || allowed != 1 || strings.IndexFunc(evidence, func(r rune) bool { return unicode.IsGraphic(r) && !unicode.IsSpace(r) }) < 0 {
		return ""
	}
	var token [32]byte
	if _, err = rand.Read(token[:]); err != nil {
		return ""
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO reference_links(email,token,lang) VALUES (?,?,?)
 ON CONFLICT(email) DO UPDATE SET lang=excluded.lang WHERE stopped_at IS NULL`, email, base64.RawURLEncoding.EncodeToString(token[:]), lang)
	if err != nil {
		return ""
	}
	var id string
	if tx.QueryRowContext(ctx, `SELECT token FROM reference_links WHERE email=? AND stopped_at IS NULL`, email).Scan(&id) != nil {
		return ""
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(id)
	if err != nil || len(raw) != 32 || len(id) != 43 || tx.Commit() != nil {
		return ""
	}
	return s.origin + "/references/stop/" + id
}

// RegisterReferenceStop keeps previous opt-outs available even when cards
// have been removed from the artwork. Never mutate preferences on a GET.
func (d *AppointmentDesign) RegisterReferenceStop(mux *http.ServeMux) {
	if d != nil && d.permissions != nil {
		mux.HandleFunc("GET /references/stop/{token}", d.permissions.stop)
		mux.HandleFunc("POST /references/stop/{token}", d.permissions.stop)
	}
}

func (s *referenceStore) stop(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	id := r.PathValue("token")
	if len(id) != 43 {
		http.NotFound(w, r)
		return
	}
	db := s.open()
	if db == nil {
		w.WriteHeader(503)
		return
	}
	defer db.Close()
	var lang string
	err := db.QueryRowContext(r.Context(), "SELECT lang FROM reference_links WHERE token=?", id).Scan(&lang)
	if err == sql.ErrNoRows {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		w.WriteHeader(503)
		return
	}
	button, detail, done := "Unsubscribe from references", "Your appointment and service reminders stay unchanged.", "References unsubscribed."
	if lang == "de" {
		button, detail, done = "Referenzen abbestellen", "Termin und Erinnerungen bleiben bestehen.", "Referenzen abbestellt."
	} else {
		lang = "en"
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, 1024)
		media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		var parseErr error
		switch media {
		case "application/x-www-form-urlencoded":
			parseErr = r.ParseForm()
		case "multipart/form-data":
			parseErr = r.ParseMultipartForm(1024)
			if r.MultipartForm != nil {
				defer r.MultipartForm.RemoveAll()
				if len(r.MultipartForm.File) > 0 {
					w.WriteHeader(400)
					return
				}
			}
		default:
			w.WriteHeader(http.StatusUnsupportedMediaType)
			return
		}
		if parseErr != nil || len(r.PostForm) != 1 || len(r.PostForm["List-Unsubscribe"]) != 1 || r.PostForm.Get("List-Unsubscribe") != "One-Click" {
			w.WriteHeader(400)
			return
		}
		res, err := db.ExecContext(r.Context(), `UPDATE reference_links SET stopped_at=coalesce(stopped_at,?) WHERE token=?`, time.Now().Unix(), id)
		if err != nil {
			w.WriteHeader(503)
			return
		}
		if n, err := res.RowsAffected(); err != nil || n != 1 {
			w.WriteHeader(503)
			return
		}
		fmt.Fprintf(w, "<!doctype html><html lang=%q><meta charset=utf-8><title>%s</title><p>%s %s</p></html>", lang, done, done, detail)
		return
	}
	fmt.Fprintf(w, `<!doctype html><html lang=%q><meta charset=utf-8><meta name="viewport" content="width=device-width,initial-scale=1"><title>%s</title><p>%s</p><form method="post"><button name="List-Unsubscribe" value="One-Click">%s</button></form></html>`, lang, button, detail, button)
}
