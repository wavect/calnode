package mailer

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/calnode/calnode/internal/i18n"
)

func designFixture(t *testing.T) (BookingData, *sql.DB) {
	t.Helper()
	dir := t.TempDir()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 4, 2))); err != nil {
		t.Fatal(err)
	}
	d := testBookingData()
	d.Locale = i18n.Get("de")
	d.AttachICS = true
	d.LogoURL = "https://example.invalid/brand.png"
	d.OrganizerEmail = "guest@example.invalid"
	c := referenceCard{"Case study", "Our work", "Project", "Example story", "en", "Example client", "Selected clients", "Category and date"}
	cards := map[string]referenceCard{"confirmation": c, "24h": c, "1h": c}
	data, err := json.Marshal(map[string]any{"logo": b.Bytes(), "marks": []any{map[string]any{"name": "Sample", "png": b.Bytes()}}, "cards": map[string]any{d.EventTypeSlug: map[string]any{"de": cards}}})
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "design.json")
	if err = os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	d.Design, err = LoadAppointmentDesign(file)
	if err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dir, "consent.sqlite")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	schema, err := os.ReadFile("../../docs/appointment-references.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(string(schema)); err != nil {
		t.Fatal(err)
	}
	if err = os.Chmod(dbPath, 0600); err != nil {
		t.Fatal(err)
	}
	if !d.Design.SetReferenceStore(dbPath, "https://booking.example.invalid") {
		t.Fatal("valid store rejected")
	}
	return d, db
}

const exampleGrant = `INSERT OR REPLACE INTO reference_grants VALUES ('guest@example.invalid','appointment-references-v1','allow',1,'independent-test-evidence',unixepoch(),unixepoch()+3600,1,1,1)`

func appointmentMessage(t *testing.T, d BookingData, hours int) Message {
	t.Helper()
	m := &captureMailer{}
	var err error
	if hours == 0 {
		err = SendConfirmationToAttendee(context.Background(), m, d)
	} else {
		err = SendAppointmentReminder(context.Background(), m, d, d.LocaleCode(), "google_meet", hours)
	}
	if err != nil {
		t.Fatal(err)
	}
	return m.all()[0]
}

func inspectAppointment(t *testing.T, msg Message, want bool) string {
	t.Helper()
	raw := mustBuildRaw(t, smtpForTest(), msg)
	m, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	link := strings.Trim(m.Header.Get("List-Unsubscribe"), "<>")
	if (link != "") != want || (m.Header.Get("List-Unsubscribe-Post") == "List-Unsubscribe=One-Click") != want || strings.Contains(link, "guest") {
		t.Fatal("wrong opt-out headers")
	}
	var text, html string
	var imgs, invites int
	var walk func(string, io.Reader)
	walk = func(header string, r io.Reader) {
		typ, params, err := mime.ParseMediaType(header)
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(typ, "multipart/") {
			mr := multipart.NewReader(r, params["boundary"])
			for {
				part, err := mr.NextPart()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatal(err)
				}
				if part.Header.Get("Content-Type") == "image/png" && (part.Header.Get("Content-Disposition") != "inline" || !strings.Contains(html, "cid:"+strings.Trim(part.Header.Get("Content-ID"), "<>"))) {
					t.Fatal("orphaned inline image")
				}
				walk(part.Header.Get("Content-Type"), part)
			}
			return
		}
		data, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		switch typ {
		case "text/plain":
			text = string(data)
		case "text/html":
			html = string(data)
		case "image/png":
			imgs++
		case "text/calendar":
			invites++
		}
	}
	walk(m.Header.Get("Content-Type"), m.Body)
	if !strings.Contains(html, "cid:brand@") || strings.Contains(html, "brand.png") || text == "" || invites != len(msg.Attachments) {
		t.Fatal("broken artwork, alternatives or calendar")
	}
	for _, body := range []string{text, html} {
		if strings.Contains(body, "Example story") != want || strings.Contains(body, "Referenzen abbestellen") != want || (want && !strings.Contains(body, link)) {
			t.Fatal("reference mismatch")
		}
	}
	if want && imgs != 2 || !want && imgs != 1 {
		t.Fatal("wrong inline image count", imgs)
	}
	return link
}

func TestIndependentAppointmentReferences(t *testing.T) {
	for _, hours := range []int{0, 24, 1} {
		d, db := designFixture(t)
		msg := appointmentMessage(t, d, hours)
		inspectAppointment(t, msg, false)
		if _, err := db.Exec(exampleGrant); err != nil {
			t.Fatal(err)
		}
		link := inspectAppointment(t, msg, true)
		mux := http.NewServeMux()
		d.Design.RegisterReferenceStop(mux)
		call := func(method, u, body string, want int) {
			r := httptest.NewRequest(method, u, strings.NewReader(body))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)
			if w.Code != want || w.Header().Get("Referrer-Policy") != "no-referrer" || strings.Contains(w.Body.String(), d.OrganizerEmail) {
				t.Fatal("unsafe or unexpected preference response", w.Code)
			}
		}
		call("GET", link, "", 200)
		call("POST", link+"?List-Unsubscribe=One-Click", "", 400)
		call("POST", link+"x", "List-Unsubscribe=One-Click", 404)
		if inspectAppointment(t, msg, true) != link {
			t.Fatal("link changed unexpectedly")
		}
		for range 2 {
			call("POST", link, "List-Unsubscribe=One-Click", 200)
		}
		if _, err := db.Exec(exampleGrant); err != nil {
			t.Fatal(err)
		}
		inspectAppointment(t, msg, false)
		for _, next := range []int{0, 24, 1} {
			inspectAppointment(t, appointmentMessage(t, d, next), false)
		}
	}
}

