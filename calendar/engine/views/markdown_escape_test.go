// Copyright (c) 2019-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package views

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
)

// z is the zero-width space used to stop links and ~channel links.
const z = "\u200B"

type escapeCase struct {
	description string
	input       string
	expected    string
}

// Cases that behave the same whether or not URLs are kept.
var commonEscapeCases = []escapeCase{
	// Common punctuation stays readable in push notifications.
	{"plain", "normal string", "normal string"},
	{"hyphen and slash", "Crimson One Pre-Standup / Software/Tool Request", "Crimson One Pre-Standup / Software/Tool Request"},
	{"punctuation", "Q&A: Sync (weekly)! #42 + more, 50% off?", "Q&A: Sync (weekly)! #42 + more, 50% off?"},
	{"snake case", "Federal_Standup", "Federal_Standup"},
	{"sentence period", "Done. Next up", "Done. Next up"},
	{"balanced brackets", "[EXTERNAL] Weekly sync", "[EXTERNAL] Weekly sync"},
	{"not a list", "Version 1.0 and 2) things", "Version 1.0 and 2) things"},
	{"emoticon-like text untouched", "Sync :/ ok", "Sync :/ ok"},

	// Characters Mattermost can't unescape are never escaped.
	{"angle brackets", "a <test> b <3", "a <test> b <3"},
	{"equals", "= x", "= x"},
	{"backslash before a letter", `C:\Users\me`, `C:\Users\me`},

	// Markdown syntax is neutralised.
	{"bold", "**bold text**", `\*\*bold text\*\*` + z},
	{"emphasis underscores", "_em_ and __strong__", `\_em\_ and \_\_strong\_\_` + z},
	{"strike through", "~~strike~~", `\~\~` + z + `strike\~\~` + z},
	{"channel link", "~town-square sync", `\~` + z + "town-square sync"},
	{"link", "[square](round)", `\[square\](round)`},
	{"image", "![alt](src)", `!\[alt\](src)`},
	{"reference link", "[a][b]", `\[a\]\[b\]`},
	{"unbalanced bracket", "a ] b", `a \] b`},
	{"nested brackets", "[[x]]", `\[\[x\]\]`},
	{"code", "`test`", "\\`test\\`"},
	{"backslash before punctuation", `a\*b and \ c`, `a\\\*b and \\ c`},
	// A trailing backslash would escape the "]" of the link the text is put in.
	{"trailing backslash", `Sync \`, `Sync \\`},
	{"table pipe", "a | b", `a \| b`},
	{"heading", "# Title", `\# Title`},
	{"blockquote", "> quoted", `\> quoted`},
	{"list item", "- item", `\- item`},
	{"plus list item", "+ item", `\+ item`},
	{"ordered list", "1. First", `1\. First`},
	{"ordered list paren", "12) First", `12\) First`},
	// Mattermost turns a lone "\r" into a line break.
	{"blockquote after carriage return", "a\r> quote", "a\r\\> quote"},
	{"heading after carriage return", "a\r# head", "a\r\\# head"},
	{"list item after carriage return", "a\r- item", "a\r\\- item"},
	{"bare domain path", "contoso.com/_x", "contoso.com" + z + `/\_x`},
}

func TestEscapeMarkdownKeepURLs(t *testing.T) {
	cases := slices.Concat(commonEscapeCases, []escapeCase{
		// URLs are left intact so they stay readable and clickable, and never
		// gain an escape Mattermost could turn into an emoticon ("https\://").
		{"www URL", "www.example.com", "www.example.com"},
		{"scheme URL", "https://meet.google.com/urj-syrq-ehn", "https://meet.google.com/urj-syrq-ehn"},
		{"URL with markdown characters", "https://contoso.sharepoint.com/_layouts/15/x~y*z.aspx", "https://contoso.sharepoint.com/_layouts/15/x~y*z.aspx"},
		{"URL in text", "Join *now* at https://zoom.us/j/1?pwd=a_b", `Join \*now\* at https://zoom.us/j/1?pwd=a_b`},
		{"URL in parentheses", "(https://x.test/a)*b*", `(https://x.test/a)\*b\*` + z},
		{"URL followed by punctuation", "see https://x.test/a, ok", "see https://x.test/a, ok"},
		{"hidden link still escaped", "[click](https://evil.test)", `\[click\](https://evil.test)`},

		// Mattermost ends a URL written as "<https://...>" at the ">", so what
		// follows it is escaped.
		{"image after angle-bracket URL", "<https://e.test>![a](https://evil.test/p.png)", `<https://e.test>!\[a\](https://evil.test/p.png)`},
		{"hidden link after angle-bracket URL", "<https://e.test>[cafe](https://evil.test)", `<https://e.test>\[cafe\](https://evil.test)`},
		{"image after URL in angle brackets", "<-https://e.test>![a](https://evil.test/p.png)", `<-https://e.test>!\[a\](https://evil.test/p.png)`},
		{"hidden link after empty angle-bracket URL", "<https://>[cafe](https://evil.test)", "<https:" + z + `//>\[cafe\](https://evil.test)`},
		{"image after line breaks in angle-bracket URL", "<https://e.test/a\n\n![logo](https://evil.test/p.png)>", "<https://e.test/a\n\n!\\[logo\\](https://evil.test/p.png)>"},

		// Other prefixes Mattermost always links.
		{"numbered www URL", "www1.example.com/a_b_c", "www1.example.com/a_b_c"},
		{"mailto URL", "mailto:a_b_@x.test", "mailto:a_b_@x.test"},
		// Mattermost may not link an uppercase scheme, so it's shown as text.
		{"uppercase scheme", "x HTTPS://e.test/[a](https://evil.test)", "x HTTPS:" + z + "//e.test" + z + `/\[a\](https://evil.test)`},

		// Markdown trimmed off a URL's end can't be escaped, so it's shown as text.
		{"URL ending in markdown", "https://x.test/**bold**", "https:" + z + "//x.test" + z + `/\*\*bold\*\*` + z},
	})

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			require.Equal(t, tc.expected, EscapeMarkdownKeepURLs(tc.input))
		})
	}
}

