package keychord

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gdamore/tcell/v3"
)

type KeySpec struct {
	Key tcell.Key
	Str string
	Mod tcell.ModMask
}

var (
	ErrInvalidKeyEvent = errors.New("error invalid key event")
)

type DecodedKey struct {
	Key tcell.Key     // special key
	Str string        // printable characters
	Mod tcell.ModMask // ctrl / alt / shift
}

// KeySpec returns the KeySpec for d.
func (d DecodedKey) KeySpec() KeySpec {
	return KeySpec{
		Key: d.Key,
		Str: d.Str,
		Mod: d.Mod,
	}
}

func Decode(s string) (DecodedKey, error) {
	var out DecodedKey
	if s == "" {
		return out, ErrInvalidKeyEvent
	}

	parts := strings.Split(s, "+")
	var keyPart string

	for _, p := range parts {
		pl := strings.ToLower(p)
		switch pl {
		case "ctrl":
			out.Mod |= tcell.ModCtrl
		case "alt":
			out.Mod |= tcell.ModAlt
		case "shift":
			out.Mod |= tcell.ModShift
		case "meta":
			out.Mod |= tcell.ModMeta
		default:
			keyPart = p
		}
	}

	if keyPart == "" {
		return out, ErrInvalidKeyEvent
	}

	// Specila Keys
	// "Delete", "Esc", ... see key.go in tcell/v3
	for k, name := range tcell.KeyNames {
		if strings.EqualFold(keyPart, name) {
			out.Key = k
			return out, nil
		}
	}

	// 0 	000 0000 	000 	0x00 	NUL ^@ 	Null
	//
	// 27 	001 1011 	033 	0x1b 	ESC	^[ 	Escape
	// 28 	001 1100 	034 	0x1c 	FS 	^\ 	File Separator
	// 29 	001 1101 	035 	0x1d 	GS 	^] 	Group Separator
	// 30 	001 1110 	036 	0x1e 	RS 	^^ 	Record Separator
	// 31 	001 1111 	037 	0x1f 	US 	^_ 	Unit Separator
	// 32 	010 0000 	040 	0x20 	SP 	^@	Space
	//
	// 33-47	! - /
	// 48-57	0-9		Number
	//
	// 127 	111 1111 	177 	0x7f 	DEL 	^? 	delete character

	// 2) printable: KeyRune
	if len(keyPart) == 1 {
		r := rune(keyPart[0])

		// Ctrl+A - Ctrl+Z, ^@, ^[, ^\, ^], ^^, ^_
		if out.Mod&tcell.ModCtrl != 0 {
			lower := unicode.ToLower(r)
			code := tcell.Key(r) - '@'
			if code == 27 { // ^[
				out = DecodedKey{Key: code}
				return out, nil
			}
			if code == 0 { // ^@ (^Space)
				out = DecodedKey{Key: 256, Str: " ", Mod: tcell.ModCtrl}
				return out, nil
			}
			if code >= 28 && code <= 31 { // ^\, ^], ^^, ^_ (^/)
				out = DecodedKey{Key: 256, Str: string(r), Mod: tcell.ModCtrl}
				return out, nil
			}
			if r == '`' {
				// Only a terminal with the kitty keyboard protocol tells it
				// from Ctrl+Space; the others send NUL for both.
				out.Key, out.Str = tcell.KeyRune, "`"
				return out, nil
			}
			if lower >= 'a' && lower <= 'z' {
				out.Key = tcell.Key(lower - 'a' + rune(tcell.KeyCtrlA))
				return out, nil
			}
			// Ctrl + non-ASCII → invalid
			// key: 0
			return out, ErrInvalidKeyEvent
		}

		// Rune: an ordinary character
		out.Key = tcell.KeyRune
		out.Str = keyPart
		return out, nil
	}

	// 3) a single Unicode character
	if utf8.RuneCountInString(keyPart) == 1 {
		out.Key = tcell.KeyRune
		out.Str = keyPart
		return out, nil
	}

	return out, ErrInvalidKeyEvent
}

type RootNode struct {
	root      *KeyNode
	current   *KeyNode
	keyStatus string
	keyEvent  func(tcell.EventKey) (string, KeyDispatchTransition) // for when a custom key event function is needed
}

var rootNodes []*RootNode

func ResetAllRootNodes() {
	for _, r := range rootNodes {
		r.Reset()
	}
}

// NewRootNode
func NewRootNode() *RootNode {
	key := newKeyNode()
	root := &RootNode{
		root:    key,
		current: key,
	}
	rootNodes = append(rootNodes, root)
	return root
}

