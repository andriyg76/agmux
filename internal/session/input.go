package session

import "bytes"

// Ports of zmx's input classifiers (util.isLeaderUse, terminal.isUserInput). Both must agree with zmx byte for
// byte: they decide leadership, which a client of either daemon observes through Role and the pty size.

type kittyKey struct {
	eventType int
	consumed  int
}

func decimal(b []byte, pos *int) (int, bool) {
	start, v := *pos, 0
	for *pos < len(b) && b[*pos] >= '0' && b[*pos] <= '9' {
		v = v*10 + int(b[*pos]-'0')
		*pos++
	}
	return v, *pos > start
}

// parseKittyCsiU reads `key[:alt...];mods[:event][;text]u` after ESC [.
func parseKittyCsiU(b []byte) (kittyKey, bool) {
	pos := 0
	if _, ok := decimal(b, &pos); !ok {
		return kittyKey{}, false
	}
	for pos < len(b) && b[pos] == ':' {
		pos++
		decimal(b, &pos)
	}
	if pos >= len(b) || b[pos] != ';' {
		return kittyKey{}, false
	}
	pos++
	mods, ok := decimal(b, &pos)
	if !ok || mods < 1 {
		return kittyKey{}, false
	}
	event := 1
	if pos < len(b) && b[pos] == ':' {
		pos++
		if event, ok = decimal(b, &pos); !ok {
			return kittyKey{}, false
		}
	}
	if pos < len(b) && b[pos] == ';' {
		pos++
		for pos < len(b) && (b[pos] >= '0' && b[pos] <= '9' || b[pos] == ':') {
			pos++
		}
	}
	if pos >= len(b) || b[pos] != 'u' {
		return kittyKey{}, false
	}
	return kittyKey{eventType: event, consumed: pos + 1}, true
}

// isLeaderUse: input a person at the leading terminal produced, as opposed to that terminal's replies.
// A sequence cut off at the end counts, so an unreadable tail never hands the lead away.
func isLeaderUse(p []byte) bool {
	for i := 0; i < len(p); {
		if p[i] != 0x1b || i+1 == len(p) {
			return true
		}
		switch p[i+1] {
		case '[':
			if k, ok := parseKittyCsiU(p[i+2:]); ok {
				if k.eventType != 3 {
					return true
				}
				i += 2 + k.consumed
				continue
			}
			use, n, ok := csiUse(p[i+2:])
			if !ok || use {
				return true
			}
			i += 2 + n
		case ']', 'P', '_', '^', 'X':
			if bytes.HasPrefix(p[i+1:], []byte("]5522;")) {
				return true
			}
			end, ok := stringEnd(p, i+2)
			if !ok {
				return true
			}
			i = end
		default:
			return true
		}
	}
	return false
}

func csiUse(b []byte) (use bool, consumed int, ok bool) {
	if len(b) > 0 && b[0] == 'M' {
		if len(b) < 4 {
			return false, 0, false
		}
		cb := b[1] - 32
		return cb&32 == 0 && cb&3 != 3, 4, true
	}
	end, intermediate := 0, false
	for end < len(b) && b[end] >= 0x20 && b[end] <= 0x3f {
		if b[end] <= 0x2f {
			intermediate = true
		}
		end++
	}
	if end == len(b) || b[end] < 0x40 || b[end] > 0x7e {
		return false, 0, false
	}
	final, consumed := b[end], end+1
	if end > 0 && b[0] == '<' {
		pos := 1
		button, okb := decimal(b, &pos)
		if !okb {
			button = 32
		}
		return final == 'M' && button&32 == 0, consumed, true
	}
	if intermediate || (end > 0 && b[0] >= 0x3c) {
		return false, consumed, true
	}
	return bytes.IndexByte([]byte("ABCDEFHPQSZu~"), final) >= 0, consumed, true
}

func stringEnd(p []byte, from int) (int, bool) {
	for i := from; i < len(p); i++ {
		if p[i] == 0x07 {
			return i + 1, true
		}
		if p[i] == 0x1b && i+1 < len(p) && p[i+1] == '\\' {
			return i + 2, true
		}
	}
	return 0, false
}

// isUserInput: whether an unmanaged client's input is typing that takes the lead. Terminal replies must not
// count, or a passive viewer answering a broadcast query would take the lead and resize the session.
func isUserInput(p []byte) bool {
	const (
		ground = iota
		escape
		csi
		str // OSC, DCS, SOS, PM, APC: skipped to BEL or ST
		strEsc
	)
	state := ground
	var inter []byte
	params := 0
	sawParam := false
	for i := 0; i < len(p); i++ {
		b := p[i]
		if state == ground && b == 0x1b && i+2 < len(p) && p[i+1] == '[' {
			if k, ok := parseKittyCsiU(p[i+2:]); ok {
				if k.eventType != 3 {
					return true
				}
				i += 1 + k.consumed
				continue
			}
		}
		switch state {
		case str:
			switch b {
			case 0x07:
				state = ground
			case 0x1b:
				state = strEsc
			}
			continue
		case strEsc:
			state = ground
			if b != '\\' {
				state = str
			}
			continue
		}
		if b == 0x1b {
			state = escape
			continue
		}
		if b < 0x20 || b == 0x7f {
			if b == 0x0d || b == 0x0a || b == 0x09 || b == 0x08 {
				return true
			}
			continue
		}
		switch state {
		case ground:
			return true
		case escape:
			switch b {
			case '[':
				state, inter, params, sawParam = csi, inter[:0], 0, false
			case ']', 'P', 'X', '^', '_':
				state = str
			default:
				if b < 0x30 { // intermediate: the final byte follows
					continue
				}
				state = ground
			}
		case csi:
			switch {
			case b >= '0' && b <= '9':
				sawParam = true
			case b == ';' || b == ':':
				params++
				sawParam = true
			case b >= 0x3c && b <= 0x3f || b >= 0x20 && b <= 0x2f:
				inter = append(inter, b)
			case b >= 0x40 && b <= 0x7e:
				state = ground
				if sawParam {
					params++
				}
				if bytes.ContainsAny(inter, "?>=<") {
					continue
				}
				if b == 'u' || b == '~' {
					return true
				}
				if b >= 'A' && b <= 'D' && params > 1 {
					return true
				}
				if b == 'M' || b == 'I' || b == 'O' {
					return false
				}
			}
		}
	}
	return false
}
