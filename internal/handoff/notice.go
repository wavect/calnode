package handoff

// Keep operator-specific notices out of the public translation dictionary,
// which is embedded even on pages where the handoff is disabled.
type Notice struct {
	Text, Label, URL string
}

func (c Config) Notice(lang string) *Notice {
	if c.Optional() && (&Offer{Version: c.Version}).Checkbox() {
		return c.meetingNotice(lang)
	}
	if lang == "es" && c.PrivacyES != "" {
		return &Notice{Text: "Reservar no equivale a consentir. Para grabar con " + c.ToolName + ", todas las personas presentes deben aceptar de forma individual y voluntaria antes de empezar. La misma reunión está disponible sin grabación. Puedes retirar tu consentimiento en cualquier momento.", Label: "Privacidad y retirada del consentimiento", URL: c.PrivacyES}
	}
	if lang == "zh" && c.PrivacyZH != "" {
		return &Notice{Text: "预约不代表同意录制。使用 " + c.ToolName + " 录制前，所有在场人员均须分别自愿同意。你可以选择相同的会议而不录制，也可随时撤回同意。", Label: "隐私和撤回同意", URL: c.PrivacyZH}
	}
	if lang == "de" {
		return &Notice{
			Text:  "Die Buchung allein ist keine Einwilligung. Eine Aufzeichnung mit " + c.ToolName + " ist bei Videoanrufen erst zulässig, wenn alle Anwesenden einzeln und freiwillig zugestimmt haben. Das gleiche Gespräch ist ohne Aufzeichnung möglich. Ein Widerruf ist jederzeit möglich.",
			Label: "Datenschutz und Widerruf",
			URL:   c.PrivacyDE,
		}
	}
	return &Notice{
		Text:  "Booking alone does not give consent. Recording video calls with " + c.ToolName + " requires a separate, voluntary opt-in from everyone present before recording starts. The same call is available without recording. You can withdraw at any time.",
		Label: "Privacy and withdrawal",
		URL:   c.PrivacyEN,
	}
}

func (n *Notice) String() string { return n.Text + " " + n.Label + " " + n.URL }
