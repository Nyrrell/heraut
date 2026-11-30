// Package lang picks the language of the texts heraut writes itself: the
// server's (HERAUT_LANGUAGE) for what it stores, the browser's for the
// pages it serves. English is the default; French is the other one.
package lang

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

// Lang is a language heraut speaks.
type Lang string

const (
	EN Lang = "en"
	FR Lang = "fr"
)

// Parse reads HERAUT_LANGUAGE: "en" (or empty) or "fr".
func Parse(s string) (Lang, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "en":
		return EN, nil
	case "fr":
		return FR, nil
	}
	return "", fmt.Errorf("%q: must be en or fr", s)
}

// FromRequest picks the language of a page from the browser's
// Accept-Language: the first of its languages heraut has, English
// otherwise.
func FromRequest(r *http.Request) Lang {
	return FromAccept(r.Header.Get("Accept-Language"))
}

// FromAccept reads an Accept-Language header ("fr-FR,fr;q=0.9,en;q=0.8").
func FromAccept(header string) Lang {
	type tag struct {
		base string
		q    float64
	}
	var tags []tag
	for part := range strings.SplitSeq(header, ",") {
		name, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		q := 1.0
		if v, ok := strings.CutPrefix(strings.TrimSpace(params), "q="); ok {
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				q = f
			}
		}
		base, _, _ := strings.Cut(strings.ToLower(name), "-")
		if q > 0 {
			tags = append(tags, tag{base, q})
		}
	}
	sort.SliceStable(tags, func(i, j int) bool { return tags[i].q > tags[j].q })
	for _, t := range tags {
		switch t.base {
		case "fr":
			return FR
		case "en":
			return EN
		}
	}
	return EN
}

// Pick returns en or fr by the language.
func (l Lang) Pick(en, fr string) string {
	if l == FR {
		return fr
	}
	return en
}
