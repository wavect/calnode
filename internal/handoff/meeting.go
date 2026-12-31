package handoff

import "strings"

// Checkbox identifies the meeting-scoped policy. Never reuse a previous
// version's answer or treat a booking choice as consent by other attendees.
func (o *Offer) Checkbox() bool { return strings.HasSuffix(o.Version, "-v4") }

// Only the short label and link appear in the form. Sign the explanatory
// terms too, so a change invalidates both open forms and stored evidence.
func (c Config) meetingOffer(o *Offer) *Offer {
	switch o.Lang {
	case "de":
		o.Label = "Auf " + c.Operator + "-Servern für Transkript und KI-Zusammenfassung aufzeichnen"
		o.PrivacyLabel, o.PrivacyURL = "Datenschutz", c.PrivacyDE
		o.YesLabel, o.NoLabel = "Mit Aufnahme", "Ohne Aufnahme"
		o.Details = "Dein Ja gilt freiwillig für dieses Gespräch, auch nach einer Verschiebung. Ohne Ja keine Aufnahme. Bei Nein oder leerem Feld können wir einmal per E-Mail nachfragen. Du kannst jederzeit widersprechen oder widerrufen. Der Termin bleibt gleich. " + c.Operator + " informiert alle vor der Aufnahme. Auch spätere Gäste können aufgenommen werden. Dein Ja ist keine Einwilligung anderer. Die Aufnahme beginnt ab zwei Personen, läuft bei nur einer Person höchstens fünf Minuten weiter und endet sofort bei Widerspruch, leerem Raum oder Gesprächsende. Bei Rückkehr ist kein neues Ja nötig. Ton, Video und geteilte Bildschirme werden auf eigenen Systemen in Österreich aufgezeichnet, gespeichert, transkribiert und mit KI zusammengefasst. Die Videoplattform verarbeitet das Gespräch weiterhin. Nur die ausgewählte Person erhält Zugriff auf das vollständige KI-Transkript der Aufnahme und eine separate KI-Zusammenfassung. Der persönliche Zugang endet spätestens sieben Tage nach Freigabe, bei Widerruf oder Fristablauf früher."
	case "en":
		o.Label = "Record for a transcript and AI summary on " + c.Operator + " servers"
		o.PrivacyLabel, o.PrivacyURL = "Privacy", c.PrivacyEN
		o.YesLabel, o.NoLabel = "Record", "Do not record"
		o.Details = "Your optional choice covers this meeting even if rescheduled. No recording without your Yes. If you say No or leave this blank, we may ask once by email. You can object or withdraw at any time. Your appointment stays the same. " + c.Operator + " informs everyone before recording. Late arrivals may also be recorded. Your choice is not consent on behalf of others. Recording starts with at least two people, continues for up to five minutes with one and stops immediately on objection, when the room empties or the call ends. No repeat approval on return. We record and store audio, video and shared screens, transcribe and prepare AI summaries on our own systems in Austria. The meeting platform still processes the call. Only the selected recipient can access the full AI transcript of the recording and a separate AI summary. Personal access ends within seven days of release or sooner upon withdrawal or expiry."
	case "es":
		o.Label = "Grabar para obtener la transcripción y el resumen de IA en servidores de " + c.Operator
		o.PrivacyLabel, o.PrivacyURL = "Privacidad", c.PrivacyES
		o.YesLabel, o.NoLabel = "Con grabación", "Sin grabación"
		o.Details = "Tu elección es voluntaria y sigue siendo válida si se cambia la hora de esta reunión. Sin tu sí no grabamos. Si eliges No o lo dejas en blanco, podemos preguntar una vez por correo. Puedes oponerte o retirar tu permiso en cualquier momento. La cita es la misma. " + c.Operator + " avisa a todos antes de grabar. Quienes lleguen después también pueden aparecer en la grabación. Tu decisión no implica el consentimiento de otros. La grabación empieza con al menos dos personas y puede continuar hasta cinco minutos si queda una. Se detiene de inmediato si alguien se opone, la sala queda vacía o termina la reunión. Al volver no hay que aceptar otra vez. Grabamos y almacenamos audio, vídeo y pantallas compartidas, transcribimos y resumimos con IA en sistemas propios en Austria. La plataforma sigue procesando la llamada. Solo la persona seleccionada puede acceder a la transcripción íntegra de la grabación y a un resumen de IA por separado. El acceso personal dura hasta siete días desde su concesión y termina antes si se retira el permiso o vence el plazo."
	case "zh":
		o.Label = "在 " + c.Operator + " 服务器上录制会议并生成转写文本和 AI 摘要"
		o.PrivacyLabel, o.PrivacyURL = "隐私政策", c.PrivacyZH
		o.YesLabel, o.NoLabel = "录制", "不录制"
		o.Details = "是否同意完全自愿，不影响预约，同一预约改期后仍有效。未经你同意不会录制。如选择否或留空，我们可能通过邮件再询问一次。你可随时反对或撤回。" + c.Operator + " 会在录制前通知所有人。稍后加入的人也可能被录制。你的决定不代表他人同意。至少两人在场才开始录制，只剩一人时最多继续五分钟。有人反对、会议室无人或通话结束时立即停止。返回时无需再次同意。我们在奥地利自有系统上录制和存储音频、视频和共享屏幕内容，并进行转写和 AI 摘要处理。会议平台仍会处理通话内容。仅指定接收人可以查阅录制内容的完整转写文本和单独的 AI 文字摘要。个人访问权限从发布起最长七天，撤回或更早到期时立即失效。"
	default:
		return nil
	}
	return o
}

// Informational only, including in forwarded calendar invitations. Never
// disclose the choice or solicit a second approval.
func (c Config) meetingNotice(lang string) *Notice {
	switch lang {
	case "de":
		return &Notice{Text: c.ToolName + " kann dieses Gespräch mit Ton, Video und geteilten Bildschirmen aufzeichnen, auch wenn du später dazukommst. Wir informieren dich vorher. Du kannst jederzeit widersprechen. Dann stoppen wir die Aufnahme.", Label: "Details & Datenschutz", URL: c.PrivacyDE}
	case "es":
		if c.PrivacyES != "" {
			return &Notice{Text: c.ToolName + " puede grabar audio, vídeo y pantallas compartidas, aunque te incorpores más tarde. Te avisaremos antes. Si te opones en cualquier momento, detendremos la grabación.", Label: "Detalles y privacidad", URL: c.PrivacyES}
		}
	case "zh":
		if c.PrivacyZH != "" {
			return &Notice{Text: c.ToolName + " 可能录制音频、视频和共享屏幕，包括稍后加入的人员。我们会提前通知你。你可随时反对，录制将立即停止。", Label: "详情与隐私", URL: c.PrivacyZH}
		}
	}
	return &Notice{Text: c.ToolName + " may record audio, video and shared screens, even if you join later. We will notify you first. You can object at any time and we will stop recording.", Label: "Details & privacy", URL: c.PrivacyEN}
}
