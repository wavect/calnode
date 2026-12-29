package mailer

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

// AppointmentDesign is local, immutable artwork. An image is never fetched
// while sending. References have an independent, per-delivery permission gate.
type AppointmentDesign struct {
	OperatorLanguage string `json:"operator_language,omitempty"`
	OperatorName     string `json:"operator_name,omitempty"`
	Logo             []byte
	Marks            []struct {
		Name string
		PNG  []byte
	}
	Cards       map[string]map[string]map[string]referenceCard // slug, language, delivery
	permissions *referenceStore
}
type referenceCard struct {
	Suffix, Label, Title, Body, BodyLang, Attribution, Clients, Ranking string
}

func plain(s string, max int) bool {
	return utf8.ValidString(s) && strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= max &&
		!strings.ContainsAny(s, "<>@") && !strings.Contains(s, "://") && strings.IndexFunc(s, unicode.IsControl) < 0
}

func sanitizePNG(data []byte) ([]byte, error) {
	c, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || c.Width > 1200 || c.Height > 600 {
		return nil, errors.New("invalid image dimensions")
	}
	im, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err = png.Encode(&buf, im); err != nil || buf.Len() > 128<<10 {
		return nil, errors.New("invalid image")
	}
	return buf.Bytes(), nil
}

// LoadAppointmentDesign returns a usable brand-only design alongside
// an error if the logo is valid but a reference fails validation.
func LoadAppointmentDesign(file string) (*AppointmentDesign, error) {
	invalid := errors.New("invalid appointment artwork")
	if !filepath.IsAbs(file) {
		return nil, invalid
	}
	if st, err := os.Lstat(file); err != nil || !st.Mode().IsRegular() {
		return nil, invalid
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil || !st.Mode().IsRegular() || st.Size() > 512<<10 {
		return nil, invalid
	}
	var d AppointmentDesign
	dec := json.NewDecoder(io.LimitReader(f, 512<<10))
	dec.DisallowUnknownFields()
	if dec.Decode(&d) != nil || dec.Decode(new(any)) != io.EOF {
		return nil, invalid
	}
	if d.Logo, err = sanitizePNG(d.Logo); err != nil {
		return nil, invalid
	}
	if d.OperatorLanguage != "" && d.OperatorLanguage != "en" && d.OperatorLanguage != "de" || d.OperatorName != "" && !plain(d.OperatorName, 80) {
		return nil, invalid
	}
	brandOnly := &AppointmentDesign{Logo: d.Logo, OperatorLanguage: d.OperatorLanguage, OperatorName: d.OperatorName}
	if len(d.Marks) > 4 || len(d.Cards) > 0 && len(d.Marks) == 0 {
		return brandOnly, invalid
	}
	for i, m := range d.Marks {
		if d.Marks[i].PNG, err = sanitizePNG(m.PNG); err != nil || !plain(m.Name, 60) {
			return brandOnly, invalid
		}
	}
	for slug, languages := range d.Cards {
		if !plain(slug, 100) {
			return brandOnly, invalid
		}
		for lang, cards := range languages {
			if lang != "de" && lang != "en" {
				return brandOnly, invalid
			}
			for kind, c := range cards {
				if (kind != "confirmation" && kind != "24h" && kind != "1h") ||
					!plain(c.Label, 60) || !plain(c.Suffix, 64) || !plain(c.Title, 100) ||
					!plain(c.Body, 320) || !plain(c.Attribution, 140) || !plain(c.Clients, 50) ||
					!plain(c.Ranking, 140) || (c.BodyLang != "de" && c.BodyLang != "en") {
					return brandOnly, invalid
				}
			}
		}
	}
	return &d, nil
}

type artwork struct {
	data   appointmentData
	kind   string
	layout *template.Template
}

type inlineImage struct {
	id   string
	data []byte
}
type referenceView struct {
	referenceCard
	Link, Unsubscribe, Explanation string
	Names                          []string
}

const referencePanel = `{{define "references"}}
<tr><td style="padding:0 24px 24px;color:#1d1d1f;line-height:1.5;overflow-wrap:anywhere;word-break:break-word;">
<table width="100%" role="presentation" cellpadding="0" cellspacing="0" style="width:100%;border-spacing:0;table-layout:fixed;border-top:1px solid #e1e6e8;"><tr><td style="padding:20px 0 0;">
<p style="margin:0 0 6px;font-size:14px;line-height:21px;font-weight:600;color:#36797d;">{{.Label}}</p>
<p style="margin:0 0 6px;font-size:18px;font-weight:600;letter-spacing:-.3px;">{{.Title}}</p>
<p lang="{{.BodyLang}}" style="margin:0 0 6px;font-size:16px;line-height:24px;">{{.Body}}</p>
<p style="margin:0 0 18px;font-size:14px;line-height:21px;color:#505a60;">{{.Attribution}}</p>
<p style="margin:0 0 8px;font-size:14px;line-height:21px;color:#505a60;">{{.Clients}}</p>
<div style="text-align:center;font-size:0;background:#fff;">{{range $i,$n := .Names}}<span style="display:inline-block;width:50%;max-width:128px;padding:8px 0;line-height:32px;vertical-align:middle;"><img src="cid:mark{{$i}}@appointment.invalid" alt="{{$n}}" width="86" style="width:86px;max-width:92%;height:auto;vertical-align:middle;border:0;font-size:12px;line-height:1.3;"></span>{{end}}</div>
<p style="margin:12px 0 18px;color:#34484a;font-size:14px;line-height:21px;">{{.Ranking}}</p>
<p style="margin:0;font-size:14px;line-height:21px;color:#56565b;"><a href="{{.Link}}" style="color:#36797d;text-decoration:underline;">{{.Unsubscribe}}</a><br>{{.Explanation}}</p>
</td></tr></table></td></tr>{{end}}`

func (a *artwork) decorate(msg *Message) {
	if a == nil || a.data.Design == nil || len(a.data.Design.Logo) == 0 || msg.HTML == "" || len(msg.To) != 1 {
		return
	}
	d := a.data
	d.InlineBrand = true
	d.LogoURL, d.BannerURL = "", ""
	v := a.authorize(msg.To[0])
	d.References = v
	var body bytes.Buffer
	if a.layout.ExecuteTemplate(&body, "layout", d) != nil {
		return
	}
	msg.HTML = body.String()
	msg.inline = []inlineImage{{"brand@appointment.invalid", d.Design.Logo}}
	if v == nil {
		return
	}
	msg.Subject += " · " + v.Suffix
	msg.Text += fmt.Sprintf("\n\n%s\n%s\n%s\n%s\n\n%s: %s\n%s\n\n%s: %s\n%s\n", v.Label, v.Title, v.Body, v.Attribution, v.Clients, strings.Join(v.Names, ", "), v.Ranking, v.Unsubscribe, v.Link, v.Explanation)
	msg.unsubscribe = v.Link
	for i, m := range d.Design.Marks {
		msg.inline = append(msg.inline, inlineImage{fmt.Sprintf("mark%d@appointment.invalid", i), m.PNG})
	}
}

// Called from SMTP serialization, including retries. Other transports
// keep the native message because they cannot carry these inline parts.
func (a *artwork) authorize(to string) *referenceView {
	if a.kind != "confirmation" && a.kind != "24h" && a.kind != "1h" {
		return nil
	}
	d := a.data
	card, ok := d.Design.Cards[d.EventTypeSlug][d.LocaleCode()][a.kind]
	if to != d.OrganizerEmail || !ok || d.Design.permissions == nil || d.Locale == nil {
		return nil
	}
	link := d.Design.permissions.issue(to, d.LocaleCode(), a.kind)
	if link == "" {
		return nil
	}
	v := &referenceView{referenceCard: card, Link: link, Unsubscribe: "Unsubscribe from references", Explanation: "Your appointment and service reminders stay unchanged."}
	if d.LocaleCode() == "de" {
		v.Unsubscribe = "Referenzen abbestellen"
		v.Explanation = "Termin und Erinnerungen bleiben bestehen."
	}
	for _, mark := range d.Design.Marks {
		v.Names = append(v.Names, mark.Name)
	}
	return v
}
