package ingest

import "fmt"

// French versions of the error messages, for the preview (Réglages →
// Aperçu): the API itself answers in English. Keys are the English
// format strings (or the message, when it has no arguments); the values
// take the same arguments in the same order. A message missing here is
// shown in English.
var french = map[string]string{
	// Fields.
	"is required":                                         "est obligatoire",
	"is required, %d characters at most":                  "est obligatoire, %d caractères au plus",
	"is empty":                                            "est vide",
	"is %d characters long, the limit is %d":              "fait %d caractères, la limite est %d",
	"is longer than %d bytes":                             "dépasse %d octets",
	"URL is longer than %d bytes":                         "l'URL dépasse %d octets",
	"must be an absolute http or https URL":               "doit être une URL absolue en http ou https",
	"must be silent, normal or urgent":                    "doit valoir silent, normal ou urgent",
	"must be success, info, warning, error, auto or none": "doit valoir success, info, warning, error, auto ou none",
	"must be title, author, bold, field:NAME or content":  "doit valoir title, author, bold, field:NOM ou content",
	avatarRule: "doit être l'URL http(s) d'une image, un emoji, 1 ou 2 lettres ou un nom d'icône (mdi-…, si-…, sh-…)",
	"the message is empty: give a title, a content or an embed":  "le message est vide : donne un titre, un contenu ou un embed",
	"color %q must be #RRGGBB":                                   "la couleur %q doit être au format #RRGGBB",
	"color must be an integer from 0 to 16777215 or \"#RRGGBB\"": "la couleur doit être un entier de 0 à 16777215 ou \"#RRGGBB\"",

	// Embeds.
	"has %d embeds, the limit is %d":                                       "contient %d embeds, la limite est %d",
	"contain %d characters in total, the limit is %d":                      "contiennent %d caractères en tout, la limite est %d",
	"has %d fields, the limit is %d":                                       "contient %d champs, la limite est %d",
	"must be an ISO 8601 date with a time zone, e.g. 2026-11-21T03:02:00Z": "doit être une date ISO 8601 avec fuseau horaire, par exemple 2026-11-21T03:02:00Z",

	// Buttons.
	"has %d buttons, the limit is %d":                                "contient %d boutons, la limite est %d",
	"a view action only opens its url: no method, headers or body":   "une action view ouvre seulement son url : ni method, ni headers, ni body",
	"must not hold credentials (use headers)":                        "ne doit pas contenir d'identifiants (utilise headers)",
	"http actions are disabled on this server (HERAUT_ACTION_HOSTS)": "les actions http sont désactivées sur ce serveur (HERAUT_ACTION_HOSTS)",
	"host %s is not in HERAUT_ACTION_HOSTS":                          "l'hôte %s n'est pas dans HERAUT_ACTION_HOSTS",
	"must be GET, POST, PUT, PATCH or DELETE":                        "doit valoir GET, POST, PUT, PATCH ou DELETE",
	"%d headers at most":                                             "%d en-têtes au plus",
	"bad header name %q":                                             "nom d'en-tête invalide : %q",
	"bad value for header %q":                                        "valeur invalide pour l'en-tête %q",
	"must be http or view":                                           "doit valoir http ou view",

	// The request, the token and the channel.
	"the body is not valid JSON: %s":                    "ce n'est pas du JSON valide : %s",
	"the body is larger than %d KiB":                    "le message dépasse %d Kio",
	"expected %s, got %s":                               "type attendu : %s, reçu : %s",
	"unknown token":                                     "token inconnu",
	"this token was revoked":                            "ce token a été révoqué",
	"this is a %s token: it cannot be used on this API": "c'est un token %s : il ne sert pas pour cette API",
	"Gotify tokens are no longer accepted: regenerate this one as a heraut token": "les tokens Gotify ne sont plus acceptés : régénère celui-ci en token Héraut",
	"no channel %q":                                    "aucun salon %q",
	"this token may not post to %q":                    "ce token ne peut pas envoyer dans %q",
	"no token in the request":                          "aucun token dans la requête",
	"file uploads are not supported: send a JSON body": "l'envoi de fichiers n'est pas pris en charge : envoie du JSON",
	"format must be native or discord":                 "format doit valoir native ou discord",
	"token must be a token id":                         "token doit être l'identifiant d'un token",
	"internal error":                                   "erreur interne",
}

// french returns e's message in French, or "" when it has no translation.
func (e *apiError) french() string {
	key := e.format
	if key == "" {
		key = e.message
	}
	f, ok := french[key]
	if !ok {
		return ""
	}
	return fmt.Sprintf(f, e.args...)
}
