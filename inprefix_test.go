package keychord

import (
	"testing"

	"github.com/gdamore/tcell/v3"
)

func TestInPrefix(t *testing.T) {
	r := NewRootNode()
	done := false
	r.Bind("Esc", "t").Do(func() { done = true })

	if r.InPrefix() {
		t.Fatal("in prefix before any key")
	}
	if _, res := r.Dispatch(*tcell.NewEventKey(tcell.KeyEscape, "", tcell.ModNone)); res != DispatchPrefix {
		t.Fatalf("Esc: %v", res)
	}
	if !r.InPrefix() {
		t.Fatal("not in prefix after Esc")
	}
	if _, res := r.Dispatch(*tcell.NewEventKey(tcell.KeyRune, "t", tcell.ModNone)); res != DispatchExecuted || !done {
		t.Fatalf("t: %v", res)
	}
	if r.InPrefix() {
		t.Fatal("in prefix after the binding ran")
	}
}
