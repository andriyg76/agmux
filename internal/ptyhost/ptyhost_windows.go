//go:build windows

package ptyhost

// TODO: CreatePipe x2, CreatePseudoConsole, STARTUPINFOEX with PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE,
// CreateProcessW with EXTENDED_STARTUPINFO_PRESENT; ResizePseudoConsole for Resize.
// agterm-windows' PseudoConsole.swift is the working reference.
func start(spec Spec) (Pty, error) { return nil, ErrNotImplemented }
