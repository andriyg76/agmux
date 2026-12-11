package gen

import (
	"cmp"
	"strconv"
	"strings"
)

// Version is this binary's, set at build time: -ldflags "-X github.com/andriyg76/agmux/internal/gen.Version=1.2.3".
var Version = "0.0.0-dev"

// Compare orders versions as dotted numbers, a pre-release ("1.2.0-pre1", "0.0.0-dev") below its release, and
// pre-releases by their text with digit runs compared as numbers, so pre10 follows pre9. Only a strictly newer
// generation demotes the active one, so two builds of one version never flip the role.
func Compare(a, b string) int {
	ac, apre, _ := strings.Cut(a, "-")
	bc, bpre, _ := strings.Cut(b, "-")
	as, bs := strings.Split(ac, "."), strings.Split(bc, ".")
	for i := 0; i < len(as) || i < len(bs); i++ {
		x, y := num(as, i), num(bs, i)
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	switch {
	case apre == bpre:
		return 0
	case apre == "":
		return 1
	case bpre == "":
		return -1
	}
	return natural(apre, bpre)
}

func natural(a, b string) int {
	for a != "" && b != "" {
		ad, bd := digits(a), digits(b)
		if ad > 0 && bd > 0 {
			x, _ := strconv.Atoi(a[:ad])
			y, _ := strconv.Atoi(b[:bd])
			if x != y {
				return cmp.Compare(x, y)
			}
			a, b = a[ad:], b[bd:]
			continue
		}
		if a[0] != b[0] {
			return cmp.Compare(a[0], b[0])
		}
		a, b = a[1:], b[1:]
	}
	return cmp.Compare(len(a), len(b))
}

func digits(s string) int {
	n := 0
	for n < len(s) && s[n] >= '0' && s[n] <= '9' {
		n++
	}
	return n
}

func num(parts []string, i int) int {
	if i >= len(parts) {
		return 0
	}
	n, _ := strconv.Atoi(parts[i])
	return n
}
