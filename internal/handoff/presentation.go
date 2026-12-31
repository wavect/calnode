package handoff

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"strings"
	"time"
)

// A presentation token binds a client response to one recent server-issued
// offer. It authenticates neither a human viewer nor an email address.
// The single publisher keeps its signing key in memory. A restart expires
// outstanding offers without affecting existing bookings or idempotent retries.
var presentationKey = []byte(rand.Text())

func (c Config) Optional() bool {
	return (strings.HasSuffix(c.Version, "-v3") || strings.HasSuffix(c.Version, "-v4")) && noticeVersion.MatchString(c.Version)
}

func (c Config) Present(eventID, lang string) *Offer {
	offer := c.Offer(lang)
	if offer != nil && c.Optional() {
		prefix := make([]byte, 24)
		binary.BigEndian.PutUint64(prefix, uint64(time.Now().Unix()))
		rand.Read(prefix[8:])
		offer.PresentationToken = signedOffer(eventID, offer, prefix)
	}
	return offer
}

// OfferHash binds stored answers to the exact notice, including privacy link.
// Presentation tokens are intentionally absent so retries and restarts are stable.
func (c Config) OfferHash(lang string) []byte {
	if !c.Optional() {
		return nil
	}
	offer := c.Offer(lang)
	if offer == nil {
		return nil
	}
	return hashOffer(offer)
}

// Keep the original offer hash for older bookings. Consumers must use
// that stored hash to distinguish human review from automated delivery.
// Never accept a historical presentation token on a new booking.
func (c Config) MatchesStoredOffer(lang string, stored []byte) bool {
	if len(stored) != sha256.Size || !c.Optional() {
		return false
	}
	o := c.Offer(lang)
	if o == nil {
		return false
	}
	if hmac.Equal(stored, hashOffer(o)) {
		return true
	}
	if !o.Checkbox() {
		return false
	}
	if !restoreSummaryOnly(o) {
		return false
	}
	if hmac.Equal(stored, hashOffer(o)) {
		return true
	}
	if !restoreReviewedTerms(o) {
		return false
	}
	if hmac.Equal(stored, hashOffer(o)) {
		return true
	}
	switch lang {
	case "de":
		o.Label, o.PrivacyLabel = "Gespräch für eine kostenlose KI-Zusammenfassung aufzeichnen", "Details & Datenschutz"
	case "en":
		o.Label, o.PrivacyLabel = "Record this meeting for a free AI summary", "Details & privacy"
	case "es":
		o.Label, o.PrivacyLabel = "Grabar la reunión para obtener un resumen gratuito con IA", "Detalles y privacidad"
	case "zh":
		o.Label, o.PrivacyLabel = "录制本次会议以生成免费 AI 摘要", "详情与隐私"
	default:
		return false
	}
	return hmac.Equal(stored, hashOffer(o))
}

func hashOffer(offer *Offer) []byte {
	data, err := json.Marshal(offer)
	if err != nil {
		return nil
	}
	sum := sha256.Sum256(data)
	return sum[:]
}

func signedOffer(eventID string, o *Offer, prefix []byte) string {
	h := hmac.New(sha256.New, presentationKey)
	h.Write(prefix)
	// Encode the whole localized offer before adding the token.
	_ = json.NewEncoder(h).Encode([]any{eventID, o})
	return base64.RawURLEncoding.EncodeToString(h.Sum(prefix))
}

func (c Config) PresentedChoice(eventID string, raw json.RawMessage) (string, string, *bool, []byte) {
	if !c.Optional() {
		version, lang, answer := c.Choice(raw)
		return version, lang, answer, nil
	}
	if !UnambiguousObject(raw) {
		return "", "", nil, nil
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || len(fields) != 4 {
		return "", "", nil, nil
	}
	var version, lang, token string
	if json.Unmarshal(fields["notice_version"], &version) != nil || version != c.Version ||
		json.Unmarshal(fields["lang"], &lang) != nil || json.Unmarshal(fields["presentation_token"], &token) != nil || len(token) != 75 {
		return "", "", nil, nil
	}
	var answer *bool
	if json.Unmarshal(fields["accepted"], &answer) != nil {
		return "", "", nil, nil
	}
	offer := c.Offer(lang)
	data, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil || len(data) != 56 || offer == nil || !hmac.Equal([]byte(token), []byte(signedOffer(eventID, offer, data[:24]))) {
		return "", "", nil, nil
	}
	issued := int64(binary.BigEndian.Uint64(data))
	now := time.Now().Unix()
	if issued > now || now-issued >= 3600 {
		return "", "", nil, nil
	}
	digest := sha256.Sum256(data)
	return version, lang, answer, digest[:]
}

// Both historical v4 captions used the same review clause.
func restoreReviewedTerms(o *Offer) bool {
	var current, prior string
	switch o.Lang {
	case "de":
		current, prior = "Nur die ausgewählte Person erhält Zugriff auf die KI-Zusammenfassung.", "Nur manuell geprüfter Text kann nach gesonderter Empfängerprüfung freigegeben werden."
	case "en":
		current, prior = "Only the selected recipient can access the AI summary.", "Only manually reviewed summary text may be released after a separate recipient check."
	case "es":
		current, prior = "Solo la persona seleccionada puede acceder al resumen de IA.", "Solo podemos compartir el texto revisado por una persona tras verificar al destinatario por separado."
	case "zh":
		current, prior = "仅指定接收人可以查阅 AI 文字摘要。", "仅在单独核实接收者身份后，我们才可能向其提供经人工审核的摘要文本。"
	default:
		return false
	}
	if strings.Count(o.Details, current) != 1 {
		return false
	}
	o.Details = strings.Replace(o.Details, current, prior, 1)
	return true
}

// Match prior bookings without upgrading a summary-only release to a transcript.
func restoreSummaryOnly(o *Offer) bool {
	var current, prior, label, oldLabel string
	switch o.Lang {
	case "de":
		current, prior = "Nur die ausgewählte Person erhält Zugriff auf das vollständige KI-Transkript der Aufnahme und eine separate KI-Zusammenfassung.", "Nur die ausgewählte Person erhält Zugriff auf die KI-Zusammenfassung."
		label, oldLabel = "-Servern für Transkript und KI-Zusammenfassung aufzeichnen", "-Servern aufzeichnen und per KI zusammenfassen"
	case "en":
		current, prior = "Only the selected recipient can access the full AI transcript of the recording and a separate AI summary.", "Only the selected recipient can access the AI summary."
		label, oldLabel = "Record for a transcript and AI summary on ", "Record and summarize with AI on "
	case "es":
		current, prior = "Solo la persona seleccionada puede acceder a la transcripción íntegra de la grabación y a un resumen de IA por separado.", "Solo la persona seleccionada puede acceder al resumen de IA."
		label, oldLabel = "Grabar para obtener la transcripción y el resumen de IA en servidores de ", "Grabar y resumir con IA en servidores de "
	case "zh":
		current, prior = "仅指定接收人可以查阅录制内容的完整转写文本和单独的 AI 文字摘要。", "仅指定接收人可以查阅 AI 文字摘要。"
		label, oldLabel = " 服务器上录制会议并生成转写文本和 AI 摘要", " 服务器上录制会议并生成 AI 摘要"

	default:
		return false
	}
	if strings.Count(o.Details, current) != 1 || strings.Count(o.Label, label) != 1 {
		return false
	}
	o.Details = strings.Replace(o.Details, current, prior, 1)
	o.Label = strings.Replace(o.Label, label, oldLabel, 1)
	return true
}
