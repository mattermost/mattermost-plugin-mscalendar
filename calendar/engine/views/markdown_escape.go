// Copyright (c) 2019-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package views

import (
	"slices"
	"strings"
	"unicode"
)

// The rules here mirror Mattermost's markdown renderer (a fork of marked,
// pinned by the webapp) and its text formatting:
//
//   - A backslash is only an escape before ` * { } [ ] ( ) # + - . ! _ > | ~
//     or another backslash. Before anything else it is shown.
//   - Emoticons (":/", ":)", ...) and ~channel links are matched on text after
//     escaped characters are joined back together, so escapes can't stop them.
//   - URLs starting with a scheme ("https://", "mailto:") or "www." are
//     autolinked (except inside link text), and markdown inside them is not
//     processed.
//
// Push notifications show message text verbatim, so escapes are only added
// where needed, to keep that text readable.

const zeroWidthSpace = '​'

// EscapeMarkdown escapes untrusted text (such as an event subject) for use
// inside markdown the caller builds, such as link text ("[%s](url)"), bold
// ("**%s**") or strikethrough ("~~%s~~"), so that it renders literally: no
// formatting, hidden links, ~channel links, quotes, lists, headings or broken
// tables. URLs in the text are shown as plain text, because a link inside bold
// or strikethrough would show escapes, and inside link text it isn't made
// anyway.
//
// For text that stands on its own, use EscapeMarkdownKeepURLs.
func EscapeMarkdown(input string) string {
	return escapeMarkdown(input, false)
}

// EscapeMarkdownKeepURLs is EscapeMarkdown for text that stands on its own,
// such as an attachment field value or text: URLs are left intact so they stay
// readable and clickable (e.g. a meeting link in the location). Mattermost
// shows an autolinked URL as itself, so this hides nothing. A URL ending in
// "*", "_" or "~", or a bare domain ("example.com/x"), is shown as text.
func EscapeMarkdownKeepURLs(input string) string {
	return escapeMarkdown(input, true)
}

func escapeMarkdown(input string, keepURLs bool) string {
	runes := []rune(input)
	escapeBrackets := bracketsNeedEscaping(runes)

	// inURL marks text Mattermost will autolink, which is left as is.
	// breakLinkAt marks where a zero-width space stops a link from forming.
	inURL := make([]bool, len(runes))
	breakLinkAt := make([]bool, len(runes)+1)
	if keepURLs {
		for _, u := range autolinks(runes) {
			// Markdown characters trimmed off the end of a URL can't be escaped:
			// the backslash would become part of the URL. Show those URLs as text.
			if !u.trimmedMarkdown {
				for k := u.start; k < u.end; k++ {
					inURL[k] = true
				}
			}
		}
	}
	// Break every other link, including one inside a URL that is broken:
	// Mattermost looks for links again in the text that is left. Inside
	// markup the caller builds, also break any "scheme:/", as admins can make
	// custom schemes link too. Text like "Re:Sync" is left alone.
	for i := range runes {
		if inURL[i] {
			continue
		}
		p := linkPrefixAt(runes, i)
		if p.bodyStart < 0 || inURL[p.breakAt] {
			continue
		}
		if p.alwaysLinked() || (!keepURLs && runes[p.breakAt] == '/') {
			breakLinkAt[p.breakAt] = true
		}
	}
	// A bare domain with a path ("example.com/x") is also autolinked where a
	// new run of text starts, e.g. after an escape or at the start of bold
	// text, which would show escapes inside it. Show those as text.
	for _, at := range bareDomainPaths(runes) {
		if !inURL[at] {
			breakLinkAt[at] = true
		}
	}

	var b strings.Builder
	lastEscaped := false
	for i, r := range runes {
		if breakLinkAt[i] {
			b.WriteRune(zeroWidthSpace)
		}

		var prev, next rune
		if i > 0 {
			prev = runes[i-1]
		}
		if i+1 < len(runes) {
			next = runes[i+1]
		}

		lastEscaped = needsEscape(runes, i, prev, next, escapeBrackets, inURL[i])
		if lastEscaped {
			b.WriteRune('\\')
		}
		b.WriteRune(r)

		// "~channel-name" is linked after escapes are joined back together, so
		// a backslash alone doesn't stop it. A zero-width space does.
		if r == '~' && !inURL[i] && isChannelNameRune(next) {
			b.WriteRune(zeroWidthSpace)
		}
	}

	// Keep a trailing escaped "~", "*" or "_" from pairing with markers the
	// caller adds right after the text, e.g. "~~%s~~".
	if lastEscaped && strings.ContainsRune("~*_", runes[len(runes)-1]) {
		b.WriteRune(zeroWidthSpace)
	}
	return b.String()
}

