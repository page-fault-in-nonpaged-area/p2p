package api

import (
	"regexp"
	"slices"
	"strings"
)

var varies = regexp.MustCompile(`(app|lock|policy)_\w+|App \S+|(data|publish) pass|the key [^.]+|[0-9][0-9,-]*`)

func (o *Operation) Says(state string, others []string, message string) bool {
	for _, known := range append(o.messages[state], others...) {
		if fitsText(firstSentence(known), firstSentence(message)) {
			return true
		}
	}
	return false
}

func (o *Operation) EndsLikeAnExample(state, sentence, message string) bool {
	return slices.ContainsFunc(o.messages[state], func(known string) bool {
		return strings.HasSuffix(known, sentence) == strings.HasSuffix(message, sentence)
	})
}

func firstSentence(text string) string {
	sentence, _, _ := strings.Cut(text, ". ")
	return strings.TrimSuffix(sentence, ".")
}

func fitsText(example, text string) bool {
	var form strings.Builder
	end := 0
	for _, place := range varies.FindAllStringIndex(example, -1) {
		form.WriteString(regexp.QuoteMeta(example[end:place[0]]) + ".+")
		end = place[1]
	}
	form.WriteString(regexp.QuoteMeta(example[end:]))
	return regexp.MustCompile("^" + form.String() + "$").MatchString(text)
}
