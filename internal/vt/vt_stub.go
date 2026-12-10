//go:build !ghosttyvt

package vt

// Terminal without libghostty-vt keeps no screen: Replay is empty and Feed answers nothing.
// Backend names the screen implementation in `agmux version`.
const Backend = "none (built without -tags ghosttyvt)"

type Terminal struct{ cols, rows int }

func New(cols, rows int) *Terminal                 { return &Terminal{cols, rows} }
func (t *Terminal) Feed(p []byte) (replies []byte) { return nil }
func (t *Terminal) Resize(cols, rows int)          { t.cols, t.rows = cols, rows }
func (t *Terminal) Replay() []byte                 { return nil }
func (t *Terminal) ScreenText(all bool) string     { return "" }
func (t *Terminal) Cursor() Cursor                 { return Cursor{} }
func (t *Terminal) Alternate() bool                { return false }
func (t *Terminal) Close()                         {}

func (t *Terminal) Size() (cols, rows int)      { return t.cols, t.rows }
func (t *Terminal) History(format uint8) []byte { return nil }

// EncodeTyped passes text through, CR as typed: without a terminal there is no keyboard mode to honour.
func (t *Terminal) EncodeTyped(typed []byte) ([]byte, error) {
	return append([]byte(nil), typed...), nil
}

func (t *Terminal) Pwd() string { return "" }
