// Copyright (c) 2019-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package views

import (
	"fmt"
	"net/url"
	"sort"
	"strings"
	"unicode"

	"github.com/mattermost/mattermost/server/public/model"

	"github.com/mattermost/mattermost-plugin-mscalendar/calendar/remote"
)

// TimeFormat specifies the canonical 12-hour display format for calendar events ("3:04 PM"),
// ensuring standard spacing between the time and the AM/PM meridiem designator across views and notifications.
const (
	TimeFormat12Hour = "3:04 PM"
	TimeFormat24Hour = "15:04"
	TimeFormat       = TimeFormat12Hour
)

type Option interface {
	Apply(remote.Event, *model.MessageAttachment)
}

type showTimezoneOption struct {
	timezone   string
	timeFormat string
}

func (tzOpt showTimezoneOption) Apply(event remote.Event, attachment *model.MessageAttachment) {
	tf := TimeFormat12Hour
	if tzOpt.timeFormat != "" {
		tf = tzOpt.timeFormat
	}

	attachment.Text = fmt.Sprintf(
		"%s - %s (%s)",
		event.Start.In(tzOpt.timezone).Time().Format(tf),
		event.End.In(tzOpt.timezone).Time().Format(tf),
		tzOpt.timezone,
	)
	attachment.Fallback = fmt.Sprintf(
		"%s\n%s - %s (%s)",
		EnsureSubject(event.Subject),
		event.Start.In(tzOpt.timezone).Time().Format(tf),
		event.End.In(tzOpt.timezone).Time().Format(tf),
		tzOpt.timezone,
	)
}

func ShowTimezoneOption(timezone string, timeFormat ...string) Option {
	if timezone == "" {
		timezone = "UTC"
	}

	tf := ""
	if len(timeFormat) > 0 {
		tf = timeFormat[0]
	}

	return showTimezoneOption{
		timezone:   timezone,
		timeFormat: tf,
	}
}

type timeFormatOption struct {
	timeFormat string
	timezone   string
}

func (opt timeFormatOption) Apply(event remote.Event, attachment *model.MessageAttachment) {
	if opt.timeFormat == "" {
		return
	}

	start := event.Start
	end := event.End
	if opt.timezone != "" {
		start = start.In(opt.timezone)
		end = end.In(opt.timezone)
	}

	attachment.Text = fmt.Sprintf("%s - %s", start.Time().Format(opt.timeFormat), end.Time().Format(opt.timeFormat))
	attachment.Fallback = fmt.Sprintf("%s\n%s - %s", EnsureSubject(event.Subject), start.Time().Format(opt.timeFormat), end.Time().Format(opt.timeFormat))
}

func TimeFormatOption(timeFormat string, timezone ...string) Option {
	tz := ""
	if len(timezone) > 0 {
		tz = timezone[0]
	}

	return timeFormatOption{
		timeFormat: timeFormat,
		timezone:   tz,
	}
}

func RenderCalendarView(events []*remote.Event, timeZone string, timeFormat ...string) (string, error) {
	if len(events) == 0 {
		return "You have no upcoming events.", nil
	}

	tf := TimeFormat12Hour
	if len(timeFormat) > 0 && timeFormat[0] != "" {
		tf = timeFormat[0]
	}

	if timeZone != "" {
		for _, e := range events {
			e.Start = e.Start.In(timeZone)
			e.End = e.End.In(timeZone)
		}
	}

	sort.Slice(events, func(i, j int) bool {
		return events[i].Start.Time().Before(events[j].Start.Time())
	})

	resp := "Times are shown in " + events[0].Start.TimeZone
	for _, group := range groupEventsByDate(events) {
		resp += "\n" + group[0].Start.Time().Format("Monday January 02, 2006") + "\n\n"
		resp += renderTableHeader()
		for _, e := range group {
			eventString, err := renderEvent(e, true, timeZone, tf)
			if err != nil {
				return "", err
			}
			resp += fmt.Sprintf("\n%s", eventString)
		}
	}

	return resp, nil
}

