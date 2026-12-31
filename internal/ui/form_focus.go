package ui

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

const focusMarker = '▶'

// showFormFocus makes the form item that takes the keys stand out: a marker and
// a bold label, and the field in the accent color. tview gives all items of a
// form the same colors on every draw, so the difference is made while drawing.
func showFormFocus(form *tview.Form) {
	labelWidth := 0
	for i := 0; i < form.GetFormItemCount(); i++ {
		labelWidth = max(labelWidth, tview.TaggedStringWidth(form.GetFormItem(i).GetLabel())+1)
	}
	for i := 0; i < form.GetFormItemCount(); i++ {
		switch item := form.GetFormItem(i).(type) {
		case *tview.InputField:
			preferred := item.GetFieldWidth()
			item.SetDrawFunc(func(screen tcell.Screen, x, y, width, height int) (int, int, int, int) {
				label := tcell.StyleDefault.Foreground(uiLabel).Background(uiBackground)
				field := tcell.StyleDefault.Foreground(uiText).Background(uiField)
				placeholder := tcell.StyleDefault.Foreground(uiMuted).Background(uiField)
				if item.HasFocus() {
					label = label.Foreground(uiTitle).Bold(true)
					field = field.Foreground(uiOnAccent).Background(uiAccent)
					placeholder = field
					drawFocusMarker(screen, x, y)
				}
				// tview draws a field at its full width even over the border.
				if room := width - labelWidth; preferred > 0 {
					item.SetFieldWidth(max(1, min(preferred, room)))
				}
				item.SetLabelStyle(label)
				item.SetFieldStyle(field)
				item.SetPlaceholderStyle(placeholder)
				return x, y, width, height
			})
		case *tview.DropDown:
			item.SetDrawFunc(func(screen tcell.Screen, x, y, width, height int) (int, int, int, int) {
				if item.HasFocus() {
					item.SetLabelStyle(tcell.StyleDefault.Foreground(uiTitle).Background(uiBackground).Bold(true))
					drawFocusMarker(screen, x, y)
				} else {
					item.SetLabelStyle(tcell.StyleDefault.Foreground(uiLabel).Background(uiBackground))
				}
				return x, y, width, height
			})
		}
	}
	form.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		return formArrowKey(form, event)
	})
}

// drawFocusMarker writes into the empty column between border and label.
func drawFocusMarker(screen tcell.Screen, x, y int) {
	if x < 1 {
		return
	}
	screen.SetContent(x-1, y, focusMarker, nil, tcell.StyleDefault.Foreground(uiAccent).Background(uiBackground))
}

// formArrowKey lets up and down move between items, like tab does. A dropdown
// that is alone in its form keeps them, since they open its list there.
func formArrowKey(form *tview.Form, event *tcell.EventKey) *tcell.EventKey {
	key := event.Key()
	itemIndex, buttonIndex := form.GetFocusedItemIndex()
	if itemIndex >= 0 {
		if list, ok := form.GetFormItem(itemIndex).(*tview.DropDown); ok && (list.IsOpen() || form.GetFormItemCount() == 1) {
			return event
		}
	}
	switch {
	case key == tcell.KeyDown, key == tcell.KeyRight && buttonIndex >= 0:
		return tcell.NewEventKey(tcell.KeyTab, 0, tcell.ModNone)
	case key == tcell.KeyUp, key == tcell.KeyLeft && buttonIndex >= 0:
		return tcell.NewEventKey(tcell.KeyBacktab, 0, tcell.ModNone)
	}
	return event
}