// needsEscape reports whether runes[i] must be backslash-escaped.
func needsEscape(runes []rune, i int, prev, next rune, escapeBrackets, inURL bool) bool {
	r := runes[i]
	if inURL {
		return false
	}

	switch r {
	case '|':
		// Table cell separator.
		return true
	case '[', ']':
		return escapeBrackets
	case '`', '*', '~':
		// Code, emphasis, strikethrough and ~channel links.
		return true
	case '\\':
		// A backslash only acts as an escape before a non-word character. At the
		// end it would escape what the caller adds next, e.g. the "]" of a link.
		return next == 0 || !isWordRune(next)
	case '_':
		// Intraword underscores (snake_case) never start emphasis.
		return !(isAlphanumeric(prev) && isAlphanumeric(next))
	case '.', ')':
		// Ordered list markers ("1. ", "1) ") at the start of a line.
		return isOrderedListMarker(runes, i)
	case '#', '-', '+', '>':
		// Headings, list items and blockquotes only start a line.
		return isLineStart(runes, i)
	}
	return false
}

type autolink struct {
	start, end      int  // runes[start:end] is linked
	breakAt         int  // a zero-width space here stops the link from forming
	trimmedMarkdown bool // "*", "_" or "~" was trimmed off the end
}

// autolinks finds the URLs Mattermost always autolinks, using the same rules
// as its markdown renderer: a lowercase scheme it always links, or "www.", at a
// word boundary, followed by URL characters, minus trailing punctuation.
func autolinks(runes []rune) []autolink {
	var links []autolink
	for i := 0; i < len(runes); i++ {
		if i > 0 && isWordRune(runes[i-1]) {
			continue
		}
		p := linkPrefixAt(runes, i)
		// Mattermost only looks for an uppercase scheme where a new run of
		// text starts, so it may not link one. Show those as text.
		if p.bodyStart < 0 || !p.alwaysLinked() || p.scheme != strings.ToLower(p.scheme) {
			continue
		}
		end := urlBodyEnd(runes, p.bodyStart)
		if end == p.bodyStart {
			continue
		}
		trimmedMarkdown := false
		for end > i && strings.ContainsRune("?!.,，:*_~'\"", runes[end-1]) {
			trimmedMarkdown = trimmedMarkdown || strings.ContainsRune("*_~", runes[end-1])
			end--
		}
		links = append(links, autolink{start: i, end: end, breakAt: p.breakAt, trimmedMarkdown: trimmedMarkdown})
		i = end - 1
	}
	return links
}

// alwaysLinkedSchemes are the URL schemes Mattermost autolinks on every
// server. Admins can add more.
var alwaysLinkedSchemes = []string{"http", "https", "ftp", "mailto", "tel", "mattermost"}

type linkPrefix struct {
	bodyStart int    // where the URL body starts, or -1 if there is no prefix
	breakAt   int    // a zero-width space here stops the link from forming
	scheme    string // the scheme as written, or "" for "www."
}

// alwaysLinked reports whether Mattermost links this prefix on every server.
func (p linkPrefix) alwaysLinked() bool {
	return p.scheme == "" || slices.Contains(alwaysLinkedSchemes, strings.ToLower(p.scheme))
}

// linkPrefixAt matches the URL prefixes of Mattermost's markdown renderer at
// runes[i]: a scheme followed by ":" and then up to three slashes or a letter,
// digit, "%" or "+" ("https://", "mailto:x"), or "www" with up to three digits
// and a ".".
func linkPrefixAt(runes []rune, i int) linkPrefix {
	none := linkPrefix{bodyStart: -1, breakAt: -1}
	if i >= len(runes) || !isASCIILetter(runes[i]) {
		return none
	}

	j := i + 1
	for j < len(runes) && (isASCIILetter(runes[j]) || (runes[j] >= '0' && runes[j] <= '9') || strings.ContainsRune(".+-", runes[j])) {
		j++
	}
	if j+1 < len(runes) && runes[j] == ':' {
		next := runes[j+1]
		if next == '/' || unicode.IsLetter(next) || unicode.IsDigit(next) || next == '%' || next == '+' {
			body := j + 1
			for k := 0; k < 3 && body < len(runes) && runes[body] == '/'; k++ {
				body++
			}
			return linkPrefix{bodyStart: body, breakAt: j + 1, scheme: string(runes[i:j])}
		}
	}

	if strings.HasPrefix(string(runes[i:min(len(runes), i+3)]), "www") {
		k := i + 3
		for k < len(runes) && k < i+6 && runes[k] >= '0' && runes[k] <= '9' {
			k++
		}
		if k < len(runes) && runes[k] == '.' {
			return linkPrefix{bodyStart: k + 1, breakAt: k}
		}
	}
	return none
}

