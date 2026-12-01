// SPDX-License-Identifier: MPL-2.0

package tui

import (
	"bytes"
	"testing"
)

func FuzzANSIStreamBuffer(f *testing.F) {
	seeds := [][]byte{
		[]byte("hello world\r\n"),
		[]byte("\x1b[31mred\x1b[0m"),
		[]byte("\x1b"),
		[]byte("\x1b]0;window title\x07after"),
		[]byte("\x1bP1$q\x1b\\ok"),
		[]byte("\x9b2J"),
		[]byte("utf8-\xf0\x9f\x9a\x80-end"),
		[]byte("partial-\xf0\x9f"),
		{0x18, 0x1a, 0x1b, '[', '1', ';', '2'},
	}
	for _, seed := range seeds {
		f.Add(seed, uint8(len(seed)/2))
	}

	f.Fuzz(func(t *testing.T, data []byte, splitByte uint8) {
		split := 0
		if len(data) > 0 {
			split = int(splitByte) % (len(data) + 1)
		}

		var whole ansiStreamBuffer
		var wholeOut bytes.Buffer
		wholeOut.Write(whole.push(data))
		wholeOut.Write(whole.flush())

		var chunked ansiStreamBuffer
		var chunkedOut bytes.Buffer
		chunkedOut.Write(chunked.push(data[:split]))
		chunkedOut.Write(chunked.push(data[split:]))
		chunkedOut.Write(chunked.flush())

		if err := chunked.state.validate(); err != nil {
			t.Fatalf("invalid state after push+flush: %v", err)
		}
		if err := chunked.emuState.validate(); err != nil {
			t.Fatalf("invalid emuState after push+flush: %v", err)
		}
		if len(chunked.buf) != 0 {
			t.Fatalf("buffer not empty after flush: %d bytes", len(chunked.buf))
		}
		if !bytes.Equal(wholeOut.Bytes(), chunkedOut.Bytes()) {
			t.Fatalf("chunked output mismatch for split=%d", split)
		}

		_ = isolateStyledText(string(data))
	})
}
