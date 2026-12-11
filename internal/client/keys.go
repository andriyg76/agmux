package client

import "os"

// isCtrlBackslash is zmx's: Ctrl-\ as the first byte, or a Kitty CSI u or xterm modifyOtherKeys press of it
// anywhere in the read. Lock modifiers (caps, num) are tolerated; a Kitty release is not a press.
func isCtrlBackslash(b []byte) bool {
	if len(b) == 0 {
		return false
	}
	if b[0] == 0x1c {
		return true
	}
	for i := 0; i+1 < len(b); i++ {
		if b[i] != 0x1b || b[i+1] != '[' {
			continue
		}
		if kittyCtrlBackslash(b[i+2:]) || modifyOtherCtrlBackslash(b[i+2:]) {
			return true
		}
	}
	return false
}

const (
	keyBackslash = 0x5c
	modCtrl      = 0b100
)

// kittyCtrlBackslash parses CSI key[:alt...] ; mods[:event] [; text] u.
func kittyCtrlBackslash(b []byte) bool {
	pos := 0
	key, ok := decimal(b, &pos)
	if !ok {
		return false
	}
	for pos < len(b) && b[pos] == ':' {
		pos++
		decimal(b, &pos)
	}
	if pos >= len(b) || b[pos] != ';' {
		return false
	}
	pos++
	mods, ok := decimal(b, &pos)
	if !ok || mods < 1 {
		return false
	}
	event := uint32(1)
	if pos < len(b) && b[pos] == ':' {
		pos++
		if event, ok = decimal(b, &pos); !ok {
			return false
		}
	}
	if pos < len(b) && b[pos] == ';' {
		pos++
		for pos < len(b) && (b[pos] >= '0' && b[pos] <= '9' || b[pos] == ':') {
			pos++
		}
	}
	if pos >= len(b) || b[pos] != 'u' {
		return false
	}
	return key == keyBackslash && (mods-1)&0b111111 == modCtrl && event != 3
}

// modifyOtherCtrlBackslash parses CSI 27 ; mods ; key ~.
func modifyOtherCtrlBackslash(b []byte) bool {
	pos := 0
	if v, ok := decimal(b, &pos); !ok || v != 27 {
		return false
	}
	if pos >= len(b) || b[pos] != ';' {
		return false
	}
	pos++
	mods, ok := decimal(b, &pos)
	if !ok || mods < 1 || (mods-1)&0b111111 != modCtrl {
		return false
	}
	if pos >= len(b) || b[pos] != ';' {
		return false
	}
	pos++
	key, ok := decimal(b, &pos)
	return ok && key == keyBackslash && pos < len(b) && b[pos] == '~'
}

func decimal(b []byte, pos *int) (uint32, bool) {
	start := *pos
	var v uint32
	for *pos < len(b) && b[*pos] >= '0' && b[*pos] <= '9' {
		v = v*10 + uint32(b[*pos]-'0')
		*pos++
	}
	return v, *pos > start
}

func detachKeyDisabled() bool {
	_, set := os.LookupEnv("ZMX_NO_DETACH_KEY")
	return set
}