func isASCIILetter(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

// urlBodyEnd returns the end of the URL body starting at runes[i], following
// the character rules of Mattermost's markdown renderer.
func urlBodyEnd(runes []rune, i int) int {
	for i < len(runes) {
		r := runes[i]
		switch {
		case r == '(':
			end := balancedParensEnd(runes, i)
			if end < 0 {
				return i
			}
			i = end
		case r == '[':
			if end := ipv6LiteralEnd(runes, i); end > 0 {
				i = end
				continue
			}
			fallthrough
		case r == '<' || r == '>':
			// Mattermost ends a URL written as "<https://...>" at the ">" (or at
			// a space). End every URL at "<" or ">", so the text after it is
			// always escaped. A URL with a raw "<" or ">" may show an escape.
			return i
		case strings.ContainsRune("`!]{;:'\",?«»“”‘’", r):
			// Allowed only when followed by a character that can continue the URL.
			if i+1 >= len(runes) || unicode.IsSpace(runes[i+1]) || strings.ContainsRune("()<>", runes[i+1]) {
				return i
			}
			i++
		case unicode.IsSpace(r) || r == ')' || isFullWidthPunctuation(r):
			return i
		default:
			i++
		}
	}
	return i
}

// balancedParensEnd matches "(" followed by non-space, non-paren characters or
// one level of nested parentheses, then ")".
func balancedParensEnd(runes []rune, i int) int {
	for j := i + 1; j < len(runes); j++ {
		switch r := runes[j]; {
		case r == ')':
			return j + 1
		case r == '(':
			k := j + 1
			for k < len(runes) && !unicode.IsSpace(runes[k]) && !strings.ContainsRune("()<>", runes[k]) {
				k++
			}
			if k == j+1 || k >= len(runes) || runes[k] != ')' {
				return -1
			}
			j = k
		case unicode.IsSpace(r) || r == '<' || r == '>':
			return -1
		}
	}
	return -1
}

// ipv6LiteralEnd matches "[" hex digits and colons "]".
func ipv6LiteralEnd(runes []rune, i int) int {
	j := i + 1
	for j < len(runes) && (strings.ContainsRune("0123456789abcdef:", runes[j])) {
		j++
	}
	if j == i+1 || j >= len(runes) || runes[j] != ']' {
		return -1
	}
	return j + 1
}

func isFullWidthPunctuation(r rune) bool {
	return (r >= '！' && r <= '／') || (r >= '：' && r <= '＠') ||
		(r >= '［' && r <= '｀') || (r >= '｛' && r <= '～') ||
		r == '、' || r == '。' || (r >= '「' && r <= '】')
}

// bareDomainPaths returns, for each "domain.tld/" in the text, the index of the
// "/", where a zero-width space stops it from being autolinked.
func bareDomainPaths(runes []rune) []int {
	var at []int
	for i, r := range runes {
		if r != '/' {
			continue
		}
		// Look back for ".tld" (2 to 4 letters) preceded by a domain character.
		j := i - 1
		for j >= 0 && unicode.IsLetter(runes[j]) {
			j--
		}
		letters := i - 1 - j
		if letters >= 2 && letters <= 4 && j >= 1 && runes[j] == '.' && isDomainRune(runes[j-1]) {
			at = append(at, i)
		}
	}
	return at
}

func isDomainRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' || r == '-'
}

func isChannelNameRune(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '_'
}

// bracketsNeedEscaping reports whether square brackets could form a link or
// break the link we put the text in. Balanced, non-nested brackets that aren't
// followed by "(", "[" or ":" stay literal (e.g. "[EXTERNAL] Weekly sync").
func bracketsNeedEscaping(runes []rune) bool {
	depth := 0
	for i, r := range runes {
		switch r {
		case '[':
			depth++
			if depth > 1 {
				return true
			}
		case ']':
			depth--
			if depth < 0 {
				return true
			}
			if i+1 < len(runes) && strings.ContainsRune("([:", runes[i+1]) {
				return true
			}
		}
	}
	return depth != 0
}

func isLineStart(runes []rune, i int) bool {
	for j := i - 1; j >= 0; j-- {
		switch runes[j] {
		case ' ', '\t':
			continue
		case '\n', '\r':
			// Mattermost treats a lone "\r" as a line break too.
			return true
		default:
			return false
		}
	}
	return true
}

// isOrderedListMarker reports whether runes[i] ends a "<digits>" run that
// starts a line, followed by whitespace or the end of the text.
func isOrderedListMarker(runes []rune, i int) bool {
	if i+1 < len(runes) && runes[i+1] != ' ' && runes[i+1] != '\t' {
		return false
	}
	j := i - 1
	for j >= 0 && unicode.IsDigit(runes[j]) {
		j--
	}
	return j < i-1 && isLineStart(runes, j+1)
}

func isAlphanumeric(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

func isWordRune(r rune) bool {
	return isAlphanumeric(r) || r == '_'
}
