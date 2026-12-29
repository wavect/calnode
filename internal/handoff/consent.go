package handoff

import (
	"bytes"
	"encoding/json"
	"strings"
)

// Offer is available only for operators who can honor the local processing
// and protected summary delivery described here.
type Offer struct {
	PresentationToken string `json:"presentation_token,omitempty"`
	Version           string `json:"notice_version"`
	Lang              string `json:"lang"`
	Label             string `json:"label"`
	YesLabel          string `json:"yes_label"`
	NoLabel           string `json:"no_label"`
	Details           string `json:"details"`
	PrivacyURL        string `json:"privacy_url"`
	PrivacyLabel      string `json:"privacy_label"`
}

func (c Config) Offer(lang string) *Offer {
	if !noticeVersion.MatchString(c.Version) {
		return nil
	}
	o := &Offer{Version: c.Version, Lang: lang}
 if o.Checkbox() {
  return c.meetingOffer(o)
 }
	switch lang {
	case "de":
		o.Label = "Möchtest du nach dem Termin eine kostenlose Gesprächszusammenfassung?"
		o.YesLabel = "Ja, Gespräch aufzeichnen und mir die Zusammenfassung bereitstellen"
		o.NoLabel = "Nein, ohne Aufnahme buchen"
		o.Details = "So hast du Entscheidungen und nächste Schritte, ohne mitschreiben zu müssen. Die Aufnahme ist freiwillig und jederzeit widerrufbar. Der Termin bleibt gleich. Erst wenn alle Anwesenden zustimmen, zeichnet " + c.Operator + " Ton, Video und geteilte Bildschirme auf. Aufnahme, Speicherung, Transkription und KI-Zusammenfassung erfolgen auf eigenen Systemen in Österreich. Die Videoplattform verarbeitet den Anruf weiterhin. Nur nach erfolgreicher Aufnahme und Prüfung stellen wir dir die Zusammenfassung über einen geschützten persönlichen Zugang für höchstens sieben Tage bereit."
		o.PrivacyLabel = "Zweck, Fristen, Zugriff und Widerruf"
		o.PrivacyURL = c.PrivacyDE
	case "es":
		o.Label = "¿Quieres recibir un resumen gratuito después de la reunión?"
		o.YesLabel = "Sí, grabar la reunión y facilitarme el resumen"
		o.NoLabel = "No, reservar sin grabación"
		o.Details = "Tendrás las decisiones y los próximos pasos sin tomar notas. La grabación es voluntaria y puedes retirar tu consentimiento en cualquier momento. La cita es la misma. Solo si todos los presentes aceptan, " + c.Operator + " graba audio, vídeo y pantallas compartidas. La grabación, el almacenamiento, la transcripción y el resumen con IA se realizan en sistemas propios en Austria. La plataforma de videollamadas sigue tratando la llamada. Solo si la grabación se completa y revisamos el resumen, te daremos acceso personal y protegido durante un máximo de siete días."
		o.PrivacyLabel = "Fines, plazos, acceso y retirada"
		o.PrivacyURL = c.PrivacyES
	case "zh":
		o.Label = "你希望在会后免费获得会议摘要吗？"
		o.YesLabel = "是，录制会议并向我提供摘要"
		o.NoLabel = "否，预约但不录制"
		o.Details = "无需自己记笔记，即可回顾决定和后续步骤。录制完全自愿，你可随时撤回同意，预约不受影响。只有在所有在场人员同意后，" + c.Operator + " 才会录制音频、视频和共享屏幕。录制、存储、转写和 AI 摘要均在奥地利的自有系统上完成。会议平台仍会处理通话内容。仅当录制成功且摘要经过人工审核后，我们才会提供受保护、最长七天有效的个人访问权限。"
		o.PrivacyLabel = "用途、期限、访问权限和撤回同意"
		o.PrivacyURL = c.PrivacyZH
	case "en":
		o.Label = "Would you like a free summary after the meeting?"
		o.YesLabel = "Yes, record the call and share the summary with me"
		o.NoLabel = "No, book without recording"
		o.Details = "Keep track of decisions and next steps without taking notes. Recording is voluntary. You can withdraw at any time and get the same appointment either way. " + c.Operator + " records audio, video and shared screens only after everyone present agrees. Recording, storage, transcription and AI summaries use our own systems in Austria. The meeting platform still processes the call. Only after a successful recording and human review will we provide protected personal access to the summary for up to seven days."
		o.PrivacyLabel = "Purposes, timing, access and withdrawal"
		o.PrivacyURL = c.PrivacyEN
	default:
		return nil
	}
	if c.Optional() {
		switch lang {
		case "de":
			o.Label = "Dürfen wir das Gespräch für eine mögliche Zusammenfassung aufzeichnen?"
			o.YesLabel = "Ja, mit Aufnahme"
			o.Details = "Deine Wahl ist freiwillig, jederzeit widerrufbar und gilt bei Verschiebung derselben Buchung weiter. Der Termin bleibt gleich. Bei Nein oder ohne Auswahl fragen wir einmal per E-Mail nach. Du kannst dem jederzeit widersprechen. Ohne dein Ja gibt es keine Aufnahme. " + c.Operator + " startet erst mit mindestens zwei Personen, wenn alle eindeutig zugeordnet sind und zugestimmt haben. Bleibt eine Person allein, kann die Aufnahme bis zu fünf Minuten weiterlaufen. Bei rechtzeitiger Rückkehr ist kein neues Ja nötig. Ist der Raum leer oder der Anruf beendet, endet die Aufnahme sofort. Ton, Video und geteilte Bildschirme werden auf eigenen Systemen in Österreich aufgezeichnet, gespeichert, transkribiert und mit KI zusammengefasst. Die Videoplattform verarbeitet das Gespräch weiterhin. Nach gesonderter Empfängerprüfung können wir ausschließlich den manuell geprüften Zusammenfassungstext freigeben. Der geschützte Zugang endet spätestens sieben Tage nach Freigabe, bei Widerruf oder Fristablauf früher."
		case "en":
			o.Label = "May we record this meeting to prepare a possible summary?"
			o.YesLabel = "Yes, record the meeting"
			o.Details = "Your choice is voluntary, revocable at any time and stays with this booking if rescheduled. The appointment is the same either way. If you choose No or leave this blank, we will ask once by email. You can opt out at any time. No recording without your Yes. " + c.Operator + " starts only with at least two people, once everyone is identified and agrees. Recording may continue for up to five minutes with one person remaining. Returning within that time requires no new approval. Recording stops immediately when the room empties or the call ends. We record and store audio, video and shared screens, transcribe and prepare AI summaries on our own systems in Austria. The meeting platform still processes the call. We may release only manually reviewed summary text after a separate recipient check. Protected personal access lasts up to seven days from release and ends sooner upon withdrawal or expiry."
		case "es":
			o.Label = "¿Podemos grabar la reunión para preparar un posible resumen?"
			o.YesLabel = "Sí, grabar la reunión"
			o.Details = "Tu elección es voluntaria, revocable en cualquier momento y válida si cambia la hora de esta reserva. La cita es la misma. Si eliges No o lo dejas en blanco, te preguntaremos una vez por correo. Puedes oponerte cuando quieras. Sin tu sí no grabaremos. " + c.Operator + " solo empieza con al menos dos personas y tras identificar a todos y obtener su consentimiento. Si queda una persona, la grabación puede continuar hasta cinco minutos. Al volver a tiempo no hay que volver a aceptar. La grabación termina de inmediato al quedar la sala vacía o finalizar la llamada. Grabamos y almacenamos audio, vídeo y pantallas compartidas, transcribimos y resumimos con IA en sistemas propios en Austria. La plataforma sigue procesando la llamada. Solo podríamos compartir el texto del resumen revisado por una persona tras verificar al destinatario por separado. El acceso personal protegido dura hasta siete días desde su concesión y termina antes si se retira el consentimiento o vence el plazo."
		case "zh":
			o.Label = "是否同意录制会议，以便我们酌情制作摘要？"
			o.YesLabel = "是，同意录制"
			o.Details = "选择完全自愿，可随时撤回，不影响预约，同一预约改期后仍有效。如果选择“否”或未作选择，我们会通过邮件再询问一次。你可随时拒收。未经你明确同意，我们不会录制。" + c.Operator + " 仅在至少有两人参加、所有人身份均已核实且都同意后才开始录制。只剩一人时，录制最多可继续五分钟。在此期间返回无需再次同意。会议室无人或通话结束时立即停止录制。我们在奥地利自有系统上录制和存储音频、视频及共享屏幕内容，并进行转写和 AI 摘要处理。会议平台仍会处理通话内容。仅在另行核实接收者身份后，我们才可能向其提供经人工审核的摘要文本。受保护的个人访问权限从发布起最长七天，撤回同意或更早到期时立即失效。"
		}
	}
	return o
}

