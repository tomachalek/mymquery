package ui

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// The "About" screen is a small tribute to the 16-bit era demos:
// the logo flies in from the left letter by letter, waves for a while
// (with a scrolling color gradient) and then settles; a parallax
// starfield runs in the background.

const (
	aboutFPS = 30
	// frames between the starts of individual letters flying in
	aboutLetterDelay = 4
	// frames a single letter flies
	aboutFlyFrames = 22
	// frames of the wave (its amplitude fades out)
	aboutWaveFrames = 100
	aboutWaveAmp    = 2.0
	// characters of the info text revealed per frame
	aboutTypeSpeed = 3
	aboutStarCount = 60
)

// aboutGlyphs is a hand-made block font: 7 rows (cap height 6 rows,
// x-height 4 rows, 1 row for descenders)
var aboutGlyphs = map[rune][]string{
	'M': {
		"##   ##",
		"### ###",
		"#######",
		"## # ##",
		"##   ##",
		"##   ##",
		"       ",
	},
	'y': {
		"      ",
		"      ",
		"##  ##",
		"##  ##",
		" #####",
		"    ##",
		" #### ",
	},
	'Q': {
		" ##### ",
		"##   ##",
		"##   ##",
		"##   ##",
		"##  ###",
		" ######",
		"     ##",
	},
	'u': {
		"      ",
		"      ",
		"##  ##",
		"##  ##",
		"##  ##",
		" #####",
		"      ",
	},
	'e': {
		"      ",
		"      ",
		" #### ",
		"######",
		"##    ",
		" #####",
		"      ",
	},
	'r': {
		"      ",
		"      ",
		"## ###",
		"###   ",
		"##    ",
		"##    ",
		"      ",
	},
}

const (
	aboutLogoText   = "MyMQuery"
	aboutGlyphRows  = 7
	aboutLetterGap  = 1
	aboutLogoHeight = aboutGlyphRows + 1 // + shadow
)

// aboutGradient are the color stops of the logo's color bar
var aboutGradient = []lipgloss.Color{
	"#FF4D6D", "#FF9E3D", "#FFE14D", "#5FD7AF", "#4DA8FF", "#9D8CFF", "#E36BFF",
}

var (
	aboutShadowStyle = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#C8C8C8", Dark: "#3A3A4A"})
	aboutStarStyles  = []lipgloss.Style{
		lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#D0D0D0", Dark: "#444444"}),
		lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#A0A0A0", Dark: "#777777"}),
		lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#707070", Dark: "#CCCCCC"}),
	}
	aboutStarChars = []rune{'.', '·', '*'}
)

type aboutTickMsg struct{ gen int }

type aboutStar struct {
	x     float64
	y     int
	layer int
}

type aboutModel struct {
	width, height int
	frame         int
	// gen identifies the current animation run (stale ticks are ignored)
	gen   int
	stars []aboutStar
	// serverVersion is shown in the info text ("" = unknown)
	serverVersion string
}

type aboutLetter struct {
	glyph []string
	// x is the final column of the letter (relative to the logo)
	x int
}

func aboutLetters() ([]aboutLetter, int) {
	var letters []aboutLetter
	x := 0
	for _, r := range aboutLogoText {
		g := aboutGlyphs[r]
		letters = append(letters, aboutLetter{glyph: g, x: x})
		x += len(g[0]) + aboutLetterGap
	}
	return letters, x - aboutLetterGap + 1 // + shadow
}

func (m *aboutModel) SetSize(w, h int) {
	if w != m.width || h != m.height {
		m.width, m.height = w, h
		m.initStars()
	}
}

func (m *aboutModel) initStars() {
	rnd := rand.New(rand.NewSource(42))
	m.stars = make([]aboutStar, 0, aboutStarCount)
	if m.width <= 0 || m.height <= 0 {
		return
	}
	for range aboutStarCount {
		m.stars = append(m.stars, aboutStar{
			x:     rnd.Float64() * float64(m.width),
			y:     rnd.Intn(m.height),
			layer: rnd.Intn(len(aboutStarStyles)),
		})
	}
}

