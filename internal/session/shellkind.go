package session

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"path/filepath"
	"strings"
)

// The shell syntax `zmx run` and `zmx write` type in, judged by the session program's name as zmx-win's
// util.ShellKind: Windows' PowerShell and cmd, every other program a POSIX shell.
type shellKind int

const (
	posixShell shellKind = iota
	powerShell
	cmdShell
)

func shellOf(program string) shellKind {
	base := program[strings.LastIndexAny(program, `/\`)+1:]
	if len(base) > 4 && strings.EqualFold(base[len(base)-4:], ".exe") {
		base = base[:len(base)-4]
	}
	switch {
	case strings.EqualFold(base, "powershell"), strings.EqualFold(base, "pwsh"):
		return powerShell
	case strings.EqualFold(base, "cmd"):
		return cmdShell
	}
	return posixShell
}

func (s *Session) shell() shellKind {
	if len(s.cfg.Spec.Argv) == 0 {
		return posixShell
	}
	return shellOf(filepath.ToSlash(s.cfg.Spec.Argv[0]))
}

// taskLine is the input around a `zmx run` command that makes the shell print marker and its exit code.
// PowerShell reports $LASTEXITCODE for a failed native program and 1 for a failed cmdlet, so $LASTEXITCODE is zeroed
// first; cmd expands %errorlevel% as it reads a line, so its marker always goes on a line of its own.
func taskLine(kind shellKind, marker string, cmd []byte) []byte {
	var b []byte
	switch kind {
	case powerShell:
		b = append([]byte("$global:LASTEXITCODE = 0; "), cmd...)
		sep := "; "
		if bytes.Contains(cmd, []byte("@'")) || bytes.Contains(cmd, []byte(`@"`)) { // a here-string ends its line
			sep = "\r"
		}
		return fmt.Appendf(b, `%secho "%s$(if ($?) { 0 } elseif ($LASTEXITCODE) { $LASTEXITCODE } else { 1 })"`+"\r", sep, marker)
	case cmdShell:
		return fmt.Appendf(append(b, cmd...), "\recho %s%%errorlevel%%\r", marker)
	}
	if bytes.Contains(cmd, []byte("<<")) { // a heredoc's delimiter must stand alone on its line
		return fmt.Appendf(append(b, cmd...), "\r\necho %s$?\r", marker)
	}
	return fmt.Appendf(append(b, cmd...), "; echo %s$?\r", marker)
}

// writeLines are the lines that rebuild a `zmx write` file through the shell, as zmx-win's appendWriteChunk and
// appendWriteEnd. cmd has no base64 decoder: its chunks collect in a temp file certutil decodes. PowerShell's
// chunks are bare lines for the reader writeReader starts.
func writeLines(kind shellKind, path, id string, content []byte) []byte {
	chunk := 48000 // divisible by 3, so chunks encode with no padding but the last; ~64 KiB a line
	if kind != posixShell {
		chunk = 5700 // cmd reads at most 8191 characters a line
	}
	var b []byte
	for off, first := 0, true; off < len(content) || first; first = false {
		end := min(off+chunk, len(content))
		enc := base64.StdEncoding.EncodeToString(content[off:end])
		off = end
		switch kind {
		case posixShell:
			redirect := "' | base64 -d >> '"
			if first {
				redirect = "' | base64 -d > '"
			}
			b = fmt.Appendf(b, "printf '%%s' '%s%s%s'\r", enc, redirect, path)
		case powerShell:
			// Windows PowerShell's Console.In returns at most 254 characters a line: 252 is whole base64 quads
			for len(enc) > 0 {
				n := min(len(enc), 252)
				b = append(append(b, enc[:n]...), '\r')
				enc = enc[n:]
			}
		case cmdShell:
			if enc == "" { // `echo` alone would write "ECHO is on."
				continue
			}
			redirect := ">>"
			if first {
				redirect = ">"
			}
			// the redirect goes first, or a chunk ending in a digit names the stream it redirects
			b = fmt.Appendf(b, "%s\"%%TEMP%%\\zmx-write-%s.b64\" echo %s\r", redirect, id, enc)
		}
	}
	switch kind {
	case powerShell:
		b = append(b, ".\r"...)
	case cmdShell:
		if len(content) == 0 {
			b = fmt.Appendf(b, "type nul>\"%s\"\r", path)
		} else {
			b = fmt.Appendf(b, "certutil -f -decode \"%%TEMP%%\\zmx-write-%s.b64\" \"%s\" >nul & del \"%%TEMP%%\\zmx-write-%s.b64\"\r",
				id, path, id)
		}
	}
	return b
}

// writeReader starts PowerShell's reader for a write's chunks, typed as plain console lines because PSReadLine takes
// typed input a key at a time. It prints writeReady(id) before it reads, and the chunks are held until it does, since
// PSReadLine reads ahead any line typed while it is still at the prompt. The marker is joined at run time, so the
// echoed command line does not hold it.
func writeReader(path, id string) []byte {
	return fmt.Appendf(nil, "& {$f=[IO.File]::Open($ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath('%s'),"+
		"'Create');try{[Console]::Out.WriteLine('ZMX_WRITE_'+'READY:%s');while(($l=[Console]::In.ReadLine()) -ne '.')"+
		"{$b=[Convert]::FromBase64String($l);$f.Write($b,0,$b.Length)}}finally{$f.Close()}}\r",
		strings.ReplaceAll(path, "'", "''"), id)
}

func writeReady(id string) string { return "ZMX_WRITE_READY:" + id }

// pacedWriteLines are a POSIX write's lines for a tty that drops a line typed ahead (maxTypedLine): each fits it whole
// and ends by printing writeDone(id), and the next is typed only once it shows. The marker is joined at run time, so
// the echoed command line does not hold it.
func pacedWriteLines(path, id string, content []byte) [][]byte {
	const line = "printf '%s' '' | base64 -d >> ''; echo ZMX_WRITE_''DONE:\r"
	chunk := max(3, (maxTypedLine-len(line)-len(id)-len(path))/4*3)
	var out [][]byte
	for off, first := 0, true; off < len(content) || first; first = false {
		end := min(off+chunk, len(content))
		redirect := ">>"
		if first {
			redirect = ">"
		}
		out = append(out, fmt.Appendf(nil, "printf '%%s' '%s' | base64 -d %s '%s'; echo ZMX_WRITE_''DONE:%s\r",
			base64.StdEncoding.EncodeToString(content[off:end]), redirect, path, id))
		off = end
	}
	return out
}

func writeDone(id string) string { return "ZMX_WRITE_DONE:" + id }
