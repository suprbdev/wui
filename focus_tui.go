//go:build !js

package wui

// tuiFocusManager is the terminal's focus ring over the focusable
// element IDs of the current view, used because the terminal has no
// native tab order. Focus is held by ID, not position: when the view
// changes, focus stays on the same control wherever it moved, and is
// cleared when that control leaves the view rather than sliding onto
// whatever took its place.
type tuiFocusManager struct {
	ids     []string
	focused string
}

func newTUIFocusManager() *tuiFocusManager {
	return &tuiFocusManager{}
}

// SetIDs replaces the ring with the current view's focusable IDs,
// clearing focus if the focused control is no longer among them.
func (m *tuiFocusManager) SetIDs(ids []string) {
	m.ids = ids
	if m.focused != "" && m.index() < 0 {
		m.focused = ""
	}
}

// index returns the position of the focused ID in the ring, or -1.
func (m *tuiFocusManager) index() int {
	if m.focused == "" {
		return -1
	}
	for i, id := range m.ids {
		if id == m.focused {
			return i
		}
	}
	return -1
}

// Next moves focus to the following control, wrapping around; with
// nothing focused it moves to the first.
func (m *tuiFocusManager) Next() {
	if len(m.ids) == 0 {
		return
	}
	m.focused = m.ids[(m.index()+1)%len(m.ids)]
}

// Prev moves focus to the preceding control, wrapping around; with
// nothing focused it moves to the last.
func (m *tuiFocusManager) Prev() {
	if len(m.ids) == 0 {
		return
	}
	i := m.index()
	if i <= 0 {
		i = len(m.ids)
	}
	m.focused = m.ids[i-1]
}

// Focus moves focus to the given ID, if present in the ring.
// Unknown IDs leave focus unchanged.
func (m *tuiFocusManager) Focus(id string) {
	for _, v := range m.ids {
		if v == id {
			m.focused = id
			return
		}
	}
}

// Blur clears focus entirely; the next Next() starts from the first
// element again.
func (m *tuiFocusManager) Blur() {
	m.focused = ""
}

// FocusedID returns the focused control's ID, or "" when nothing is
// focused.
func (m *tuiFocusManager) FocusedID() string {
	return m.focused
}
