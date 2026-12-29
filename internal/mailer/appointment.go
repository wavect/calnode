package mailer

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"strings"
	"text/template"
	"time"
)

// Appointment reminders are service messages. They deliberately do not
// include the event's free-form subject, notes or recording disclosures.
type appointmentCopy struct {
	Subject, Preparation, Join, Manage, Phone, Missing string
}

var appointmentText = map[string]appointmentCopy{
	"en": {
		"Automated reminder", "Bring the main question you’d like us to answer.",
		"Join meeting", "Reschedule or cancel", "We’ll call you at the number you provided.",
		"Please check your invitation for access details. If they’re missing, contact the organizer.",
	},
	"de": {
		"Automatische Terminerinnerung", "Überlege dir, welche Frage wir zuerst klären sollen.",
		"Am Termin teilnehmen", "Termin verschieben oder absagen", "Wir rufen dich unter der angegebenen Nummer an.",
		"Die Zugangsdaten findest du in der Einladung. Falls sie fehlen, kontaktiere bitte die einladende Person.",
	},
	"es": {
		"Recordatorio automático", "Piensa en la pregunta principal que te gustaría resolver.",
		"Unirse a la reunión", "Cambiar la fecha o cancelar", "Te llamaremos al número que indicaste.",
		"Consulta los datos de acceso en la invitación. Si faltan, contacta con quien organizó la reunión.",
	},
	"zh": {
		"自动会议提醒", "请想一想你最希望解决的问题。",
		"加入会议", "改期或取消", "我们会拨打你提供的电话号码。",
		"请查看邀请中的参会信息。如有缺失，请联系会议组织者。",
	},
}

type appointmentData struct {
	InlineBrand bool
	References  *referenceView
	BookingData
	appointmentCopy
	Language, When, JoinURL, Access string
}

func (d appointmentData) LocaleCode() string { return d.Language }

var appointmentPlain = template.Must(template.New("appointment").Parse(`{{.Brand}} · {{.Subject}}

{{.EventTypeName}} · {{.HostName}}
{{.When}}

{{if .JoinURL}}{{.Join}}
{{.JoinURL}}{{else}}{{.Access}}{{end}}
{{if .Preparation}}
{{.Preparation}}
{{end}}{{if .ManageURL}}
{{.Manage}}
{{.ManageURL}}
{{end}}`))

var appointmentHTML = content(`{{define "content"}}
<p style="color:#52525b;margin:0 0 12px">{{.Brand}} · {{.Subject}}</p>
<strong>{{.EventTypeName}} · {{.HostName}}</strong>
<p>{{.When}}</p>
{{if .JoinURL}}<a href="{{.JoinURL}}" style="display:block;text-align:center;background:#18181b;color:white;padding:12px;border-radius:8px">{{.Join}}</a>{{else}}<p>{{.Access}}</p>{{end}}
{{if .Preparation}}<p>{{.Preparation}}</p>{{end}}
{{if .ManageURL}}<p><a href="{{.ManageURL}}">{{.Manage}}</a></p>{{end}}
{{end}}`)

// SendAppointmentReminder uses the native branded layout and mail transport.
func SendAppointmentReminder(ctx context.Context, m Mailer, d BookingData, lang, locationType string, hours int) error {
	wording, ok := appointmentText[lang]
	if !ok {
		lang = "en"
		wording = appointmentText[lang]
	}
	a := appointmentData{BookingData: d, appointmentCopy: wording, Language: lang, Access: wording.Missing}
	if hours != 24 {
		a.Preparation = ""
	}
	zone, err := time.LoadLocation(d.OrganizerTimezone)
	if err != nil || zone == time.Local {
		zone = time.UTC
	}
	start, end := d.StartAt.In(zone), d.EndAt.In(zone)
	date := d.locale().FormatDateTime(start)
	finish := d.locale().FormatTimeOfDay(end)
	if lang == "zh" {
		date = start.Format("2006年1月2日 15:04")
		finish = end.Format("15:04")
	}
	if start.YearDay() != end.YearDay() || start.Format("-07:00") != end.Format("-07:00") {
		finish = d.locale().FormatDateTime(end)
		if lang == "zh" {
			finish = end.Format("2006年1月2日 15:04")
		}
		a.When = fmt.Sprintf("%s UTC%s – %s UTC%s (%s)", date, start.Format("-07:00"), finish, end.Format("-07:00"), zone.String())
	} else {
		a.When = fmt.Sprintf("%s – %s (%s, UTC%s)", date, finish, zone.String(), start.Format("-07:00"))
	}
	if locationType == "phone" && strings.HasPrefix(d.LocationValue, "tel:") {
		a.Access = a.Phone
	} else if (locationType == "in_person" || locationType == "phone") && d.LocationValue != "" {
		a.Access = d.LocationValue
	} else if u, err := url.Parse(d.LocationValue); err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && !strings.ContainsAny(d.LocationValue, " <>\"") {
		a.JoinURL = d.LocationValue
	}
	var plain, html bytes.Buffer
	if err := appointmentPlain.Execute(&plain, a); err != nil {
		return err
	}
	if err := appointmentHTML.ExecuteTemplate(&html, "layout", a); err != nil {
		return err
	}
	return m.Send(ctx, Message{
		artwork: &artwork{a, fmt.Sprintf("%dh", hours), appointmentHTML},
		To:      []string{d.OrganizerEmail},
		Subject: a.Subject + " · " + d.EventTypeName + " · " + date,
		Text:    plain.String(),
		HTML:    html.String(),
	})
}