func RenderDaySummary(events []*remote.Event, timezone string, timeFormat ...string) (string, []*model.MessageAttachment, error) {
	if len(events) == 0 {
		return "You have no events for that day", nil, nil
	}

	tf := TimeFormat12Hour
	if len(timeFormat) > 0 && timeFormat[0] != "" {
		tf = timeFormat[0]
	}

	if timezone != "" {
		for _, e := range events {
			e.Start = e.Start.In(timezone)
			e.End = e.End.In(timezone)
		}
	}

	message := fmt.Sprintf("Agenda for %s.\nTimes are shown in %s", events[0].Start.Time().Format("Monday, 02 January"), events[0].Start.TimeZone)

	var attachments []*model.MessageAttachment
	for _, event := range events {
		var actions []*model.PostAction

		fields := []*model.MessageAttachmentField{}
		if event.Location != nil && event.Location.DisplayName != "" {
			fields = append(fields, &model.MessageAttachmentField{
				Title: "Location",
				Value: EscapeMarkdown(event.Location.DisplayName),
				Short: true,
			})
		}

		attachments = append(attachments, &model.MessageAttachment{
			Title: event.Subject,
			// Text:    event.BodyPreview,
			Text:    fmt.Sprintf("(%s - %s)", event.Start.In(timezone).Time().Format(tf), event.End.In(timezone).Time().Format(tf)),
			Fields:  fields,
			Actions: actions,
		})
	}

	return message, attachments, nil
}

func renderTableHeader() string {
	return `| Time | Subject |
| :-- | :-- |`
}

// EscapeMarkdown escapes untrusted text (such as an event subject) so that it
// renders literally in Mattermost markdown: no formatting, hidden links,
// ~channel links, quotes, lists, headings or broken tables.
//
// It uses backslash escapes, and only where a character could actually start
// markdown syntax. Push notifications show the raw message text, so common
// punctuation such as "-", "/", "(" or ":" is left untouched to keep that text
// readable. (HTML entities were used before, which showed up as e.g. "&#45;".)
//
// Plain URLs are left intact so they stay usable (e.g. a meeting link in the
// location). Mattermost shows an autolinked URL as itself, so this hides
// nothing. Escaping inside URLs either breaks the link or, because emoticons
// are matched before escapes are processed, turns "https\://" into an emoji.
func EscapeMarkdown(input string) string {
	runes := []rune(input)
	escapeBrackets := bracketsNeedEscaping(runes)
	inURL := urlRunes(runes)

	var b strings.Builder
	for i, r := range runes {
		var prev, next rune
		if i > 0 {
			prev = runes[i-1]
		}
		if i+1 < len(runes) {
			next = runes[i+1]
		}

		if needsEscape(runes, i, prev, next, escapeBrackets, inURL[i]) {
			b.WriteRune('\\')
		}
		b.WriteRune(r)

		// Mattermost links "~channel-name" after joining the escaped text back
		// together, so a backslash alone doesn't stop it. An invisible
		// zero-width space between the "~" and the name does.
		if r == '~' && !inURL[i] && isChannelNameRune(next) {
			b.WriteRune(zeroWidthSpace)
		}
	}
	return b.String()
}

const zeroWidthSpace = '\u200B'

func isChannelNameRune(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '_'
}

