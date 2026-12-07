package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type checkResult int

const (
	checkPending checkResult = iota
	checkApplied
	checkReset
	checkCancelled
)

// checkList is a modal "pick any number of values" component
// (the values keep the item order). Like selectList, it is embedded
// in a view which forwards keys to it and renders it via placeOverlay.
type checkList struct {
	title   string
	items   []selectItem
	checked map[string]bool
	nav     listNav
	err     string
}

func newCheckList(title string, items []selectItem, checked []string) *checkList {
	c := &checkList{title: title, items: items, checked: make(map[string]bool)}
	for _, v := range checked {
		c.checked[v] = true
	}
	return c
}

// values returns the checked values in the item order
func (c *checkList) values() []string {
	var ans []string
	for _, it := range c.items {
		if c.checked[it.Value] {
			ans = append(ans, it.Value)
		}
	}
	return ans
}

// Update processes a key; for checkApplied, the checked values are returned
func (c *checkList) Update(msg tea.KeyMsg) (checkResult, []string) {
	c.err = ""
	switch msg.String() {
	case "esc":
		return checkCancelled, nil
	case "enter":
		vals := c.values()
		if len(vals) == 0 {
			c.err = "select at least one item"
			return checkPending, nil
		}
		return checkApplied, vals
	case "d":
		return checkReset, nil
	case " ", "x":
		if len(c.items) > 0 {
			v := c.items[c.nav.cursor].Value
			c.checked[v] = !c.checked[v]
		}
	case "a":
		// all, or none if all are checked
		all := len(c.values()) == len(c.items)
		for _, it := range c.items {
			c.checked[it.Value] = !all
		}
	default:
		c.nav.handleKey(msg.String(), len(c.items), selectMaxVisible)
	}
	return checkPending, nil
}

// View renders the box; maxWidth is the available screen width
func (c *checkList) View(maxWidth int) string {
	labelW, hintW := 0, 0
	for _, it := range c.items {
		labelW = max(labelW, ansi.StringWidth(it.label()))
		hintW = max(hintW, ansi.StringWidth(it.Hint))
	}
	innerW := 2 + 4 + labelW // marker + checkbox + label
	if hintW > 0 {
		innerW += 2 + hintW
	}
	innerW = max(selectMinWidth, min(innerW, maxWidth-6, selectMaxWidth))

	var b strings.Builder
	b.WriteString(titleStyle.Render(c.title) + "\n\n")
	from, to := c.nav.visibleRange(len(c.items), selectMaxVisible)
	for i := from; i < to; i++ {
		it := c.items[i]
		marker := "  "
		box := mutedStyle.Render("[ ] ")
		if c.checked[it.Value] {
			box = accentStyle.Render("[x] ")
		}
		labStyle := lipgloss.NewStyle()
		if i == c.nav.cursor {
			marker = accentStyle.Bold(true).Render("❯ ")
			labStyle = labStyle.Bold(true).Foreground(colAccent)
		}
		row := marker + box + labStyle.Render(padRight(it.label(), labelW))
		if it.Hint != "" {
			row += "  " + mutedStyle.Render(it.Hint)
		}
		b.WriteString(ansi.Truncate(row, innerW, "…") + "\n")
	}
	if len(c.items) > selectMaxVisible {
		b.WriteString(mutedStyle.Render(fmt.Sprintf("  %d–%d of %d", from+1, to, len(c.items))) + "\n")
	}
	if c.err != "" {
		b.WriteString(errorStyle.Width(innerW).Render(c.err) + "\n")
	}
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colAccent).
		Padding(0, 1).
		Width(innerW + 2).
		Render(strings.TrimRight(b.String(), "\n"))
}

func (c *checkList) Help() string {
	return "↑/↓ move • space toggle • a all/none • d default • enter apply • esc cancel"
}
