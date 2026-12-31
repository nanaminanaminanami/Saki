package ui

import (
	"os"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/xiongnemo/saki/internal/models"
)

// colorsEnv lets the program Saki runs inside hand over its own colors, as
// "accent=#c76b84,text=#e3c4cd". Names it leaves out keep the terminal's.
const colorsEnv = "SAKI_COLORS"

// themeColors names every color of the interface.
func themeColors() map[string]*tcell.Color {
	return map[string]*tcell.Color{
		"background": &uiBackground,
		"panel":      &uiPanel,
		"field":      &uiField,
		"border":     &uiBorder,
		"title":      &uiTitle,
		"label":      &uiLabel,
		"text":       &uiText,
		"muted":      &uiMuted,
		"accent":     &uiAccent,
		"danger":     &uiDanger,
	}
}

// applyColors picks the palette. Views copy colors when they are built, so this
// has to run before any of them exists.
func applyColors(setting, handedOver string) {
	if setting == models.ColorsSaki {
		uiBackground = tcell.ColorBlack
		uiPanel = tcell.GetColor("#101820")
		uiField = tcell.GetColor("#16202a")
		uiBorder = tcell.GetColor("#6ea8fe")
		uiTitle = tcell.GetColor("#cde8ff")
		uiLabel = tcell.GetColor("#8ee3ff")
		uiText = tcell.ColorWhite
		uiMuted = tcell.GetColor("#9aa8b4")
		uiAccent = tcell.GetColor("#00d1d1")
		uiDanger = tcell.GetColor("#ff5c75")
	} else {
		// The first 16 colors and the default ones are whatever the terminal's
		// own theme says they are.
		uiBackground = tcell.ColorDefault
		uiPanel = tcell.ColorDefault
		uiField = tcell.ColorGray
		uiBorder = tcell.ColorBlue
		uiTitle = tcell.ColorAqua
		uiLabel = tcell.ColorTeal
		uiText = tcell.ColorDefault
		uiMuted = tcell.ColorSilver
		uiAccent = tcell.ColorTeal
		uiDanger = tcell.ColorRed
		colors := themeColors()
		for _, part := range strings.Split(handedOver, ",") {
			name, value, _ := strings.Cut(part, "=")
			target := colors[strings.ToLower(strings.TrimSpace(name))]
			if color := tcell.GetColor(strings.TrimSpace(value)); target != nil && color != tcell.ColorDefault {
				*target = color
			}
		}
	}
	uiOnAccent = readableOn(uiAccent)
	uiOnTitle = readableOn(uiTitle)
}

// readableOn returns black or white, whichever reads better on background.
func readableOn(background tcell.Color) tcell.Color {
	if !background.IsRGB() {
		return tcell.ColorBlack
	}
	r, g, b := background.RGB()
	if r*299+g*587+b*114 < 110*1000 {
		return tcell.NewRGBColor(255, 255, 255)
	}
	return tcell.NewRGBColor(0, 0, 0)
}

func handedOverColors() string { return os.Getenv(colorsEnv) }
