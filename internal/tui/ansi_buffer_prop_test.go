// SPDX-License-Identifier: MPL-2.0

package tui

import (
	"bytes"
	"testing"

	"pgregory.net/rapid"
)

type ansiBufferMachine struct {
	buf ansiStreamBuffer
}

// Push feeds a random mix of ASCII, ANSI escape/CSI/OSC/DCS, or UTF-8 fragments.
func (m *ansiBufferMachine) Push(rt *rapid.T) {
	chunk := drawANSISequenceBytes(rt, "chunk", 0, 128)
	m.buf.push(chunk)
}

// Flush drains any buffered partial escape or UTF-8 tail.
func (m *ansiBufferMachine) Flush(*rapid.T) {
	m.buf.flush()
}

// ResetEmulatorState returns recovery bytes and re-syncs emuState to GroundState.
func (m *ansiBufferMachine) ResetEmulatorState(*rapid.T) {
	m.buf.resetEmulatorState()
}

// NextFlushSeq bumps the escape-flush generation counter.
func (m *ansiBufferMachine) NextFlushSeq(rt *rapid.T) {
	prev := m.buf.seq
	if next := m.buf.nextFlushSeq(); next != prev+1 {
		rt.Fatalf("nextFlushSeq() = %d, want %d", next, prev+1)
	}
}

// Check verifies the structural invariant of ansiStreamBuffer after every step.
func (m *ansiBufferMachine) Check(rt *rapid.T) {
	if err := m.buf.state.validate(); err != nil {
		rt.Fatalf("invalid state: %v", err)
	}
	if err := m.buf.emuState.validate(); err != nil {
		rt.Fatalf("invalid emuState: %v", err)
	}
	if len(m.buf.buf) > maxEscapeHoldBytes {
		rt.Fatalf("buffered length %d exceeds maxEscapeHoldBytes (%d)", len(m.buf.buf), maxEscapeHoldBytes)
	}
	if len(m.buf.buf) == 0 {
		if m.buf.state != m.buf.emuState || m.buf.utf8Remaining != m.buf.emuUTF8Remaining {
			rt.Fatalf("empty buffer state (%v, %d) != emuState (%v, %d)",
				m.buf.state, m.buf.utf8Remaining, m.buf.emuState, m.buf.emuUTF8Remaining)
		}
		return
	}
	wantState, wantRem := scanANSIState(m.buf.emuState, m.buf.emuUTF8Remaining, m.buf.buf)
	if m.buf.state != wantState || m.buf.utf8Remaining != wantRem {
		rt.Fatalf("non-empty buffer state (%v, %d) != scanANSIState(%v, %d, len=%d) = (%v, %d)",
			m.buf.state, m.buf.utf8Remaining, m.buf.emuState, m.buf.emuUTF8Remaining, len(m.buf.buf), wantState, wantRem)
	}
}

// TestANSIStreamBuffer_Prop_ChunkSplittingEquivalence verifies that splitting
// an arbitrary byte stream across random chunk boundaries emits the exact same
// byte sequence after push+flush as feeding the whole stream at once.
func TestANSIStreamBuffer_Prop_ChunkSplittingEquivalence(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(rt *rapid.T) {
		stream := drawANSISequenceBytes(rt, "stream", 0, 512)

		var wholeBuf ansiStreamBuffer
		var wholeOut bytes.Buffer
		wholeOut.Write(wholeBuf.push(stream))
		wholeOut.Write(wholeBuf.flush())

		var splitBuf ansiStreamBuffer
		var splitOut bytes.Buffer
		pos := 0
		for pos < len(stream) {
			step := rapid.IntRange(1, max(1, len(stream)-pos)).Draw(rt, "splitLen")
			splitOut.Write(splitBuf.push(stream[pos : pos+step]))
			pos += step
		}
		splitOut.Write(splitBuf.flush())

		if !bytes.Equal(wholeOut.Bytes(), splitOut.Bytes()) {
			rt.Fatalf("split output != whole output:\nwhole: %x\nsplit: %x", wholeOut.Bytes(), splitOut.Bytes())
		}
	})
}

// TestANSIStreamBuffer_Prop_StateMachine verifies the 16-state VT/UTF-8
// invariant on ansiStreamBuffer across arbitrary operation sequences.
func TestANSIStreamBuffer_Prop_StateMachine(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(rt *rapid.T) {
		machine := &ansiBufferMachine{}
		rt.Repeat(rapid.StateMachineActions(machine))
	})
}

func drawANSISequenceBytes(rt *rapid.T, label string, minTokens, maxTokens int) []byte {
	tokens := [][]byte{
		[]byte("hello "),
		[]byte("\r\n"),
		[]byte("\x1b[31m"),
		[]byte("\x1b[0m"),
		[]byte("\x1b]0;title\x07"),
		[]byte("\x1bP1$q\x1b\\"),
		[]byte("\x1b"),
		[]byte("é"),
		[]byte("🚀"),
		{0x18},
		{0x9b, '2', 'J'},
	}
	count := rapid.IntRange(minTokens, maxTokens).Draw(rt, label+"-tokens")
	var out bytes.Buffer
	for i := range count {
		if rapid.Bool().Draw(rt, label+"-raw") {
			out.WriteByte(byte(rapid.IntRange(0, 255).Draw(rt, label+"-byte")))
		} else {
			out.Write(rapid.SampledFrom(tokens).Draw(rt, label+"-tok"))
		}
		_ = i
	}
	return out.Bytes()
}
