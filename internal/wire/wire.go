// Package wire is zmx's IPC framing as zmx-win's src/ipc.zig defines it, protocol version 1 only.
// Layouts mirror Zig `extern struct`s byte for byte; never decode with binary.Read into a Go struct.
package wire

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

const (
	ProtocolVersion = 1
	HeaderLen       = 8
	MaxPayloadLen   = 64 << 20
)

type Tag uint8

const (
	TagInput        Tag = 0
	TagOutput       Tag = 1
	TagResize       Tag = 2
	TagDetach       Tag = 3
	TagDetachAll    Tag = 4
	TagKill         Tag = 5
	TagInfo         Tag = 6
	TagInit         Tag = 7
	TagHistory      Tag = 8
	TagRun          Tag = 9
	TagAck          Tag = 10
	TagSwitch       Tag = 11
	TagWrite        Tag = 12
	TagTaskComplete Tag = 13
	TagLabelGet     Tag = 14
	TagLabelSet     Tag = 15
	TagLabelClear   Tag = 16
	TagLabelData    Tag = 17
	TagSend         Tag = 18
	TagEnvGet       Tag = 19
	TagEnvSet       Tag = 20
	TagEnvData      Tag = 21
	TagCapture      Tag = 22
	TagRole         Tag = 23
	TagScreen       Tag = 24
	TagType         Tag = 25
	TagManage       Tag = 26
	TagIdentity     Tag = 27
	TagUnsupported  Tag = 255
)

type Frame struct {
	Tag     Tag
	Payload []byte
}

// ErrVersion is a header whose version byte is not 1: a pre-1.0 daemon, or a desynchronised stream.
// zmx itself drops its whole receive buffer on it; agmux refuses the peer instead.
var ErrVersion = errors.New("unsupported zmx peer (pre-1.0 framing)")

func AppendFrame(dst []byte, tag Tag, payload []byte) []byte {
	var h [HeaderLen]byte
	PutHeader(h[:], tag, len(payload))
	return append(append(dst, h[:]...), payload...)
}

// PutHeader writes a frame header for n payload bytes into h, for a payload already in place after it.
func PutHeader(h []byte, tag Tag, n int) {
	h[0] = byte(tag)
	h[1] = ProtocolVersion
	h[2], h[3] = 0, 0
	binary.LittleEndian.PutUint32(h[4:HeaderLen], uint32(n))
}

func WriteFrame(w io.Writer, tag Tag, payload []byte) error {
	_, err := w.Write(AppendFrame(make([]byte, 0, HeaderLen+len(payload)), tag, payload))
	return err
}

// Reader returns whole frames; a short read keeps the partial frame for the next call (patch 0011).
// It reads into one buffer it reuses: a fresh chunk per read was most of the daemon's garbage, since every
// `list` connects to every session (#2).
type Reader struct {
	r   io.Reader
	buf []byte
	off int // start of the bytes not yet returned
}

const (
	readSize  = 4 << 10
	keepLimit = 64 << 10 // an emptied buffer past this goes back to the heap, so one paste does not pin it
)

func NewReader(r io.Reader) *Reader { return &Reader{r: r} }

func (fr *Reader) Next() (Frame, error) {
	for {
		if f, n, err := parse(fr.buf[fr.off:]); err != nil {
			return Frame{}, err
		} else if n > 0 {
			fr.off += n
			return f, nil
		}
		rest := len(fr.buf) - fr.off
		switch {
		case rest == 0 && cap(fr.buf) > keepLimit:
			fr.buf = nil
		case fr.off > 0:
			fr.buf = fr.buf[:copy(fr.buf, fr.buf[fr.off:])]
		}
		fr.off = 0
		if cap(fr.buf)-len(fr.buf) < readSize/4 {
			fr.buf = append(make([]byte, 0, max(2*cap(fr.buf), len(fr.buf)+readSize)), fr.buf...)
		}
		n, err := fr.r.Read(fr.buf[len(fr.buf):cap(fr.buf)])
		fr.buf = fr.buf[:len(fr.buf)+n]
		if err != nil && n == 0 {
			return Frame{}, err
		}
	}
}

func parse(b []byte) (Frame, int, error) {
	if len(b) < HeaderLen {
		return Frame{}, 0, nil
	}
	if b[1] != ProtocolVersion {
		return Frame{}, 0, ErrVersion
	}
	n := binary.LittleEndian.Uint32(b[4:8])
	if n > MaxPayloadLen {
		return Frame{}, 0, fmt.Errorf("zmx frame of %d bytes exceeds %d", n, MaxPayloadLen)
	}
	total := HeaderLen + int(n)
	if len(b) < total {
		return Frame{}, 0, nil
	}
	return Frame{Tag: Tag(b[0]), Payload: append([]byte(nil), b[HeaderLen:total]...)}, total, nil
}
