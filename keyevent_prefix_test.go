package keychord

import (
	"testing"

	"github.com/gdamore/tcell/v3"
)

// A key event function that waits for the next key of a sequence of its own
// (a viewer's keymap) passes the prefix on, and gets the next key.
func TestKeyEventPrefixIsPassedOn(t *testing.T) {
	view := NewRootNode()
	copied := 0
	if err := view.Bind("Esc", "w").Do(func() { copied++ }); err != nil {
		t.Fatal(err)
	}
	root := NewRootNode()
	root.BindKeyEvent(func(ev tcell.EventKey) (string, KeyDispatchTransition) {
		s, res := view.Dispatch(ev)
		if res == DispatchPrefix {
			return s, DispatchPrefix
		}
		return "", DispatchExecuted
	})

	s, res := root.Dispatch(*tcell.NewEventKey(tcell.KeyEscape, "", tcell.ModNone))
	if res != DispatchPrefix || s != "Esc" {
		t.Fatalf("Esc: %q %v", s, res)
	}
	if _, res := root.Dispatch(*tcell.NewEventKey(tcell.KeyRune, "w", tcell.ModNone)); res != DispatchExecuted || copied != 1 {
		t.Fatalf("w: %v, copied %d", res, copied)
	}
	// ResetAllRootNodes between the keys (what the key layers do after an
	// executed key) is what lost the sequence: it is not done after a prefix,
	// and done, it does lose it.
	root.Dispatch(*tcell.NewEventKey(tcell.KeyEscape, "", tcell.ModNone))
	ResetAllRootNodes()
	root.Dispatch(*tcell.NewEventKey(tcell.KeyRune, "w", tcell.ModNone))
	if copied != 1 {
		t.Fatal("the sequence survived a reset")
	}
}
