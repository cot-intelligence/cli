package ui

import (
	"image/color"
	"os"

	"charm.land/fang/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/term"
)

type palette struct {
	accent, onAccent, alert, onAlert, text, dim, faint color.Color
	selection, surface, hairline                       color.Color
}

// Colors is what a terminal can show.
type Colors struct {
	// Light is set for a light background.
	Light bool
	// Few is set if the terminal cannot show every color.
	Few bool
}

// The logo looks the same on every background.
var (
	brandGround = lipgloss.Color("#0f5b3e")
	brandInk    = lipgloss.Color("#ffffff")
	brandDot    = lipgloss.Color("#c8f169")
	// brandGroundOfFew is the green closest to brandGround that does not turn
	// into teal among 256 colors.
	brandGroundOfFew = lipgloss.Color("#0f5b2f")
)

func newPalette(dark bool) palette {
	pick := lipgloss.LightDark(dark)
	c := lipgloss.Color
	return palette{
		accent:   pick(c("#0f5b3e"), c("#c8f169")),
		onAccent: pick(c("#ffffff"), c("#0a2a1e")),
		alert:    pick(c("#d93a3f"), c("#f2555a")),
		onAlert:  pick(c("#ffffff"), c("#1c0607")),
		text:     pick(c("#0c1a14"), c("#e9f0ea")),
		dim:      pick(c("#56615b"), c("#9ba69f")),
		faint:    pick(c("#7d8781"), c("#6b7770")),

		selection: pick(c("#d3e6da"), c("#17452f")),
		surface:   pick(c("#ecefe9"), c("#13261f")),
		hairline:  pick(c("#c3cbc5"), c("#33463d")),
	}
}

// HelpColors gives help pages and errors the same colors as everything else.
//
// It ignores the background that fang detected. Fang only asks when standard
// output is a terminal and otherwise assumes a light one, which makes an error
// unreadable on a dark terminal when only the output is piped.
func HelpColors(lipgloss.LightDarkFunc) fang.ColorScheme {
	dark := true
	for _, file := range []*os.File{os.Stdout, os.Stderr} {
		if term.IsTerminal(file.Fd()) {
			dark = lipgloss.HasDarkBackground(os.Stdin, file)
			break
		}
	}
	p := newPalette(dark)
	return fang.ColorScheme{
		Base: p.text, Title: p.text, Description: p.dim,
		Codeblock: p.surface,
		Program:   p.accent, Command: p.accent, Flag: p.accent,
		DimmedArgument: p.faint, Comment: p.faint, FlagDefault: p.faint, Dash: p.faint,
		QuotedString: p.text, Argument: p.text, Help: p.dim,
		ErrorHeader: [2]color.Color{p.onAlert, p.alert}, ErrorDetails: p.text,
	}
}
