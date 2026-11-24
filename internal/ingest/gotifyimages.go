package ingest

import (
	"regexp"
	"strings"
)

// Markdown images, alone or as the text of a link: [![alt](img)](link).
var (
	mdLinkedImage = regexp.MustCompile(`\[\s*!\[[^\]]*\]\(\s*<?(https?://[^\s)>]+)>?(?:\s+"[^"]*")?\s*\)\s*\]\([^)]*\)`)
	mdImage       = regexp.MustCompile(`!\[[^\]]*\]\(\s*<?(https?://[^\s)>]+)>?(?:\s+"[^"]*")?\s*\)`)
	blankLines    = regexp.MustCompile(`\n[ \t]*\n(?:[ \t]*\n)+`)
)

// GotifyImages gathers the images of a Gotify message: those written in
// its Markdown content (Gotify clients show them inline) and
// bigImageUrl. heraut, like Discord, shows images as embeds and not in the
// text, so they are taken out of the content. It returns the content
// without them and the image URLs, in order, without duplicates, at most
// maxEmbeds.
func GotifyImages(content string, markdown bool, bigImageURL string) (string, []string) {
	var urls []string
	seen := map[string]bool{}
	add := func(u string) {
		if u != "" && !seen[u] && len(urls) < maxEmbeds {
			seen[u] = true
			urls = append(urls, u)
		}
	}
	if markdown {
		take := func(re *regexp.Regexp) {
			content = re.ReplaceAllStringFunc(content, func(match string) string {
				add(re.FindStringSubmatch(match)[1])
				return ""
			})
		}
		take(mdLinkedImage)
		take(mdImage)
		if len(urls) > 0 {
			content = strings.TrimSpace(blankLines.ReplaceAllString(content, "\n\n"))
		}
	}
	if bigImageURL != "" && checkURL("bigImageUrl", bigImageURL) == nil {
		add(bigImageURL)
	}
	return content, urls
}
