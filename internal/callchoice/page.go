package callchoice

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/calnode/calnode/internal/mailer"
)

const Path = "/recording-choice"

type Text struct{ Title, Intro, Action, Privacy, Yes, No, Stop, Allowed, Denied, Unavailable string }

var copyByLang = map[string]Text{
	"de": {"Dürfen wir das Gespräch aufnehmen?", "Der AI Notetaker nimmt Ton, Video und Bildschirmfreigaben auf. Wir erstellen auf eigenen Servern ein Transkript und eine Zusammenfassung. Nur die ausgewählte Person erhält Zugriff auf das vollständige KI-Transkript der Aufnahme und eine separate KI-Zusammenfassung. Ein Ja kann die Aufnahme des ganzen Gesprächs ermöglichen. Ein Nein verhindert sie für alle. Der Termin findet in jedem Fall statt.", "Auswahl öffnen", "Datenschutz", "Aufnahme erlauben", "Ohne Aufnahme", "Aufnahme stoppen", "Für diesen Termin liegt ein Ja vor. Du kannst der Aufnahme widersprechen.", "Keine Aufnahme für diesen Termin.", "Dieser Link ist nicht verfügbar."},
	"en": {"May we record this meeting?", "The AI notetaker captures audio, video and shared screens. We use our own servers to produce a transcript and summary. Only the selected recipient can access the full AI transcript of the recording and a separate AI summary. One yes can enable recording of the entire meeting. One no blocks it for everyone. The meeting goes ahead either way.", "Review recording options", "Privacy", "Allow recording", "No recording", "Stop recording", "Someone agreed to recording. You can still say no.", "Recording is off for this meeting.", "This link is unavailable."},
	"es": {"¿Podemos grabar la reunión?", "El asistente de IA graba audio, vídeo y pantallas compartidas. Generamos la transcripción y el resumen en nuestros servidores. Solo la persona seleccionada puede acceder a la transcripción íntegra de la grabación y a un resumen de IA por separado. Un sí puede habilitar la grabación de toda la reunión. Un no la impide para todos. La reunión se mantiene en cualquier caso.", "Ver opciones", "Privacidad", "Permitir la grabación", "Sin grabación", "Detener la grabación", "Alguien ha aceptado la grabación. Todavía puedes decir que no.", "No se grabará esta reunión.", "Este enlace no está disponible."},
	"zh": {"可以录制本次会议吗？", "AI 会议助手会录制音频、视频和共享屏幕。我们在自己的服务器上生成文字记录和摘要。仅指定接收人可以查阅录制内容的完整转写文本和单独的 AI 文字摘要。一人同意即可开启整场会议的录制。任何一人拒绝，整场会议都不会录制。无论如何，会议都将照常进行。", "查看选项", "隐私政策", "允许录制", "不录制", "停止录制", "已有人同意录制。你仍然可以拒绝。", "本次会议不录制。", "此链接不可用。"},
}

type UI struct {
	Origin, Name string
	Privacy      map[string]string
	Ledger       Ledger
}

var letter = template.Must(template.New("mail").Parse(`<!doctype html><html lang="{{.Lang}}"><body style="margin:0;background:#fff;color:#172e32;font:16px/1.5 -apple-system,BlinkMacSystemFont,Arial,sans-serif"><div style="max-width:540px;margin:auto;padding:36px 22px"><b style="color:#275e61">{{.Name}}</b><h1 style="font-size:25px;line-height:1.2;margin:26px 0 8px">{{.Title}}</h1><p style="color:#41575b">{{.Date}}</p><p>{{.Intro}}</p><p style="margin:26px 0"><a href="{{.Link}}" style="display:inline-block;background:#236569;color:white;padding:13px 20px;font-weight:600;text-decoration:none;border-radius:12px">{{.Action}}</a></p><a style="color:#245e61;font-size:14px" href="{{.URL}}">{{.Privacy}}</a></div></body></html>`))

