package gen

import (
	"strconv"
	"strings"
)

// Version is this binary's, set at build time: -ldflags "-X github.com/andriyg76/zmx-win/internal/gen.Version=1.2.3".
var Version = "0.0.0-dev"

// Compare orders versions as dotted numbers, a pre-release ("1.2.0-rc1", "0.0.0-dev") below its release. Only a
// strictly newer generation demotes the active one, so two builds of one version never flip the role.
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
	case apre < bpre:
		return -1
	}
	return 1
}

func num(parts []string, i int) int {
	if i >= len(parts) {
		return 0
	}
	n, _ := strconv.Atoi(parts[i])
	return n
}
