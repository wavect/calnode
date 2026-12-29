package mailer

import "html/template"

// Fixed presentation tables and inline styles keep the same hierarchy in
// clients that discard stylesheets. The conditional shell caps Outlook width.
const htmlLayout = `{{define "layout"}}<!doctype html>
<html lang="{{.LocaleCode}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"></head>
<body style="margin:0;padding:0;background:#f5f5f7;color:#1d1d1f;">
<div style="display:none;max-height:0;overflow:hidden;mso-hide:all;" aria-hidden="true">{{.Preview}}</div>
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="width:100%;border-spacing:0;table-layout:fixed;background:#f5f5f7;"><tr><td align="center" style="padding:20px 8px;">
<!--[if mso]><table role="presentation" width="600" cellspacing="0" cellpadding="0"><tr><td><![endif]-->
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="margin:0 auto;width:100%;max-width:600px;border-spacing:0;table-layout:fixed;background:#ffffff;border-radius:16px;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Helvetica,Arial,sans-serif;color:#1d1d1f;overflow-wrap:anywhere;word-break:break-word;">
{{if or .InlineBrand .LogoURL}}<tr><td align="center" style="padding:22px 24px;border-bottom:1px solid #e6e6e8;text-align:center;line-height:24px;">
{{if .InlineBrand}}<img src="cid:brand@appointment.invalid" alt="{{.Brand}}" width="120" style="margin:0 auto;width:120px;height:auto;max-width:100%;display:block;border:0;">
{{else}}<img src="{{.LogoURL}}" alt="{{.Brand}}" height="{{.LogoPx}}" style="margin:0 auto;height:{{.LogoPx}}px;width:auto;max-width:100%;opacity:{{.LogoOpacityCSS}};display:block;border:0;">{{end}}
</td></tr>{{end}}
{{if .BannerURL}}<tr><td style="padding:0;line-height:0;font-size:0;"><img src="{{.BannerURL}}" alt="" width="600" style="width:100%;max-width:100%;height:auto;opacity:{{.BannerOpacityCSS}};display:block;border:0;"></td></tr>{{end}}
<tr><td align="left" style="padding:24px;color:#1d1d1f;font-size:16px;line-height:24px;overflow-wrap:anywhere;word-break:break-word;">
<h1 style="margin:0 0 16px;font-size:24px;line-height:29px;font-weight:600;letter-spacing:-.4px;">{{.Headline}}</h1>
{{template "content" .}}
</td></tr>{{with .References}}{{template "references" .}}{{end}}
</table>
<!--[if mso]></td></tr></table><![endif]-->
</td></tr></table></body></html>{{end}}

{{define "action"}}{{if .ActionURL}}
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="width:100%;border-spacing:0;table-layout:fixed;"><tr><td align="center" bgcolor="#36797d" style="background:#36797d;border-radius:28px;mso-padding-alt:12px 22px;">
<a href="{{.ActionURL}}" style="display:block;padding:12px 22px;font-size:16px;line-height:22px;font-weight:600;text-align:center;text-decoration:none;color:#fff;overflow-wrap:anywhere;">{{.Action}}</a>
</td></tr></table>{{end}}{{end}}`

var htmlBase = template.Must(template.New("base").Parse(htmlLayout + referencePanel))

func content(def string) *template.Template {
	return template.Must(template.Must(htmlBase.Clone()).Parse(def))
}

var appointmentHTML = content(`{{define "content"}}
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="width:100%;border-spacing:0;table-layout:fixed;margin:0 0 20px;background:#f5f5f7;border-radius:12px;"><tr><td style="padding:16px;overflow-wrap:anywhere;word-break:break-word;color:#1d1d1f;font-size:16px;line-height:24px;">
<p style="margin:0;font-weight:600;">{{.When}}</p>
<p style="margin:0 0 8px;font-size:14px;line-height:21px;color:#56565b;">{{.Zone}}</p>
{{.EventTypeName}}{{if .WithName}}<br>{{.WithLine}}{{end}}{{if .Contact}}<br><span style="font-size:14px;line-height:21px;color:#56565b;">{{.Contact}}</span>{{end}}
{{if .Previous}}<p style="margin:8px 0 0;font-size:14px;line-height:21px;color:#56565b;">{{.T "email_label_was"}}: {{.Previous}}</p>{{end}}
</td></tr></table>
{{if .CancellationReason}}<p style="margin:0 0 16px;">{{.T "email_label_reason"}}: {{.CancellationReason}}</p>{{end}}
{{if .Access}}<p style="margin:0;">{{.Access}}</p>{{end}}
{{template "action" .}}
{{if .Preparation}}<p style="margin:16px 0 0;">{{.Preparation}}</p>{{end}}
{{if .CustomNote}}<div style="margin:16px 0 0;white-space:pre-line;">{{.CustomNote}}</div>{{end}}
{{if .Manage}}<p style="margin:16px 0 0;font-size:14px;line-height:21px;"><a href="{{.ManageURL}}" style="color:#36797d;text-decoration:underline;">{{.Manage}}</a></p>{{end}}
{{if .Calendar}}<p style="margin:16px 0 0;font-size:14px;line-height:21px;color:#56565b;">{{.Calendar}}<br><a href="{{.GoogleCalURL}}" style="color:#36797d;text-decoration:underline;">{{.T "email_calendar_google"}}</a> · <a href="{{.OutlookCalURL}}" style="color:#36797d;text-decoration:underline;">{{.T "email_calendar_outlook"}}</a></p>{{end}}
{{with .Notice}}<p style="margin:20px 0 0;padding-top:16px;border-top:1px solid #e6e6e8;font-size:14px;line-height:21px;color:#56565b;">{{.Text}} <a href="{{.URL}}" style="color:#36797d;text-decoration:underline;">{{.Label}}</a></p>{{end}}
{{if .Automatic}}<p style="margin:16px 0 0;font-size:14px;line-height:21px;color:#56565b;">{{.Automatic}} · {{.Brand}}</p>{{end}}
{{if .BookingID}}<p style="margin:16px 0 0;font-size:14px;line-height:21px;color:#56565b;overflow-wrap:anywhere;word-break:break-all;">{{.Tf "email_booking_reference" .BookingID}}</p>{{end}}
{{end}}`)