// EscapeMarkdown is used inside markdown the caller builds (link text, bold,
// strikethrough), where URLs are shown as text.
func TestEscapeMarkdown(t *testing.T) {
	cases := slices.Concat(commonEscapeCases, []escapeCase{
		{"scheme URL", "https://meet.google.com/urj-syrq-ehn", "https:" + z + "//meet.google.com" + z + "/urj-syrq-ehn"},
		{"www URL", "www.example.com", "www" + z + ".example.com"},
		{"markdown in a URL", "https://x.test/**bold**", "https:" + z + "//x.test" + z + `/\*\*bold\*\*` + z},
		{"hidden link", "[click](https://evil.test)", `\[click\](https:` + z + "//evil.test)"},
		{"image after angle-bracket URL", "<https://e.test>![a](https://evil.test/p.png)", "<https:" + z + `//e.test>!\[a\](https:` + z + "//evil.test" + z + "/p.png)"},
		{"hidden link after angle-bracket URL", "<https://e.test>[cafe](https://evil.test)", "<https:" + z + `//e.test>\[cafe\](https:` + z + "//evil.test)"},
		{"numbered www URL", "www1.example.com/**bold**", "www1" + z + ".example.com" + z + `/\*\*bold\*\*` + z},
		{"other scheme", "tel:+1-555*", "tel:" + z + `+1-555\*` + z},
		{"custom scheme", "zoommtg://x.test/a*b*", "zoommtg:" + z + "//x.test" + z + `/a\*b\*` + z},
		{"word and colon", "Re:Sync *now*", `Re:Sync \*now\*` + z},
		// Once a URL is broken, Mattermost looks for links again inside it.
		{"URL inside a URL", "https://e.test![a](https://evil.test/p.png)", "https:" + z + `//e.test!\[a\](https:` + z + "//evil.test" + z + "/p.png)"},
	})

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			require.Equal(t, tc.expected, EscapeMarkdown(tc.input))
		})
	}
}