// Start (re)starts the animation
func (m *aboutModel) Start() tea.Cmd {
	m.gen++
	m.frame = 0
	return m.tick()
}

func (m *aboutModel) tick() tea.Cmd {
	gen := m.gen
	return tea.Tick(time.Second/aboutFPS, func(time.Time) tea.Msg { return aboutTickMsg{gen: gen} })
}

// Update handles animation ticks (the caller delivers them only while
// the screen is visible, so the animation stops when it is left)
func (m *aboutModel) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case aboutTickMsg:
		if msg.gen != m.gen {
			return nil
		}
		m.frame++
		for i := range m.stars {
			s := &m.stars[i]
			s.x -= 0.25 * float64(s.layer+1)
			if s.x < 0 {
				s.x += float64(m.width)
			}
		}
		return m.tick()
	case tea.KeyMsg:
		switch msg.String() {
		case " ", "r":
			return m.Start()
		case "esc", "q", "enter":
			return goBack
		}
	}
	return nil
}

func (m *aboutModel) Help() string {
	return "space replay • esc back • ctrl+c quit"
}

func (m *aboutModel) flyEnd() int {
	return (len(aboutLogoText)-1)*aboutLetterDelay + aboutFlyFrames
}

func (m *aboutModel) waveEnd() int {
	return m.flyEnd() + aboutWaveFrames
}

// easeOutBack is an easing with a small overshoot (the letters
// "bounce" a bit when they arrive)
func easeOutBack(p float64) float64 {
	const c1 = 1.70158
	const c3 = c1 + 1
	return 1 + c3*math.Pow(p-1, 3) + c1*math.Pow(p-1, 2)
}

// waveOffset is the vertical shift of a logo column
func (m *aboutModel) waveOffset(col int) int {
	f := m.frame - m.flyEnd()
	if f <= 0 || f >= aboutWaveFrames {
		return 0
	}
	p := float64(f) / aboutWaveFrames
	amp := aboutWaveAmp * math.Cos(p*math.Pi/2) * (1 - p*p) // fades out
	if f < 10 {                                             // ... after a short fade in
		amp *= float64(f) / 10
	}
	return int(math.Round(amp * math.Sin(float64(col)*0.32-float64(f)*0.35)))
}

// gradientColor returns the logo color for a column; the gradient scrolls
// until the logo settles
func (m *aboutModel) gradientColor(col int) lipgloss.Color {
	shift := float64(min(m.frame, m.waveEnd())) * 0.6
	pos := math.Mod((float64(col)+shift)/6, float64(len(aboutGradient)))
	return aboutGradient[int(pos)]
}

type aboutCell struct {
	r     rune
	style lipgloss.Style
	set   bool
}

func (m *aboutModel) View() string {
	if m.width <= 0 || m.height <= 0 {
		return ""
	}
	grid := make([][]aboutCell, m.height)
	for y := range grid {
		grid[y] = make([]aboutCell, m.width)
	}
	put := func(x, y int, r rune, st lipgloss.Style) {
		if y >= 0 && y < m.height && x >= 0 && x < m.width {
			grid[y][x] = aboutCell{r: r, style: st, set: true}
		}
	}

	for _, s := range m.stars {
		put(int(s.x), s.y, aboutStarChars[s.layer], aboutStarStyles[s.layer])
	}

	info := m.infoLines()
	letters, logoW := aboutLetters()
	compact := logoW > m.width
	logoH := aboutLogoHeight
	if compact {
		logoH = 1
	}
	blockH := logoH + 2*int(aboutWaveAmp) + 1 + len(info)
	top := max(0, (m.height-blockH)/2) + int(aboutWaveAmp)

	if compact {
		m.drawCompactLogo(put, top)
	} else {
		m.drawLogo(put, letters, logoW, top)
	}

	// typewriter info text (after the logo has settled)
	if m.frame <= m.waveEnd() {
		return renderAboutGrid(grid)
	}
	revealed := (m.frame - m.waveEnd()) * aboutTypeSpeed
	infoTop := top + logoH + int(aboutWaveAmp) + 1
	for i, line := range info {
		runes := []rune(line.text)
		x := max(0, (m.width-len(runes))/2)
		// the text area (incl. a margin) covers the stars
		for j := -1; j <= len(runes); j++ {
			put(x+j, infoTop+i, ' ', line.style)
		}
		n := min(len(runes), revealed)
		revealed -= n
		for j, r := range runes[:n] {
			put(x+j, infoTop+i, r, line.style)
		}
		if n < len(runes) {
			put(x+n, infoTop+i, '█', accentStyle) // cursor
			break
		}
	}
	return renderAboutGrid(grid)
}

