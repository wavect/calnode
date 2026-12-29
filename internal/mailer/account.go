package mailer

import (
	"bytes"
	"fmt"
	"strings"
)

// Account mail uses local branding only. Its action can contain a bearer
// token, so it never embeds remote assets or appointment reference cards.
type accountCopy struct {
	title, preview, body, action, note string
}

var accountHTML = content(`{{define "content"}}
<p style="margin:0 0 16px;">{{.Access}}</p>
{{template "action" .}}
{{if .CustomNote}}<p style="margin:16px 0 0;font-size:14px;line-height:21px;color:#56565b;">{{.CustomNote}}</p>{{end}}
{{end}}`)

func (design *AppointmentDesign) account(to, link string, en, de accountCopy) Message {
	d := BookingData{Design: design}
	d.Locale = d.operatorLocale()
	if design != nil {
		d.BrandName = design.OperatorName
	}
	c := en
	if d.LocaleCode() == "de" {
		c = de
	}
	a := appointmentData{BookingData: d, Headline: c.title, Preview: c.preview, ActionURL: link, Action: c.action, Access: c.body}
	a.CustomNote = c.note
	lines := []string{c.title, c.body}
	if link != "" {
		lines = append(lines, c.action+"\n"+link)
	}
	if c.note != "" {
		lines = append(lines, c.note)
	}
	msg := Message{To: []string{to}, Subject: c.title, Text: strings.Join(lines, "\n\n") + "\n"}
	var html bytes.Buffer
	if accountHTML.ExecuteTemplate(&html, "layout", a) == nil {
		msg.HTML = html.String()
		msg.artwork = &artwork{a, "", accountHTML}
	}
	return msg
}

func (design *AppointmentDesign) Login(to, link string) Message {
	return design.account(to, link,
		accountCopy{"Sign in to Calnode", "This sign-in link expires in 15 minutes.", "Use this link once within 15 minutes. Keep it private.", "Sign in", "If you didn’t request a link, ignore this email."},
		accountCopy{"Bei Calnode anmelden", "Dein Anmeldelink läuft in 15 Minuten ab.", "Du kannst den Link innerhalb von 15 Minuten einmal verwenden. Gib ihn nicht weiter.", "Anmelden", "Du hast keinen Link angefordert? Dann ignoriere diese E-Mail."})
}

func (design *AppointmentDesign) PasswordReset(to, link string) Message {
	return design.account(to, link,
		accountCopy{"Reset your Calnode password", "This reset link expires in one hour.", "Use this link once within one hour to choose a new password.", "Set a new password", "If you didn’t request this, ignore this email. Your password won’t change."},
		accountCopy{"Calnode-Passwort zurücksetzen", "Der Link läuft in einer Stunde ab.", "Du kannst mit diesem Link innerhalb einer Stunde einmal ein neues Passwort festlegen.", "Neues Passwort festlegen", "Du hast das nicht angefordert? Dann ignoriere diese E-Mail. Dein Passwort bleibt unverändert."})
}

func (design *AppointmentDesign) TeamInvite(to, link, admin string) Message {
	return design.account(to, link,
		accountCopy{"Join your team on Calnode", "You have seven days to accept.", fmt.Sprintf("%s invited you to Calnode. This invitation works only for this email address and expires in seven days.", admin), "Set up your account", "If you weren’t expecting this invitation, ignore this email."},
		accountCopy{"Einladung zu Calnode", "Du hast sieben Tage Zeit, die Einladung anzunehmen.", fmt.Sprintf("%s lädt dich zu Calnode ein. Die Einladung gilt nur für diese E-Mail-Adresse und läuft nach sieben Tagen ab.", admin), "Konto einrichten", "Du hast keine Einladung erwartet? Dann ignoriere diese E-Mail."})
}

func (design *AppointmentDesign) DeliveryTest(to string) Message {
	return design.account(to, "",
		accountCopy{"[TEST] Calnode email delivery", "Check the sender and delivery time.", "This test used your current mail settings. Check the sender and delivery time before you enable notifications.", "", ""},
		accountCopy{"[TEST] E-Mail-Versand mit Calnode", "Prüfe Absender und Zustellzeit.", "Diese Testmail wurde mit deinen aktuellen Einstellungen verschickt. Prüfe Absender und Zustellzeit, bevor du Benachrichtigungen aktivierst.", "", ""})
}