// UnambiguousObject rejects repeated or case-aliased fields. The ordinary
// Go decoder accepts both and keeps the last value. That is not sufficient
// evidence of a deliberate choice associated with one booker and one slot.
func UnambiguousObject(raw []byte) bool {
	raw = bytes.TrimSpace(raw)
	d := json.NewDecoder(bytes.NewReader(raw))
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return false
	}
	seen := map[string]bool{}
	for d.More() {
		token, err := d.Token()
		name, ok := token.(string)
		if err != nil || !ok || seen[name] || strings.ToLower(name) != name {
			return false
		}
		seen[name] = true
		var skip json.RawMessage
		if d.Decode(&skip) != nil {
			return false
		}
	}
	_, err := d.Token()
	return err == nil && d.InputOffset() == int64(len(raw))
}

// Choice distinguishes a deliberate no from a missing response. Unsupported
// input leaves ordinary booking available. Never accept proof fields from HTTP.
func (c Config) Choice(raw json.RawMessage) (version, lang string, accepted *bool) {
	if c.Optional() || len(raw) == 0 || !noticeVersion.MatchString(c.Version) || !UnambiguousObject(raw) {
		return "", "", nil
	}
	var choice struct {
		Accepted *bool  `json:"accepted"`
		Version  string `json:"notice_version"`
		Lang     string `json:"lang"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&choice) != nil || choice.Accepted == nil || choice.Version != c.Version || c.Offer(choice.Lang) == nil {
		return "", "", nil
	}
	return choice.Version, choice.Lang, choice.Accepted
}

type bookingConsent struct {
	Email    string `json:"email"`
	At       string `json:"at"`
	Version  string `json:"notice_version"`
	Lang     string `json:"lang"`
	Verified bool   `json:"verified"` // Calnode's public booker address is self-asserted.
	Accepted *bool  `json:"accepted"`
}