func (m *aboutModel) drawLogo(put func(int, int, rune, lipgloss.Style), letters []aboutLetter, logoW, top int) {
	left := (m.width - logoW) / 2
	start := -logoW // the letters start beyond the left edge
	// shadow first, so the letters cover it
	for pass := range 2 {
		for i, l := range letters {
			f := m.frame - i*aboutLetterDelay
			if f <= 0 {
				continue
			}
			p := min(1, float64(f)/aboutFlyFrames)
			fx := float64(start) + float64(left+l.x-start)*easeOutBack(p)
			x0 := int(math.Round(fx))
			for row, line := range l.glyph {
				for c, ch := range line {
					if ch != '#' {
						continue
					}
					x := x0 + c
					y := top + row + m.waveOffset(l.x+c)
					if pass == 0 {
						put(x+1, y+1, '░', aboutShadowStyle)
					} else {
						st := lipgloss.NewStyle().Foreground(m.gradientColor(l.x + c))
						put(x, y, '█', st)
					}
				}
			}
		}
	}
}

// drawCompactLogo is used when the block logo does not fit the width
func (m *aboutModel) drawCompactLogo(put func(int, int, rune, lipgloss.Style), top int) {
	runes := []rune(aboutLogoText)
	left := (m.width - len(runes)) / 2
	for i, r := range runes {
		f := m.frame - i*aboutLetterDelay
		if f <= 0 {
			continue
		}
		p := min(1, float64(f)/aboutFlyFrames)
		x := int(math.Round(float64(-len(runes)) + float64(left+i+len(runes))*easeOutBack(p)))
		st := lipgloss.NewStyle().Bold(true).Foreground(m.gradientColor(i * 4))
		put(x, top+m.waveOffset(i*4), r, st)
	}
}

type aboutLine struct {
	text  string
	style lipgloss.Style
}

func (m *aboutModel) infoLines() []aboutLine {
	lines := []aboutLine{
		{"a terminal UI for MQuery corpus search", boldStyle},
		{"", mutedStyle},
		{"concordances · frequencies · collocations · word lists · AI chat", mutedStyle},
	}
	if m.serverVersion != "" {
		lines = append(lines, aboutLine{fmt.Sprintf("connected to MQuery server v%s", m.serverVersion), mutedStyle})
	}
	return append(lines,
		aboutLine{"", mutedStyle},
		aboutLine{"github.com/tomachalek/mymquery · Apache License 2.0", accentStyle},
		aboutLine{"developed by Tomas & Claude", mutedStyle},
	)
}

// renderAboutGrid renders the cells (consecutive cells of the same
// style are rendered together to keep the output small)
func renderAboutGrid(grid [][]aboutCell) string {
	var b strings.Builder
	for y, row := range grid {
		if y > 0 {
			b.WriteByte('\n')
		}
		var run strings.Builder
		var runStyle *lipgloss.Style
		flush := func() {
			if run.Len() == 0 {
				return
			}
			if runStyle == nil {
				b.WriteString(run.String())
			} else {
				b.WriteString(runStyle.Render(run.String()))
			}
			run.Reset()
		}
		for _, c := range row {
			var st *lipgloss.Style
			r := ' '
			if c.set {
				st, r = &c.style, c.r
			}
			if !sameStyle(st, runStyle) {
				flush()
				runStyle = st
			}
			run.WriteRune(r)
		}
		flush()
	}
	return b.String()
}

func sameStyle(a, b *lipgloss.Style) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.GetForeground() == b.GetForeground() && a.GetBold() == b.GetBold()
}
