package ui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// wordmark is cot's logo, "cot." in heavy italics, drawn by hand for the coarse
// grid of a terminal. A character covers two columns and two rows of it. The
// letters are "#", and the full stop, which has its own color, is "o".
const wordmark = `
............................#####...
............................####....
....######......######...#########..
..####..###...####..####...#####....
.####........####...####...####.....
.####........####...####..#####.....
.####....#...####..####...####...ooo
...######......######......#####.ooo`

const (
	// logoWidth and logoHeight are the size of the tile in characters.
	logoWidth  = 22
	logoHeight = 5
)

// quadrants holds the character for each way to fill a two by two block: 1 is
// the upper left, 2 the upper right, 4 the lower left and 8 the lower right.
// Unlike finer blocks, these are in every terminal font.
var quadrants = [16]string{" ", "▘", "▝", "▀", "▖", "▌", "▞", "▛", "▗", "▚", "▐", "▜", "▄", "▙", "▟", "█"}

// logo returns the lines of the logo: the wordmark on a tile with cut corners.
func (s *Screen) logo() []string {
	grid := strings.Split(strings.TrimPrefix(wordmark, "\n"), "\n")
	at := func(x, y int) byte {
		// The wordmark sits in the middle of the tile.
		x, y = x-(2*logoWidth-len(grid[0]))/2, y-(2*logoHeight-len(grid))/2
		if y < 0 || y >= len(grid) || x < 0 || x >= len(grid[0]) {
			return '.'
		}
		return grid[y][x]
	}
	corners := map[[2]int]int{{0, 0}: 14, {logoWidth - 1, 0}: 13, {0, logoHeight - 1}: 11, {logoWidth - 1, logoHeight - 1}: 7}

	lines := make([]string, logoHeight)
	for row := range lines {
		var b strings.Builder
		for col := range logoWidth {
			if fill, ok := corners[[2]int{col, row}]; ok {
				b.WriteString(s.tileEdge.Render(quadrants[fill]))
				continue
			}
			fill, style := 0, s.tile
			for i := range 4 {
				switch at(2*col+i%2, 2*row+i/2) {
				case '#':
					fill |= 1 << i
				case 'o':
					fill |= 1 << i
					style = s.tileDot
				}
			}
			b.WriteString(style.Render(quadrants[fill]))
		}
		lines[row] = b.String()
	}
	return lines
}

// badge is the logo in a single line.
func (s *Screen) badge() string {
	return s.tile.Render(" ") + s.tile.Bold(true).Italic(true).Render("cot") + s.tileDot.Bold(true).Render(".") + s.tile.Render(" ")
}

// Masthead is the top of a screen: the logo, and what the screen is about.
type Masthead struct {
	Title string
	// Done of Total is drawn as a meter, if there is a total.
	Done, Total int
	About       string
}

const (
	website    = "cot.run"
	meterWidth = 24
	// logoGap is the space between the logo and the text beside it.
	logoGap = 3
	// minBesideLogo is the least room for text beside the logo.
	minBesideLogo = 34
)

// Masthead adds a masthead. The logo is only drawn large if that is asked for
// and there is room.
func (s *Screen) Masthead(m Masthead, large bool) {
	room := s.width - logoWidth - logoGap
	if !large || room < minBesideLogo {
		left, right := s.title.Render(m.Title), s.dim.Render(m.About)
		// In a single line, the website is the first to go.
		if with := s.site() + "   " + left; s.terminal && lipgloss.Width(s.badge()+with+right)+4 <= s.width {
			left = with
		}
		s.split(s.badge()+"  "+left, right)
		return
	}
	text := []string{s.title.Render(Cut(m.Title, room))}
	if m.Total > 0 {
		text = append(text, s.meter(m.Done, m.Total, min(meterWidth, room)))
	}
	// It gets every line that is free above the website.
	about := strings.Split(ansi.Wordwrap(m.About, room, ""), "\n")
	if free := logoHeight - 1 - len(text); len(about) > free {
		about = append(about[:free-1], strings.Join(about[free-1:], " "))
	}
	for _, line := range about {
		text = append(text, s.dim.Render(Cut(line, room)))
	}
	for len(text) < logoHeight-1 {
		text = append(text, "")
	}
	text = append(text, s.site())
	for i, line := range s.logo() {
		s.line(0, line+strings.Repeat(" ", logoGap)+text[i])
	}
}

// site is the address of the website, which many terminals let people click.
func (s *Screen) site() string {
	return s.command.Hyperlink("https://" + website).Render(website)
}

// meter draws two weights of line, so that it reads without color too.
func (s *Screen) meter(done, total, width int) string {
	full := done * width / total
	if done > 0 {
		full = max(1, full)
	}
	return s.command.Render(strings.Repeat("━", full)) + s.faint.Render(strings.Repeat("─", width-full))
}

// split adds a line with text at both ends, or two lines if it does not fit.
func (s *Screen) split(left, right string) {
	gap := s.width - lipgloss.Width(left) - lipgloss.Width(right)
	switch {
	case lipgloss.Width(left) > s.width:
		s.line(0, ansi.Truncate(left, s.width, "…"))
		s.split(right, "")
	case right == "":
		s.line(0, left)
	case gap < 2:
		s.line(0, left)
		s.line(0, right)
	default:
		s.line(0, left+strings.Repeat(" ", gap)+right)
	}
}
