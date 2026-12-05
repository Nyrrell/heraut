// Package htmlpage renders the few pages the server writes itself, before
// or outside the web client: the login flow's pages and "page not found".
// They look like the web client (its colours, its logo), in the browser's
// language and the system's theme, with no file to load.
package htmlpage

import (
	"html/template"
	"net/http"

	"github.com/nyrrell/heraut/internal/lang"
)

// Page is one of these pages.
type Page struct {
	Lang           lang.Lang
	Title, Message string
	// Post: a confirmation button that posts Value as Name to Action (the
	// rescue link: a GET must not consume it).
	Action, Name, Value, Button string
	// Link: a button to another page.
	Link, LinkText string

	status int
}

// Error is true for a page that reports a failure: its title gets the
// error icon.
func (p Page) Error() bool { return p.status >= 400 }

// NotFound is true for the 404 page: its title shows the code.
func (p Page) NotFound() bool { return p.status == http.StatusNotFound }

var tmpl = template.Must(template.New("page").Parse(`<!doctype html>
<html lang="{{.Lang}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="dark light">
<title>{{.Title}} - Héraut</title>
<style>
:root{color-scheme:dark light;--bg:#0f1522;--card:#151d2d;--border:#1f2a3d;--text:#e1e6ee;--strong:#e1e6ee;--muted:#8a94a8;--accent:#e6ebf2;--on-accent:#0f1522;--logo:#00a488;--danger:#ff9aa0}
@media (prefers-color-scheme:light){:root{--bg:#f6f8fb;--card:#fff;--border:#d9e0ea;--text:#172033;--strong:#172033;--muted:#5a6478;--accent:#1b2a44;--on-accent:#fff;--logo:#00876f;--danger:#b42a35}}
*{box-sizing:border-box}
body{margin:0;min-height:100vh;display:grid;place-items:center;padding:24px 16px;background:var(--bg);color:var(--text);font:15px/1.5 system-ui,-apple-system,"Segoe UI",Roboto,sans-serif}
main{width:100%;max-width:26rem;padding:32px;border:1px solid var(--border);border-radius:16px;background:var(--card)}
.brand{display:flex;align-items:center;gap:8px;margin-bottom:24px;color:var(--strong);font-weight:700;font-size:17px}
h1{display:flex;align-items:center;gap:10px;margin:0 0 8px;color:var(--strong);font-size:22px;line-height:1.3}
h1 svg{flex:none;color:var(--danger)}
p{margin:0;color:var(--muted);text-wrap:pretty}
form,.actions{margin:24px 0 0}
button,a.button{display:inline-flex;align-items:center;height:40px;padding:0 18px;border:0;border-radius:8px;background:var(--accent);color:var(--on-accent);font:inherit;font-weight:600;text-decoration:none;cursor:pointer}
button:focus-visible,a.button:focus-visible{outline:2px solid var(--accent);outline-offset:2px}
</style></head>
<body><main>
<div class="brand"><svg width="26" height="26" viewBox="0 0 64 64" aria-hidden="true"><path fill="var(--logo)" fill-rule="evenodd" d="M16 12H48V52L40 45 32 52 24 45 16 52ZM23.75 20.75H28.25V29.75H35.75V20.75H40.25V43.25H35.75V34.25H28.25V43.25H23.75Z"/></svg>Héraut</div>
<h1>{{if .Error}}<svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM15 9l-6 6M9 9l6 6"/></svg>{{end}}<span>{{if .NotFound}}404 {{end}}{{.Title}}</span></h1>
<p>{{.Message}}</p>
{{if .Action}}<form method="post" action="{{.Action}}"><input type="hidden" name="{{.Name}}" value="{{.Value}}"><button type="submit">{{.Button}}</button></form>{{end}}
{{if .Link}}<div class="actions"><a class="button" href="{{.Link}}">{{.LinkText}}</a></div>{{end}}
</main></body></html>`))

// Write sends p with status, in the request's language.
func Write(w http.ResponseWriter, r *http.Request, status int, p Page) {
	p.Lang = lang.FromRequest(r)
	p.status = status
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
	// same-origin, not no-referrer: with no-referrer, browsers send
	// "Origin: null" on form posts and the origin check refuses them.
	h.Set("Referrer-Policy", "same-origin")
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_ = tmpl.Execute(w, p)
	}
}

// NotFound is the page of an address that leads nowhere.
func NotFound(w http.ResponseWriter, r *http.Request) {
	l := lang.FromRequest(r)
	Write(w, r, http.StatusNotFound, Page{
		Title: l.Pick("Page not found", "Page introuvable"),
		Message: l.Pick("This address leads nowhere in Héraut. The link may be old or mistyped.",
			"Cette adresse ne mène nulle part dans Héraut. Le lien est peut-être ancien ou mal recopié."),
		Link: "/", LinkText: l.Pick("Go to the home page", "Aller à l'accueil"),
	})
}