// needsEscape reports whether runes[i] must be backslash-escaped. Mattermost's
// markdown only treats a backslash as an escape before ` * { } [ ] ( ) # + - .
// ! _ > | ~ and another backslash, so other characters must never be escaped:
// the backslash would show.
func needsEscape(runes []rune, i int, prev, next rune, escapeBrackets, inURL bool) bool {
	r := runes[i]
	switch r {
	case '|':
		// Table cell separator, even inside a URL.
		return true
	case '[', ']':
		return escapeBrackets
	}
	if inURL {
		return false
	}

	switch r {
	case '`', '*', '~':
		// Code, emphasis, strikethrough and ~channel links.
		return true
	case '\\':
		// A backslash only acts as an escape before a non-word character.
		return next != 0 && !isAlphanumeric(next) && next != '_'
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

// urlRunes marks the runes that belong to a whitespace-delimited word starting
// with "http://", "https://" or "www.".
func urlRunes(runes []rune) []bool {
	marks := make([]bool, len(runes))
	for i := 0; i < len(runes); {
		if unicode.IsSpace(runes[i]) {
			i++
			continue
		}
		j := i
		for j < len(runes) && !unicode.IsSpace(runes[j]) {
			j++
		}
		word := strings.ToLower(string(runes[i:j]))
		if strings.HasPrefix(word, "http://") || strings.HasPrefix(word, "https://") || strings.HasPrefix(word, "www.") {
			for k := i; k < j; k++ {
				marks[k] = true
			}
		}
		i = j
	}
	return marks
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
		case '\n':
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

func renderEvent(event *remote.Event, asRow bool, timeZone string, timeFormat ...string) (string, error) {
	link, err := url.QueryUnescape(event.Weblink)
	if err != nil {
		return "", err
	}

	tf := TimeFormat12Hour
	if len(timeFormat) > 0 && timeFormat[0] != "" {
		tf = timeFormat[0]
	}

	subject := EnsureSubject(event.Subject)

	if event.IsAllDay {
		format := "(All day event) [%s](%s)"
		if asRow {
			format = "| All day event | [%s](%s) |"
		}

		return fmt.Sprintf(format, EscapeMarkdown(subject), link), nil
	}

	start := event.Start.In(timeZone).Time().Format(tf)
	end := event.End.In(timeZone).Time().Format(tf)

	format := "(%s - %s) [%s](%s)"
	if asRow {
		format = "| %s - %s | [%s](%s) |"
	}

	return fmt.Sprintf(format, start, end, EscapeMarkdown(subject), link), nil
}

func RenderEventAsAttachment(event *remote.Event, timezone string, options ...Option) (*model.MessageAttachment, error) {
	var actions []*model.PostAction
	fields := []*model.MessageAttachmentField{}
	var titleLink string

	if event.Location != nil && event.Location.DisplayName != "" {
		fields = append(fields, &model.MessageAttachmentField{
			Title: "Location",
			Value: EscapeMarkdown(event.Location.DisplayName),
			Short: true,
		})
	}

	if event.Conference != nil {
		// Use conference URL as title link if there's conference data present
		titleLink = event.Conference.URL

		title := "Meeting URL"
		if event.Conference.Application != "" {
			title = event.Conference.Application
		}

		fields = append(fields, &model.MessageAttachmentField{
			Title: title,
			Value: event.Conference.URL,
			Short: true,
		})
	}

	// Mattermost renders a linked title as plain text, where escapes would show.
	title := EscapeMarkdown(event.Subject)
	if titleLink != "" {
		title = event.Subject
	}

	attachment := &model.MessageAttachment{
		Title:     title,
		TitleLink: titleLink,
		Text:      fmt.Sprintf("%s - %s", event.Start.In(timezone).Time().Format(TimeFormat), event.End.In(timezone).Time().Format(TimeFormat)),
		Fields:    fields,
		Actions:   actions,
		Fallback:  fmt.Sprintf("%s\n%s - %s", EnsureSubject(event.Subject), event.Start.In(timezone).Time().Format(TimeFormat), event.End.In(timezone).Time().Format(TimeFormat)),
	}

	for _, opt := range options {
		opt.Apply(*event, attachment)
	}

	return attachment, nil
}

func groupEventsByDate(events []*remote.Event) [][]*remote.Event {
	groups := map[string][]*remote.Event{}

	for _, event := range events {
		date := event.Start.Time().Format("2006-01-02")
		_, ok := groups[date]
		if !ok {
			groups[date] = []*remote.Event{}
		}

		groups[date] = append(groups[date], event)
	}

	days := []string{}
	for k := range groups {
		days = append(days, k)
	}
	sort.Strings(days)

	result := [][]*remote.Event{}
	for _, day := range days {
		group := groups[day]
		result = append(result, group)
	}
	return result
}

func RenderUpcomingEvent(event *remote.Event, timeZone string, timeFormat ...string) (string, error) {
	message := "You have an upcoming event:\n"
	eventString, err := renderEvent(event, false, timeZone, timeFormat...)
	if err != nil {
		return "", err
	}

	return message + eventString, nil
}

func EnsureSubject(s string) string {
	if s == "" {
		return "(No subject)"
	}

	return s
}

func RenderUpcomingEventAsAttachment(event *remote.Event, timeZone string, options ...Option) (message string, attachment *model.MessageAttachment, err error) {
	message = "Upcoming event:\n"
	attachment, err = RenderEventAsAttachment(event, timeZone, options...)
	return message, attachment, err
}
