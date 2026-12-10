//go:build windows

package ptyhost

import (
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Each pseudo console's pipes are named pipes whose agmux end is overlapped, so os.NewFile (Go 1.25 and later)
// associates it with the runtime's completion port and a pending read holds no OS thread. CreatePipe's anonymous
// pipes only read blocking: one thread a session. conhost's end stays synchronous, as ConPTY expects.

var pipeSeq atomic.Uint64

// conPipes returns agmux's ends (in to write, out to read) and conhost's (inR, outW).
func conPipes() (in, out *os.File, inR, outW windows.Handle, err error) {
	inName := fmt.Sprintf(`\\.\pipe\agmux-%d-%d-in`, os.Getpid(), pipeSeq.Add(1))
	outName := fmt.Sprintf(`\\.\pipe\agmux-%d-%d-out`, os.Getpid(), pipeSeq.Add(1))
	inW, err := pipeServer(inName, windows.PIPE_ACCESS_OUTBOUND)
	if err != nil {
		return nil, nil, 0, 0, err
	}
	outR, err := pipeServer(outName, windows.PIPE_ACCESS_INBOUND)
	if err != nil {
		windows.CloseHandle(inW)
		return nil, nil, 0, 0, err
	}
	closeAll := func(hs ...windows.Handle) {
		for _, h := range hs {
			if h != 0 {
				windows.CloseHandle(h)
			}
		}
	}
	if inR, err = pipeClient(inName, windows.GENERIC_READ); err != nil {
		closeAll(inW, outR)
		return nil, nil, 0, 0, err
	}
	if outW, err = pipeClient(outName, windows.GENERIC_WRITE); err != nil {
		closeAll(inW, outR, inR)
		return nil, nil, 0, 0, err
	}
	return os.NewFile(uintptr(inW), "conpty-in"), os.NewFile(uintptr(outR), "conpty-out"), inR, outW, nil
}

// pipeServer creates the one instance a name may have, so nothing else can connect between it and pipeClient.
func pipeServer(name string, access uint32) (windows.Handle, error) {
	n, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0, err
	}
	return windows.CreateNamedPipe(n, access|windows.FILE_FLAG_OVERLAPPED|windows.FILE_FLAG_FIRST_PIPE_INSTANCE,
		windows.PIPE_TYPE_BYTE|windows.PIPE_READMODE_BYTE|windows.PIPE_WAIT|windows.PIPE_REJECT_REMOTE_CLIENTS,
		1, 64<<10, 64<<10, 0, nil)
}

// pipeClient opens conhost's end; the open connects it, so the server never waits in ConnectNamedPipe.
func pipeClient(name string, access uint32) (windows.Handle, error) {
	n, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0, err
	}
	return windows.CreateFile(n, access, 0, nil, windows.OPEN_EXISTING, 0, 0)
}

// Process exit comes through RegisterWaitForSingleObject: a thread-pool wait, where a goroutine blocked in
// WaitForSingleObject would hold an OS thread a session. x/sys/windows has no wrapper for it.
var (
	kernel32           = windows.NewLazySystemDLL("kernel32.dll")
	procRegisterWait   = kernel32.NewProc("RegisterWaitForSingleObject")
	procUnregisterWait = kernel32.NewProc("UnregisterWaitEx")
	exitWaits          sync.Map // context id -> func()
	exitWaitSeq        atomic.Uintptr
	exitCallback       uintptr
	exitCallbackOnce   sync.Once
)

const wtExecuteOnlyOnce = 0x8

// onExit runs fn once process is signaled. The returned func unregisters the wait; call it after fn has run or
// to cancel.
func onExit(process windows.Handle, fn func()) (unregister func(), err error) {
	exitCallbackOnce.Do(func() {
		// one callback for every session: a process can create only a limited number of them
		exitCallback = syscall.NewCallback(func(ctx, timedOut uintptr) uintptr {
			if f, ok := exitWaits.LoadAndDelete(ctx); ok {
				go f.(func())() // off the pool thread, which must not block
			}
			return 0
		})
	})
	id := exitWaitSeq.Add(1)
	exitWaits.Store(id, fn)
	var wait windows.Handle
	r, _, e := procRegisterWait.Call(uintptr(unsafe.Pointer(&wait)), uintptr(process), exitCallback, id,
		uintptr(windows.INFINITE), wtExecuteOnlyOnce)
	if r == 0 {
		exitWaits.Delete(id)
		return nil, e
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			exitWaits.Delete(id)
			procUnregisterWait.Call(uintptr(wait), 0) // 0: do not wait for a callback in progress
		})
	}, nil
}
