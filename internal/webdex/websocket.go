package webdex

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"strconv"
	"time"
	"unicode/utf8"
)

// WebSocket messages are relayed byte for byte; on the way, each frame's
// header is read so its payload can be recorded (unmasked, at most
// FramePreview bytes of it). Webdex asks the server for no compression
// (it removes Sec-WebSocket-Extensions from the upgrade), so recorded
// messages are readable.

// Frame is one recorded WebSocket frame.
type Frame struct {
	Time   int64  `json:"time"` // ms
	Out    bool   `json:"out"`  // from the browser to the server
	Op     string `json:"op"`   // text, binary, cont, close, ping, pong
	Len    int    `json:"len"`
	Text   string `json:"text"` // the payload (hex for binary), cut at FramePreview
	Binary bool   `json:"binary"`
	Cut    bool   `json:"cut"`
}

// Limits on what one WebSocket records (it is still relayed in full).
const (
	FramePreview = 64 << 10
	MaxFrames    = 5000
	MaxFrameText = 4 << 20
)

var opNames = map[byte]string{0: "cont", 1: "text", 2: "binary", 8: "close", 9: "ping", 10: "pong"}

// addFrame keeps a frame on e (within the limits) and reports the count.
func (e *Entry) addFrame(f Frame) int {
	e.fmu.Lock()
	defer e.fmu.Unlock()
	e.frameCount++
	if len(e.frames) < MaxFrames && e.frameBytes+len(f.Text) <= MaxFrameText {
		e.frames = append(e.frames, f)
		e.frameBytes += len(f.Text)
	}
	return e.frameCount
}

// Frames returns the recorded frames and how many went by.
func (e *Entry) Frames() ([]Frame, int) {
	e.fmu.Lock()
	defer e.fmu.Unlock()
	return append([]Frame{}, e.frames...), e.frameCount
}

// relayFrames copies WebSocket frames from src to dst until either ends,
// recording each with rec (nil: relay only).
func relayFrames(dst io.Writer, src *bufio.Reader, out bool, rec func(Frame)) error {
	var hdr [14]byte
	for {
		if _, err := io.ReadFull(src, hdr[:2]); err != nil {
			return err
		}
		n := 2
		op := hdr[0] & 0x0f
		masked := hdr[1]&0x80 != 0
		size := uint64(hdr[1] & 0x7f)
		switch size {
		case 126:
			if _, err := io.ReadFull(src, hdr[2:4]); err != nil {
				return err
			}
			size, n = uint64(binary.BigEndian.Uint16(hdr[2:4])), 4
		case 127:
			if _, err := io.ReadFull(src, hdr[2:10]); err != nil {
				return err
			}
			size, n = binary.BigEndian.Uint64(hdr[2:10]), 10
			if size > 1<<40 {
				return errors.New("frame too large")
			}
		}
		var key [4]byte
		if masked {
			if _, err := io.ReadFull(src, hdr[n:n+4]); err != nil {
				return err
			}
			copy(key[:], hdr[n:n+4])
			n += 4
		}
		// The frame is recorded before it is passed on: the other side cannot
		// answer it before then, so the record keeps the real order.
		keepN := int(min(size, uint64(FramePreview)))
		var kept []byte
		if rec != nil && keepN > 0 {
			kept = make([]byte, keepN)
			if _, err := io.ReadFull(src, kept); err != nil {
				return err
			}
		}
		if rec != nil {
			plain := append([]byte(nil), kept...)
			if masked {
				for i := range plain {
					plain[i] ^= key[i%4]
				}
			}
			f := Frame{Time: time.Now().UnixMilli(), Out: out, Op: opNames[op], Len: int(size), Cut: uint64(len(kept)) < size}
			if f.Op == "" {
				f.Op = "op" + strconv.Itoa(int(op))
			}
			if op == 8 && len(plain) >= 2 { // close: a code, then a reason
				f.Text = closeText(plain)
			} else if utf8.Valid(plain) && op != 2 {
				f.Text = string(plain)
			} else {
				f.Text, f.Binary = hex.EncodeToString(plain), true
			}
			rec(f)
		}
		if _, err := dst.Write(hdr[:n]); err != nil {
			return err
		}
		if _, err := dst.Write(kept); err != nil {
			return err
		}
		if rest := int64(size) - int64(len(kept)); rest > 0 {
			if _, err := io.CopyN(dst, src, rest); err != nil {
				return err
			}
		}
	}
}

func closeText(b []byte) string {
	code := binary.BigEndian.Uint16(b[:2])
	s := "code " + strconv.Itoa(int(code))
	if len(b) > 2 && utf8.Valid(b[2:]) {
		s += ": " + string(b[2:])
	}
	return s
}