func (r *RootNode) BindKeyEvent(f func(tcell.EventKey) (string, KeyDispatchTransition)) {
	r.keyEvent = f
}

// bindKeys registers action for the KeyStr sequence.
// action could be changed to return a DispatchResult to control async / blocking behavior.
func (r *RootNode) bindKeys(keyStrs []string, action KeyAction) error {
	if len(keyStrs) == 0 {
		return errors.New("empty key sequence")
	}
	node := r.root
	for i, ks := range keyStrs {
		k, err := Decode(ks)
		if err != nil {
			return fmt.Errorf("invalid key %q: %w", ks, err)
		}
		if node.Next == nil {
			node.Next = make(map[KeySpec]*KeyNode)
		}
		next, ok := node.Next[k.KeySpec()]
		if !ok {
			next = newKeyNode()
			node.Next[k.KeySpec()] = next
		}

		// Set KeyStr (only when created)
		if next.KeyStr == "" {
			next.KeyStr = ks
		}
		if i == len(keyStrs)-1 {
			next.Action = action
		}
		node = next
	}
	return nil
}

// InPrefix reports whether a key sequence has begun: the keys typed so far
// are the prefix of a binding, and the next key continues it.
func (r *RootNode) InPrefix() bool {
	return r.current != r.root
}

// Reset returns to the root node and clears the key status.
func (r *RootNode) Reset() {
	r.current = r.root
	r.keyStatus = ""
}

type KeyDispatchTransition int

const (
	DispatchNotFound           KeyDispatchTransition = iota // no matching key
	DispatchPrefix                                          // prefix key; waiting for the next input
	DispatchExecuted                                        // action executed
	DispatchInvalidAfterPrefix                              // invalid key after a prefix
)

func (r KeyDispatchTransition) String() string {
	switch r {
	case DispatchNotFound:
		return "DispatchNotFound"
	case DispatchPrefix:
		return "DispatchPrefix"
	case DispatchExecuted:
		return "DispatchExecuted"
	case DispatchInvalidAfterPrefix:
		return "DispatchInvalidAfterPrefix"
	default:
		return fmt.Sprintf("DispatchTransition(%d)", int(r))
	}
}

// normalizeAltEnter turns Ctrl+Alt+m into Alt+Enter.
//
// A terminal sends Alt+Enter as ESC CR (1b 0d), which it cannot tell apart
// from Ctrl+Alt+m. The input parser may report it as Alt+Ctrl with the key
// 'm' (or Ctrl-M), so it would never match a binding of "Alt+Enter".
func normalizeAltEnter(k KeySpec) KeySpec {
	const want = tcell.ModAlt | tcell.ModCtrl
	if k.Mod&want != want {
		return k
	}
	ctrlM := tcell.Key('m'-'a') + tcell.KeyCtrlA
	if k.Key == tcell.KeyEnter || k.Key == ctrlM ||
		(k.Key == tcell.KeyRune && (k.Str == "m" || k.Str == "M")) {
		return KeySpec{Key: tcell.KeyEnter, Mod: k.Mod &^ tcell.ModCtrl}
	}
	return k
}

// backspaceKey is the key that the name "Backspace" is bound to.
var backspaceKey = func() tcell.Key {
	d, _ := Decode("Backspace")
	return d.Key
}()

// normalizeAltBackspace makes the Backspace that comes with Alt match a
// binding of "Alt+Backspace".
//
// A terminal sends Alt+Backspace as ESC DEL (1b 7f), or ESC BS (1b 08). The
// input parser may report it with the key 127 (DEL) or 8 (Ctrl-H) instead of
// the Backspace key, or as Alt+Ctrl, so it would never match.
func normalizeAltBackspace(k KeySpec) KeySpec {
	if k.Mod&tcell.ModAlt == 0 {
		return k
	}

	switch {
	case k.Key == backspaceKey,
		k.Key == tcell.Key(127), // DEL
		k.Key == tcell.KeyCtrlH, // BS
		k.Key == tcell.KeyRune && (k.Str == "\x7f" || k.Str == "\b"):
		return KeySpec{Key: backspaceKey, Mod: k.Mod &^ tcell.ModCtrl}
	}
	return k
}

