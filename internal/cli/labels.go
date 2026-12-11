package cli

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/andriyg76/agmux/internal/client"
	"github.com/andriyg76/agmux/internal/wire"
)

// labelPairs is zmx's LabelIterator: space-separated key=value pairs; a word without = ends the list.
func labelPairs(s string) [][2]string {
	var out [][2]string
	for s != "" {
		eq := strings.IndexByte(s, '=')
		if eq < 0 {
			break
		}
		k, rest := s[:eq], s[eq+1:]
		v := rest
		if sp := strings.IndexByte(rest, ' '); sp >= 0 {
			v, rest = rest[:sp], rest[sp+1:]
		} else {
			rest = ""
		}
		out = append(out, [2]string{k, v})
		s = rest
	}
	return out
}

func labelChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.'
}

// assertLabels rejects a malformed label set before anything acts on it, with zmx's messages.
func assertLabels(s string) {
	const msg = "error: key-value kvs can only contain [a-z, A-Z, 0-9, -_.] characters"
	for _, kv := range labelPairs(s) {
		k, v := kv[0], kv[1]
		switch {
		case k == "":
			fmt.Fprintln(os.Stderr, "error: label key cannot be empty")
		case k == "name" || k == "start_dir" || k == "cmd":
			fmt.Fprintf(os.Stderr, "error: \"%s\" is a read-only built-in field\n", k)
		case strings.IndexFunc(k, func(r rune) bool { return r > 0x7f || !labelChar(byte(r)) }) >= 0:
			fmt.Fprintf(os.Stderr, "%s: key=[%s]\n", msg, k)
		case strings.IndexFunc(v, func(r rune) bool { return r > 0x7f || !labelChar(byte(r)) }) >= 0:
			fmt.Fprintf(os.Stderr, "%s: value=[%s]\n", msg, v)
		default:
			continue
		}
		panic(exit(1))
	}
}

func labelError(s string, err error) {
	switch {
	case errors.Is(err, client.ErrTimeout):
		fmt.Fprintf(os.Stderr, "error: session \"%s\" does not support labels (daemon too old?)\n", s)
	case errors.Is(err, client.ErrRefused), errors.Is(err, client.ErrUnexpected):
		fmt.Fprintf(os.Stderr, "error: session \"%s\" not found or unresponsive\n", s)
	default:
		fmt.Fprintf(os.Stderr, "error: %s\n", errName(err))
	}
	panic(exit(1))
}

func setLabels(s, kvs string) {
	if _, err := client.RoundTrip(client.SocketPath(s), wire.TagLabelSet, []byte(kvs), wire.TagAck, time.Second); err != nil {
		labelError(s, err)
	}
}

// labelCmd is get, set and clear.
func labelCmd(cmd string, args []string) {
	if len(args) == 0 {
		fail("session name required (or run inside a zmx session)")
	}
	if isHelp(args[0]) {
		help()
		return
	}
	s := seshOrEnv(args[0], true)
	path := client.SocketPath(s)
	switch cmd {
	case "get", "g":
		payload, err := client.RoundTrip(path, wire.TagLabelGet, nil, wire.TagLabelData, time.Second)
		if err != nil {
			labelError(s, err)
		}
		if len(args) < 2 || args[1] == "" {
			os.Stdout.Write(payload)
			return
		}
		for _, kv := range labelPairs(string(payload)) {
			if kv[0] == args[1] {
				os.Stdout.WriteString(kv[1])
				return
			}
		}
		fail("label key \"%s\" not found in session \"%s\"", args[1], s)
	case "set":
		kvs := strings.Join(args[1:], " ")
		if kvs == "" {
			fail("at least one key=value pair required")
		}
		assertLabels(kvs)
		setLabels(s, kvs)
	default:
		if _, err := client.RoundTrip(path, wire.TagLabelClear, nil, wire.TagAck, time.Second); err != nil {
			labelError(s, err)
		}
	}
}
