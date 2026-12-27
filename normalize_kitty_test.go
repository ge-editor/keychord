package keychord

import (
	"testing"

	"github.com/gdamore/tcell/v3"
)

func TestNormalizeKittyCtrl(t *testing.T) {
	spec := func(name string) KeySpec {
		d, err := Decode(name)
		if err != nil {
			t.Fatalf("Decode(%q): %v", name, err)
		}
		return d.KeySpec()
	}
	rune_ := func(s string, mod tcell.ModMask) KeySpec {
		return KeySpec{Key: tcell.KeyRune, Str: s, Mod: mod}
	}
	ctrl, shift, alt := tcell.ModCtrl, tcell.ModShift, tcell.ModAlt

	for _, c := range []struct {
		in   KeySpec
		want KeySpec
	}{
		{rune_("`", ctrl), spec("Ctrl+`")},
{rune_("/", ctrl), spec("Ctrl+_")},
		{rune_("-", ctrl|shift), spec("Ctrl+_")},
		{rune_("_", ctrl|shift), spec("Ctrl+_")},
		{rune_("/", ctrl|alt), rune_("_", ctrl|alt)}, // Alt is kept
		{rune_("6", ctrl|shift), spec("Ctrl+^")},
		{rune_("2", ctrl|shift), spec("Ctrl+@")},
		{rune_("@", ctrl), spec("Ctrl+@")},
		{rune_("[", ctrl), KeySpec{Key: tcell.KeyEscape}},
		// Left as they are.
		{rune_("\\", ctrl), spec("Ctrl+\\")},
		{rune_("]", ctrl), spec("Ctrl+]")},
		{rune_("/", 0), rune_("/", 0)},
		{rune_("-", ctrl), rune_("-", ctrl)},
		{rune_("?", ctrl|shift), rune_("?", ctrl|shift)},
		{spec("Ctrl+A"), spec("Ctrl+A")},
		{spec("Ctrl+_"), spec("Ctrl+_")}, // the legacy 0x1f
	} {
		if got := normalizeKittyCtrl(c.in); got != c.want {
			t.Errorf("normalizeKittyCtrl(%+v) = %+v, want %+v", c.in, got, c.want)
		}
	}
}

// TestKittyCtrlSlashDispatch: the key that kitty sends for Ctrl+/ runs the
// binding of "Ctrl+_".
func TestKittyCtrlSlashDispatch(t *testing.T) {
	r := NewRootNode()
	undone := false
	if err := r.Bind("Ctrl+_").Do(func() { undone = true }); err != nil {
		t.Fatal(err)
	}
	ev := *tcell.NewEventKey(tcell.KeyRune, "/", tcell.ModCtrl)
	if _, res := r.Dispatch(ev); res != DispatchExecuted || !undone {
		t.Fatalf("Ctrl+/ (kitty): res=%v undone=%v", res, undone)
	}

	n := NormalizeEvent(ev)
	if n.Key() != tcell.KeyRune || n.Str() != "_" || n.Modifiers() != tcell.ModCtrl {
		t.Errorf("NormalizeEvent = %v %q %v", n.Key(), n.Str(), n.Modifiers())
	}
}