// Dispatch runs the key binding for the input event.
func (r *RootNode) Dispatch(ev tcell.EventKey) (string, KeyDispatchTransition) {
	// Absorb full-width ASCII characters and Japanese vowel preedit.
	// This adds an extra Enter input, but it may somewhat reduce stalls in the input flow.
	s := ev.Str()
	if len(s) > 2 {
		r, _ := utf8.DecodeRuneInString(s)
		s = string(NormalizeLocaleASCII(r))
	}
	k := normalizeAltBackspace(normalizeAltEnter(normalizeKittyCtrl(KeySpec{
		Key: ev.Key(),
		Str: s, // ev.Str(),
		Mod: ev.Modifiers(),
	})))

	if r.current == nil {
		r.current = r.root
	}

	// When a custom key event function is registered
	if r.keyEvent != nil {
		keyStr, dispatchResult := r.keyEvent(ev)
		switch dispatchResult {
		case DispatchExecuted:
			r.appendKeyStatus(&KeyNode{KeyStr: keyStr})
			s := r.keyStatus
			// Reset
			r.keyStatus = ""
			r.current = r.root
			return s, DispatchExecuted
		case DispatchPrefix:
			// The function waits for the next key of a sequence of its own
			// (a viewer's keymap of its own, at the Esc of Esc w): it is
			// passed on as a prefix, so that the dispatch layers wait too
			// and do not reset the keymaps (ResetAllRootNodes) before the
			// next key. keyStr is the sequence so far.
			return keyStr, DispatchPrefix
		}
	}

	node, ok := r.current.Next[k]
	if !ok {
		// Keys with a modifier or without a character that nothing is bound to:
		// the log shows what the terminal really sent.
		/*
			if k.Key != tcell.KeyRune || k.Mod != 0 {
				slog.Debug("key not bound",
					"key", int(k.Key), "name", tcell.KeyNames[k.Key],
					"mod", int(k.Mod), "str", k.Str)
			}
		*/

		// Reset the state if the key does not exist
		result := DispatchNotFound
		if r.current != r.root {
			// the key did not exist partway through a sequence
			result = DispatchInvalidAfterPrefix
		}
		// Reset the state
		r.keyStatus = ""
		r.current = r.root
		return r.keyStatus, result
	}

	if node.Action != nil {
		res := node.Action()

		if res == DispatchExecuted {
			r.Reset()
		}
		return r.keyStatus, res
	}

	if len(node.Next) > 0 {
		// Prefix key → wait for the next input
		r.current = node
		r.appendKeyStatus(node)
		return r.keyStatus, DispatchPrefix
	}

	// Unreachable, but kept as a safeguard
	r.keyStatus = ""
	r.current = r.root
	return r.keyStatus, DispatchNotFound
}

func (r *RootNode) appendKeyStatus(n *KeyNode) {
	if r.keyStatus != "" {
		r.keyStatus += " "
	}
	r.keyStatus += formatMods(n.KeyStr)
}

func (r *RootNode) Candidates() []string {
	if r.current == nil || r.current.Next == nil {
		return nil
	}

	out := make([]string, 0, len(r.current.Next))
	for _, node := range r.current.Next {
		out = append(out, formatMods(node.KeyStr))
	}
	sort.Strings(out)
	return out
}

type binder struct {
	root *RootNode
	keys []string
}

// Bind registers an action for a single key or a key sequence.
func (r *RootNode) Bind(keys ...string) *binder {
	return &binder{root: r, keys: keys}
}

func (b *binder) Do(fn func()) error {
	return b.root.bindKeys(b.keys, func() KeyDispatchTransition {
		fn()
		return DispatchExecuted
	})
}

// Non-blocking / pass-through
func (b *binder) DoAlso(fn func()) error {
	return b.root.bindKeys(b.keys, func() KeyDispatchTransition {
		fn()
		return DispatchNotFound
	})
}

type KeyAction func() KeyDispatchTransition

type KeyNode struct {
	Next   map[KeySpec]*KeyNode
	Action KeyAction
	KeyStr string
}

// newKeyNode creates a KeyNode.
func newKeyNode() *KeyNode {
	return &KeyNode{
		Next: make(map[KeySpec]*KeyNode),
	}
}

func formatMods(s string) string {
	repls := []struct {
		from string
		to   string
	}{
		{"ctrl+", "C-"},
		{"alt+", "M-"},
		{"shift+", "S-"},
		{"meta+", "Meta-"}, // adjust here to use "M-" instead
	}

	ls := strings.ToLower(s)
	for _, r := range repls {
		if strings.HasPrefix(ls, r.from) {
			return r.to + s[len(r.from):]
		}
	}
	return s
}
