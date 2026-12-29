package handoff

import (
	"bytes"
	"encoding/json"
)

// Offer is presented only for an explicitly configured local processing flow.
type Offer struct {
	Version      string `json:"notice_version"`
	Lang         string `json:"lang"`
	Label        string `json:"label"`
	Details      string `json:"details"`
	PrivacyURL   string `json:"privacy_url"`
	PrivacyLabel string `json:"privacy_label"`
}

func (c Config) Offer(lang string) *Offer {
	if c.Version == "" {
		return nil
	}
	o := &Offer{Version: c.Version, Lang: lang}
	switch lang {
	case "de":
		o.Label = "Ja, ich möchte, dass " + c.Operator + " unser Gespräch aufzeichnet und protokolliert. So können wir beim nächsten Termin direkt an unsere Entscheidungen anknüpfen."
		o.Details = "Freiwillig, nur für dich und jederzeit widerrufbar. Gleicher Termin auch ohne Aufnahme. Erst wenn alle Anwesenden zustimmen, erfassen wir Ton, Video und geteilte Bildschirme. Aufnahme, Speicherung, Transkription und mögliche KI-Notizen erfolgen auf unseren eigenen Systemen, ohne zusätzlichen externen Aufnahme- oder KI-Dienst. Die Videoplattform verarbeitet den Anruf weiterhin."
		o.PrivacyLabel = "Zwecke, Fristen, Zugriff und Widerruf"
		o.PrivacyURL = c.PrivacyDE
	case "es":
		o.Label = "Sí, quiero que " + c.Operator + " grabe y documente nuestra conversación. Así podremos retomar nuestras decisiones en la próxima reunión."
		o.Details = "Es voluntario, solo decides por ti y puedes retirar tu consentimiento en cualquier momento. La cita es la misma sin grabación. Solo captamos audio, vídeo y pantallas compartidas cuando todos los presentes aceptan. La grabación, el almacenamiento, la transcripción y las posibles notas con IA se realizan en nuestros propios sistemas, sin proveedores adicionales de grabación o IA. La plataforma de videollamadas sigue tratando la llamada."
		o.PrivacyLabel = "Fines, plazos, acceso y retirada"
		o.PrivacyURL = c.PrivacyES
	case "zh":
		o.Label = "我同意 " + c.Operator + " 录制本次会议并整理纪要，以便下次会议直接接着已作出的决定继续讨论。"
		o.Details = "此项自愿，仅代表你本人。不录制也可照常参会，你可随时撤回同意。只有在所有在场人员都同意后才开始录制。我们在自己的系统上录制和保存音频、视频和共享屏幕内容，进行转写，也可能使用本地 AI 生成纪要。我们不另用外部录制或 AI 服务。视频会议平台仍会处理通话内容。"
		o.PrivacyLabel = "用途、保存期限、访问权限和撤回同意"
		o.PrivacyURL = c.PrivacyZH
	case "en":
		o.Label = "Yes, I’d like " + c.Operator + " to record and document our call so we can pick up from our decisions next time."
		o.Details = "Optional and personal. You can withdraw at any time or have the same call without recording. We capture audio, video and shared screens only after everyone present agrees. Recording, storage, transcription and optional AI notes use our own systems without an additional external recording or AI provider. The meeting platform still processes the call."
		o.PrivacyLabel = "Purposes, retention, access and withdrawal"
		o.PrivacyURL = c.PrivacyEN
	default:
		return nil
	}
	return o
}

// Choice is never an identity assertion. Bad or stale optional input must not
// block an appointment or give permission. Never accept proof fields from HTTP.
func (c Config) Choice(raw json.RawMessage) (version, lang string) {
	if len(raw) == 0 || c.Version == "" {
		return "", ""
	}
	var choice struct {
		Accepted bool   `json:"accepted"`
		Version  string `json:"notice_version"`
		Lang     string `json:"lang"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&choice) != nil || !choice.Accepted || choice.Version != c.Version || c.Offer(choice.Lang) == nil {
		return "", ""
	}
	return choice.Version, choice.Lang
}

type bookingConsent struct {
	Email    string `json:"email"`
	At       string `json:"at"`
	Version  string `json:"notice_version"`
	Lang     string `json:"lang"`
	Verified bool   `json:"verified"` // Calnode's public booker address is self-asserted.
}
