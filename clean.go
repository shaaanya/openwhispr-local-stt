package main

import (
	"regexp"
	"strings"
)

var (
	fillers  = regexp.MustCompile(`(?i)\b(?:um+|uh+|erm?|hmm+)\b[,.]?\s*`)
	spaces   = regexp.MustCompile(`\s+`)
	beforePu = regexp.MustCompile(`\s+([,.!?;:])`)
	loneI    = regexp.MustCompile(`\bi\b([^'\-]|$)`)
	sentence = regexp.MustCompile(`(^|[.!?]\s+)([a-z])`)
	wrapper  = regexp.MustCompile(`(?is)<transcript>(.*?)</transcript>`)
)

// clean drops fillers and stutters, tidies spacing, capitalises sentences. No LLM.
// ponytail: regex only, add an LLM if rewrites matter.
func clean(s string) string {
	// App sends "<transcript>text</transcript> Output only the cleaned transcript."; keep only the text.
	if m := wrapper.FindStringSubmatch(s); m != nil {
		s = m[1]
	}
	s = fillers.ReplaceAllString(s, "")
	var out []string
	for _, w := range strings.Fields(s) {
		if n := len(out); n == 0 || !strings.EqualFold(out[n-1], w) {
			out = append(out, w)
		}
	}
	s = beforePu.ReplaceAllString(spaces.ReplaceAllString(strings.Join(out, " "), " "), "$1")
	s = loneI.ReplaceAllString(strings.TrimSpace(s), "I$1")
	return sentence.ReplaceAllStringFunc(s, func(m string) string {
		return m[:len(m)-1] + strings.ToUpper(m[len(m)-1:])
	})
}
