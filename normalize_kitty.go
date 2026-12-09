package keychord

import "github.com/gdamore/tcell/v3"

// The keys of Ctrl + a symbol under the kitty keyboard protocol.
//
// tcell turns on the kitty keyboard protocol (ESC [ = 1 u: "disambiguate")
// when the terminal answers its query (kitty, and the other terminals that
// have the protocol). A key with Ctrl then comes as the key and its
// modifiers (ESC [ 47 ; 5 u for Ctrl+/), not as the control code a legacy
// terminal sends (0x1f). tcell reports it as Ctrl + the character ("/"),
// which does not match a binding written for the control code ("Ctrl+_"),
// so Ctrl+/ did nothing in kitty.
//
// normalizeKittyCtrl turns those keys back into what the legacy terminal
// would have sent, which is what Decode gives for the names of the bindings:
//
//	Ctrl+/  Ctrl+Shift+-  Ctrl+_   ->  Ctrl+_      (0x1f, undo)
//	Ctrl+Shift+6  Ctrl+^           ->  Ctrl+^      (0x1e)
//	Ctrl+Shift+2  Ctrl+@           ->  Ctrl+Space  (0x00, set mark)
//	Ctrl+[                         ->  Esc         (0x1b)
//
// Alt is kept (Ctrl+Alt+/ is Alt + Ctrl+_, as ESC 0x1f is); Shift is part of
// the character and is dropped. Ctrl+\ and Ctrl+] already come in the form of
// the legacy keys. Ctrl+I, Ctrl+M and the like are left as they are: telling
// them from Tab and Enter is what the protocol is for.
func normalizeKittyCtrl(k KeySpec) KeySpec {
	if k.Key != tcell.KeyRune || k.Mod&tcell.ModCtrl == 0 {
		return k
	}
	shift := k.Mod&tcell.ModShift != 0
	mod := k.Mod &^ tcell.ModShift

	switch {
	case k.Str == "/" && !shift, k.Str == "-" && shift, k.Str == "_":
		return KeySpec{Key: tcell.KeyRune, Str: "_", Mod: mod}
	case k.Str == "6" && shift, k.Str == "^":
		return KeySpec{Key: tcell.KeyRune, Str: "^", Mod: mod}
	case k.Str == "2" && shift, k.Str == "@":
		return KeySpec{Key: tcell.KeyRune, Str: " ", Mod: mod}
	case k.Str == "[" && !shift:
		return KeySpec{Key: tcell.KeyEscape, Mod: mod &^ tcell.ModCtrl}
	}
	return k
}

// NormalizeEvent returns ev with the normalization of the bindings applied
// to its key (normalizeKittyCtrl): the event that a legacy terminal would
// have given. The editor calls it where a key enters the dispatch, so that
// the handlers that look at the event itself (BindKeyEvent) see the same key
// as the bindings. An event that needs no change is returned as it is.
func NormalizeEvent(ev tcell.EventKey) tcell.EventKey {
	in := KeySpec{Key: ev.Key(), Str: ev.Str(), Mod: ev.Modifiers()}
	out := normalizeKittyCtrl(in)
	if out == in {
		return ev
	}
	return *tcell.NewEventKey(out.Key, out.Str, out.Mod)
}