func TestReferenceFailClosed(t *testing.T) {
	d, db := designFixture(t)
	msg := appointmentMessage(t, d, 24)
	for _, change := range []string{"verified=0", "decision='deny'", "decision='withdrawn'", "evidence=' '", "evidence=char(160,8203)", "evidence=char(1,2)", "checked_at=unixepoch()-301", "checked_at=unixepoch()+100", "expires_at=unixepoch()", "day_before=0", "email='other@example.invalid'"} {
		if _, err := db.Exec(exampleGrant + ";UPDATE reference_grants SET " + change + ";"); err != nil {
			t.Fatal(err)
		}
		inspectAppointment(t, msg, false)
	}
	if _, err := db.Exec(exampleGrant); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE reference_grants SET hour_before=0,confirmation=0"); err != nil {
		t.Fatal(err)
	}
	inspectAppointment(t, msg, true)
	inspectAppointment(t, appointmentMessage(t, d, 1), false)
	inspectAppointment(t, appointmentMessage(t, d, 0), false)
	other := d
	other.Locale = i18n.Get("zh")
	inspectAppointment(t, appointmentMessage(t, other, 24), false)
	other = d
	other.EventTypeSlug = "unconfigured"
	inspectAppointment(t, appointmentMessage(t, other, 24), false)
	path := d.Design.permissions.path
	if err := os.Chmod(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	inspectAppointment(t, msg, false)
	if err := os.Chmod(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	inspectAppointment(t, msg, true)
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	inspectAppointment(t, msg, false)
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("CREATE TABLE ambiguous AS SELECT * FROM reference_grants;INSERT INTO ambiguous SELECT * FROM reference_grants;DROP TABLE reference_grants;ALTER TABLE ambiguous RENAME TO reference_grants"); err != nil {
		t.Fatal(err)
	}
	inspectAppointment(t, msg, false)
	for _, origin := range []string{"http://example.invalid", "https://guest@example.invalid", "https://example.invalid/a", "https://example.invalid?tracking=x"} {
		if d.Design.SetReferenceStore(path, origin) {
			t.Fatal("invalid origin")
		}
	}
	inspectAppointment(t, msg, false)
}

func TestReferenceIsolation(t *testing.T) {
	d, db := designFixture(t)
	if _, err := db.Exec(exampleGrant); err != nil {
		t.Fatal(err)
	}
	m := &captureMailer{}
	if err := SendConfirmationToHost(context.Background(), m, d); err != nil {
		t.Fatal(err)
	}
	if err := SendCancellationToAttendee(context.Background(), m, d); err != nil {
		t.Fatal(err)
	}
	for _, msg := range m.all() {
		if bytes.Contains(mustBuildRaw(t, smtpForTest(), msg), []byte("cid:")) {
			t.Fatal("unrelated mail changed")
		}
	}
	d.Design = nil
	for _, hours := range []int{0, 24, 1} {
		msg := appointmentMessage(t, d, hours)
		raw := mustBuildRaw(t, smtpForTest(), msg)
		if bytes.Contains(raw, []byte("List-Unsubscribe")) || bytes.Contains(raw, []byte("multipart/related")) || !bytes.Contains(raw, []byte(d.LogoURL)) {
			t.Fatal("changed default")
		}
	}
}

func TestReferenceMultipartPost(t *testing.T) {
	d, db := designFixture(t)
	if _, err := db.Exec(exampleGrant); err != nil {
		t.Fatal(err)
	}
	msg := appointmentMessage(t, d, 24)
	link, err := url.Parse(inspectAppointment(t, msg, true))
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	d.Design.RegisterReferenceStop(mux)
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if err := form.WriteField("List-Unsubscribe", "One-Click"); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPost, link.String(), &body)
	r.Header.Set("Content-Type", form.FormDataContentType())
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	inspectAppointment(t, msg, false)
}

func TestReferenceArtworkValidation(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "artwork.json")
	for _, name := range []string{"<img>", "https://example.invalid", "bad\nname", strings.Repeat("x", 61)} {
		data, err := json.Marshal(map[string]any{"logo": b.Bytes(), "marks": []any{map[string]any{"name": name, "png": b.Bytes()}}})
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(file, data, 0600); err != nil {
			t.Fatal(err)
		}
		design, err := LoadAppointmentDesign(file)
		if err == nil || design == nil || len(design.Logo) == 0 || len(design.Marks) > 0 || len(design.Cards) > 0 {
			t.Fatal("invalid artwork must retain brand only")
		}
	}
	for _, raw := range []string{`{"logo":"https://example.invalid/brand.png"}`, `{"html":"<script>"}`, strings.Repeat("a", 513<<10)} {
		if err := os.WriteFile(file, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		if design, err := LoadAppointmentDesign(file); err == nil || design != nil {
			t.Fatal("unsafe design accepted")
		}
	}
}
