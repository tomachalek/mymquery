package ui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

const helpSep = " • "

// helpPlainPrefixes mark help segments which do not start with a key
var helpPlainPrefixes = []string{"type ", "any ", "~ "}

// renderHelp styles a footer help string of the form
// "key action • key action • ..." so that keys are highlighted
// and actions (and separators) are muted.
func renderHelp(help string) string {
	segments := strings.Split(help, helpSep)
	var b strings.Builder
	for i, seg := range segments {
		if i > 0 {
			b.WriteString(mutedStyle.Render(helpSep))
		}
		b.WriteString(renderHelpSegment(seg))
	}
	return b.String()
}

func renderHelpSegment(seg string) string {
	for _, p := range helpPlainPrefixes {
		if strings.HasPrefix(seg, p) {
			return mutedStyle.Render(seg)
		}
	}
	key, action, found := strings.Cut(seg, " ")
	if !found {
		return footerKeyStyle.Render(seg)
	}
	return footerKeyStyle.Render(key) + mutedStyle.Render(" "+action)
}

// maxFooterLines is the max. number of lines the footer help may occupy
const maxFooterLines = 2

// wrapHelp splits a help string ("key action • key action • ...") into
// at most maxLines lines of the given width. Lines are broken only between
// segments; if the help does not fit even into maxLines, the last line
// is truncated with an ellipsis.
func wrapHelp(help string, width, maxLines int) []string {
	width = max(1, width)
	maxLines = max(1, maxLines)
	segments := strings.Split(help, helpSep)
	var lines []string
	cur := ""
	for i, seg := range segments {
		if cur == "" {
			cur = seg
		} else if ansi.StringWidth(cur+helpSep+seg) <= width {
			cur += helpSep + seg
		} else if len(lines) < maxLines-1 {
			lines = append(lines, cur)
			cur = seg
		} else {
			// last allowed line: put the rest in and truncate it
			cur = strings.Join(append([]string{cur}, segments[i:]...), helpSep)
			break
		}
	}
	lines = append(lines, cur)
	for i, l := range lines {
		lines[i] = ansi.Truncate(l, width, "…")
	}
	return lines
}
