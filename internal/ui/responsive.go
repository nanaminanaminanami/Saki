package ui

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

const (
	queuePanelWidth = 36
	controlsHeight  = 4
	// Narrower than this, content and queue take turns instead of sharing.
	sideBySideMinWidth = 84
	// Lower than this, the Controls box gives its lines to the content.
	controlsMinHeight = 26
	// Lower than this, the player shows the track and its progress only.
	fullStatusMinHeight = 16
)

// fittedBox centers item at its preferred size, or smaller where the screen is.
type fittedBox struct {
	*tview.Flex
	column        *tview.Flex
	item          tview.Primitive
	width, height int
}

func center(item tview.Primitive, width, height int) tview.Primitive {
	column := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(nil, 0, 1, false).
		AddItem(item, height, 0, true).
		AddItem(nil, 0, 1, false)
	return &fittedBox{
		Flex: tview.NewFlex().
			AddItem(nil, 0, 1, false).
			AddItem(column, width, 0, true).
			AddItem(nil, 0, 1, false),
		column: column,
		item:   item,
		width:  width,
		height: height,
	}
}

func (b *fittedBox) Draw(screen tcell.Screen) {
	_, _, width, height := b.GetRect()
	b.Flex.ResizeItem(b.column, max(1, min(b.width, width)), 0)
	b.column.ResizeItem(b.item, max(1, min(b.height, height)), 0)
	b.Flex.Draw(screen)
}

// mainLayout is the main screen: content with the player below it, and the
// queue beside them where there is room.
type mainLayout struct {
	*tview.Flex
	app         *App
	left, right tview.Primitive
	column      *tview.Flex
}

func newMainLayout(app *App, left *tview.Flex, right tview.Primitive) *mainLayout {
	return &mainLayout{
		Flex: tview.NewFlex().
			AddItem(left, 0, 1, true).
			AddItem(right, queuePanelWidth, 0, false),
		app:    app,
		left:   left,
		right:  right,
		column: left,
	}
}

func (l *mainLayout) Draw(screen tcell.Screen) {
	x, y, width, height := l.GetRect()
	controls, status := controlsHeight, playingPanelHeight
	if height < controlsMinHeight {
		controls = 0
	}
	if height < fullStatusMinHeight {
		status = playingPanelHeight - 1
	}
	l.column.ResizeItem(l.app.help, controls, 0)
	l.column.ResizeItem(l.app.status, status, 0)
	if width >= sideBySideMinWidth {
		l.Flex.Draw(screen)
		return
	}
	if l.app.focusTarget == appFocusQueue {
		// Out of sight must also mean out of reach of the mouse.
		l.left.SetRect(x, y, 0, 0)
		for _, list := range l.app.contentMouseLists {
			list.SetRect(x, y, 0, 0)
		}
		l.right.SetRect(x, y, width, height)
		l.right.Draw(screen)
		return
	}
	l.right.SetRect(x, y, 0, 0)
	l.app.queue.SetRect(x, y, 0, 0)
	l.left.SetRect(x, y, width, height)
	l.left.Draw(screen)
}
