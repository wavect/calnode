package mailer

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"strings"
	"text/template"
	"time"

	"github.com/calnode/calnode/internal/i18n"
)

// Every transport starts with the same recipient-specific text and HTML.
// The SMTP renderer may later add the local logo and eligible references.
type appointmentData struct {
	BookingData
	Automatic                                                  string
	InlineBrand                                                bool
	References                                                 *referenceView
	Headline, Preview, When, Zone, Previous, WithName, Contact string
	Access, Action, ActionURL, Preparation, Calendar, Manage   string
}

func (d BookingData) operatorLocale() *i18n.Locale {
	if d.Design != nil && d.Design.OperatorLanguage == "de" {
		return i18n.Get("de")
	}
	return i18n.Default()
}

func mailDate(d BookingData, t time.Time) string {
	switch d.LocaleCode() {
	case "de":
		month := [...]string{"", "Jan.", "Feb.", "März", "Apr.", "Mai", "Juni", "Juli", "Aug.", "Sept.", "Okt.", "Nov.", "Dez."}
		day := [...]string{"So.", "Mo.", "Di.", "Mi.", "Do.", "Fr.", "Sa."}
		return fmt.Sprintf("%s, %d. %s %d, %s", day[t.Weekday()], t.Day(), month[t.Month()], t.Year(), t.Format("15:04"))
	case "zh":
		return t.Format("2006年1月2日 15:04")
	}
	return d.locale().FormatDateTime(t)
}

func mailZone(d BookingData) *time.Location {
	zone, err := time.LoadLocation(d.OrganizerTimezone)
	if err != nil || zone == time.Local {
		return time.UTC
	}
	return zone
}

// Include both offsets and both dates when a DST transition or midnight
// makes a single local range ambiguous.
func appointmentTime(d BookingData) (string, string, string) {
	zone := mailZone(d)
	start, end := d.StartAt.In(zone), d.EndAt.In(zone)
	date := mailDate(d, start)
	finish := d.locale().FormatTimeOfDay(end)
	label := zone.String()
	if d.LocaleCode() == "de" && label == "Europe/Vienna" {
		label = "Wien"
	}
	if start.Year() != end.Year() || start.YearDay() != end.YearDay() || start.Format("-07:00") != end.Format("-07:00") {
		return date, fmt.Sprintf("%s UTC%s – %s UTC%s", date, start.Format("-07:00"), mailDate(d, end), end.Format("-07:00")), label
	}
	when := date + " – " + finish
	if d.LocaleCode() == "de" {
		when = date + "–" + finish + " Uhr"
	}
	offset := "UTC" + start.Format("-07:00")
	if label == "UTC" {
		return date, when, offset
	}
	return date, when, label + " · " + offset
}

func (a appointmentData) WithLine() string {
	if a.WithName == "" {
		return ""
	}
	if a.LocaleCode() == "de" {
		return "Mit " + a.WithName
	}
	return a.T("email_label_with") + ": " + a.WithName
}

func (a *appointmentData) access(c appointmentCopy, locationType string, host bool) {
	value := a.LocationValue
	if strings.HasPrefix(value, "tel:") {
		if host {
			a.Access = strings.TrimPrefix(value, "tel:")
		} else {
			a.Access = c.Phone
		}
	} else if (locationType == "in_person" || locationType == "phone") && value != "" {
		a.Access = value
	} else if u, err := url.Parse(value); err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && !strings.ContainsAny(value, " <>\"") {
		a.ActionURL, a.Action = value, c.Join
	} else if locationType == "" && value != "" && !strings.Contains(value, "://") && !strings.ContainsAny(value, "<>") && !strings.HasPrefix(strings.ToLower(value), "javascript:") {
		a.Access = value
	} else if !host {
		a.Access = c.Missing
	}
}