func (u UI) Message(r Request) (mailer.Message, error) {
	t, ok := copyByLang[r.Lang]
	if !ok || u.Privacy[r.Lang] == "" || len(r.Token) != 43 {
		return mailer.Message{}, invalid
	}
	link := u.Origin + Path + "#" + r.Token
	date := r.Provider + " · " + time.Unix(r.Start, 0).UTC().Format("2006-01-02 15:04 UTC")
	var buf bytes.Buffer
	err := letter.Execute(&buf, struct {
		Text
		Lang, Name, Date, Link, URL string
	}{t, r.Lang, u.Name, date, link, u.Privacy[r.Lang]})
	if err != nil {
		return mailer.Message{}, err
	}
	return mailer.Message{To: []string{r.To}, Subject: u.Name + " · " + t.Title, Text: strings.Join([]string{t.Title, date, t.Intro, t.Action + "\n" + link, t.Privacy + "\n" + u.Privacy[r.Lang]}, "\n\n"), HTML: buf.String()}, nil
}

var page = template.Must(template.New("page").Parse(`<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>{{.Name}}</title><style nonce="{{.Nonce}}">*{box-sizing:border-box}body{margin:0;background:#f4f7f7;color:#163438;font:17px/1.55 system-ui,sans-serif}main{max-width:550px;margin:9vh auto;padding:clamp(22px,6vw,48px);background:white;border-radius:24px}b,a{color:#245e61}h1{font-size:clamp(25px,6vw,34px);line-height:1.16}button{border:1px solid #226467;border-radius:12px;background:white;color:#1b5256;padding:14px;font:inherit;font-weight:600;cursor:pointer;width:100%;margin-bottom:10px}#yes{background:#226467;color:white}button:disabled{opacity:.55}a{font-size:14px}</style>
<main><b>{{.Name}}</b><h1 id="title"></h1><p id="date"></p><p role="status" id="status">…</p><button id="yes" hidden></button><button id="no" hidden></button><a id="privacy" hidden></a></main>
<script nonce="{{.Nonce}}">
const words={{.Words}}, links={{.Links}}, token=location.hash.slice(1), el=id=>document.getElementById(id);
let copy=words.en;
async function decide(action){
 el("yes").disabled=el("no").disabled=true;
 try{
 if(!/^[A-Za-z0-9_-]{43}$/.test(token))throw Error();
 const res=await fetch(location.pathname,{method:"POST",cache:"no-store",credentials:"omit",redirect:"error",headers:{"Content-Type":"text/plain"},body:action+" "+token});
 if(!res.ok)throw Error();
 const data=await res.json();copy=words[data.lang];document.documentElement.lang=data.lang;
 el("title").textContent=copy.Title;
 el("date").textContent=new Date(data.start*1000).toLocaleString(data.lang,{dateStyle:"full",timeStyle:"short"});
 el("status").textContent=({pending:copy.Intro,yes:copy.Allowed,no:copy.Denied})[data.status]||copy.Unavailable;
 el("yes").hidden=data.status!=="pending"; el("yes").textContent=copy.Yes;
 el("no").hidden=!["pending","yes","expired"].includes(data.status);el("no").textContent=data.status==="yes"?copy.Stop:copy.No;
 el("privacy").hidden=false;el("privacy").textContent=copy.Privacy;el("privacy").href=links[data.lang];
 }catch{el("status").textContent=copy.Unavailable;el("yes").hidden=true;}
 finally{el("yes").disabled=el("no").disabled=false}
}
el("yes").onclick=()=>decide("yes");el("no").onclick=()=>decide("no");decide("view")
</script></html>`))

func (u UI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	if r.URL.Path != Path || r.URL.RawQuery != "" || "https://"+r.Host != u.Origin {
		w.WriteHeader(404)
		return
	}
	if r.Method == "GET" {
		var bytes [18]byte
		rand.Read(bytes[:])
		nonce := base64.RawStdEncoding.EncodeToString(bytes[:])
		w.Header().Set("Content-Security-Policy", fmt.Sprintf("default-src 'none'; script-src 'nonce-%s'; style-src 'nonce-%s'; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'", nonce, nonce))
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = page.Execute(w, struct {
			Name, Nonce string
			Words       map[string]Text
			Links       map[string]string
		}{u.Name, nonce, copyByLang, u.Privacy})
		return
	}
	if r.Method != "POST" || r.Header.Get("Origin") != u.Origin || r.Header.Get("Content-Type") != "text/plain" {
		w.WriteHeader(403)
		return
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64))
	if err != nil {
		w.WriteHeader(400)
		return
	}
	action, token, _ := strings.Cut(string(b), " ")
	result, err := u.Ledger.Respond(r.Context(), token, action, time.Now())
	if err != nil {
		w.WriteHeader(404)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}