func bookingMessage(kind string, d BookingData, host bool) Message {
	to := d.OrganizerEmail
	if host {
		to = d.HostEmail
		d.Locale = d.operatorLocale()
		d.CustomNote, d.SubjectOverride, d.ManageURL = "", "", ""
		d.Notice = nil
		if kind == "confirmation" && d.PrivateHostURL != "" {
			d.LocationValue = d.PrivateHostURL
		}
	}
	c := mailCopy(d.LocaleCode())
	a := appointmentData{BookingData: d, WithName: d.HostName}
	a.Preview, a.When, a.Zone = appointmentTime(d)
	if host {
		a.WithName, a.Contact = d.OrganizerName, d.OrganizerEmail
	}
	artworkKind := ""
	switch kind {
	case "confirmation":
		a.Headline = c.Confirmed
		if host {
			a.Headline = "New booking"
			if d.LocaleCode() == "de" {
				a.Headline = "Neue Buchung"
			}
			if d.Reassigned {
				a.Headline = "Booking assigned to you"
				if d.LocaleCode() == "de" {
					a.Headline = "Du übernimmst diesen Termin"
				}
			}
		} else if d.Reassigned {
			a.Headline = c.Reassigned
		} else {
			artworkKind = kind
		}
	case "reschedule":
		a.Headline = c.Moved
		if !d.PreviousStartAt.IsZero() {
			old := d.PreviousStartAt.In(mailZone(d))
			a.Previous = mailDate(d, old) + " UTC" + old.Format("-07:00")
		}
	case "reminder":
		a.Headline = c.Reminder
		a.Notice = nil
	case "cancellation":
		a.Headline = c.Cancelled
		a.Notice = nil
		a.ManageURL = ""
		if u, err := url.Parse(d.BaseURL); !host && err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.User == nil && d.EventTypeSlug != "" {
			a.ActionURL = strings.TrimRight(d.BaseURL, "/") + "/book/" + url.PathEscape(d.EventTypeSlug)
			a.Action = d.T("email_rebook_button")
		}
	default:
		return Message{}
	}
	if kind != "cancellation" {
		a.CancellationReason = ""
		a.access(c, "", host)
		if !host {
			a.Calendar = c.Calendar
		}
		if !d.HideManageLink && d.ManageURL != "" {
			a.Manage = c.Manage
		}
	}
	return a.message(to, d.subjectOr(a.Headline), artworkKind)
}

// SendAppointmentReminder deliberately excludes custom subjects and notes,
// recording notices and calendar actions from both service reminders.
func SendAppointmentReminder(ctx context.Context, m Mailer, d BookingData, lang, locationType string, hours int) error {
	artworkKind := fmt.Sprintf("%dh", hours)
	if d.Locale == nil || d.Locale.Code != lang {
		artworkKind = ""
	}
	d.Locale = i18n.Get(lang)
	c := mailCopy(d.LocaleCode())
	d.Notice = nil
	d.CustomNote, d.BookingID, d.CancellationReason = "", "", ""
	a := appointmentData{BookingData: d, Headline: c.Hour, WithName: d.HostName, Automatic: c.Automatic}
	if hours == 24 {
		a.Headline, a.Preparation = c.Day, c.Preparation
	}
	a.Preview, a.When, a.Zone = appointmentTime(d)
	a.access(c, locationType, false)
	if d.ManageURL != "" && !d.HideManageLink {
		a.Manage = c.Manage
	}
	return m.Send(ctx, a.message(d.OrganizerEmail, a.Headline, artworkKind))
}

func (a appointmentData) message(to, subject, kind string) Message {
	var plain, html bytes.Buffer
	msg := Message{To: []string{to}, Subject: subject}
	if err := appointmentPlain.Execute(&plain, a); err != nil {
		msg.Text = "(template render error: " + err.Error() + ")"
		return msg
	}
	msg.Text = plain.String()
	if err := appointmentHTML.ExecuteTemplate(&html, "layout", a); err == nil {
		msg.HTML = html.String()
		msg.artwork = &artwork{a, kind, appointmentHTML}
	}
	return msg
}

var appointmentPlain = template.Must(template.New("appointment").Parse(`{{.Headline}}
{{.When}}
{{.Zone}}
{{.EventTypeName}}{{if .WithName}}
{{.WithLine}}{{end}}{{if .Contact}}
{{.Contact}}{{end}}{{if .Previous}}
{{.T "email_label_was"}}: {{.Previous}}{{end}}
{{if .CancellationReason}}
{{.T "email_label_reason"}}: {{.CancellationReason}}
{{end}}{{if .Access}}
{{.Access}}
{{end}}{{if .ActionURL}}
{{.Action}}
{{.ActionURL}}
{{end}}{{if .Preparation}}
{{.Preparation}}
{{end}}{{if .CustomNote}}
{{.CustomNote}}
{{end}}{{if .Manage}}
{{.Manage}}
{{.ManageURL}}
{{end}}{{if .Calendar}}
{{.Calendar}}
{{.T "email_calendar_google"}}: {{.GoogleCalURL}}
{{.T "email_calendar_outlook"}}: {{.OutlookCalURL}}
{{end}}{{with .Notice}}
{{.}}
{{end}}{{if .BookingID}}
{{.Tf "email_booking_reference" .BookingID}}
{{end}}
{{if .Automatic}}{{.Automatic}} · {{end}}{{.Brand}}
`))
