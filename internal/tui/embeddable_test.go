// SPDX-License-Identifier: MPL-2.0

package tui

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestCompositeLineANSI_SGRBoundariesAndWideRunes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		baseLine    string
		overlayLine string
		startX      int
		maxWidth    int
		wantWidth   int
		wantPlain   string
		wantContain []string
	}{
		{
			name:        "plain ascii base",
			baseLine:    "0123456789",
			overlayLine: "[OK]",
			startX:      3,
			maxWidth:    10,
			wantWidth:   10,
			wantPlain:   "012[OK]789",
			wantContain: []string{ansiResetWithBg + "[OK]" + ansiReset},
		},
		{
			name:        "ansi colored base isolates overlay and preserves suffix style",
			baseLine:    "\x1b[31m0123456789\x1b[0m",
			overlayLine: "[OK]",
			startX:      3,
			maxWidth:    10,
			wantWidth:   10,
			wantPlain:   "012[OK]789",
			wantContain: []string{
				"\x1b[31m012",
				ansiResetWithBg + "[OK]" + ansiReset,
				"\x1b[31m789\x1b[0m",
			},
		},
		{
			name:        "wide cjk runes aligned at even cell boundaries",
			baseLine:    "日本語テスト",
			overlayLine: "[OK]",
			startX:      4,
			maxWidth:    12,
			wantWidth:   12,
			wantPlain:   "日本[OK]スト",
			wantContain: []string{"日本" + ansiResetWithBg + "[OK]" + ansiReset + "スト"},
		},
		{
			name:        "wide cjk runes straddling odd startX and overlayEnd",
			baseLine:    "\x1b[34m日本語テスト\x1b[0m",
			overlayLine: "[OK]",
			startX:      3,
			maxWidth:    12,
			wantWidth:   12,
			wantPlain:   "日 [OK] スト",
			wantContain: []string{
				"\x1b[34m日",
				" " + ansiResetWithBg + "[OK]" + ansiReset + " ",
				"\x1b[34mスト\x1b[0m",
			},
		},
		{
			name:        "wide emoji runes with ansi styling across odd boundary",
			baseLine:    "\x1b[32m🚀🌟🎉🔥✨\x1b[0m",
			overlayLine: "AB",
			startX:      3,
			maxWidth:    10,
			wantWidth:   10,
			wantPlain:   "🚀 AB 🔥✨",
			wantContain: []string{
				"\x1b[32m🚀",
				ansiResetWithBg + "AB" + ansiReset,
				"\x1b[32m🔥✨\x1b[0m",
			},
		},
		{
			name:        "short base pads to startX and maxWidth",
			baseLine:    "\x1b[33mhi\x1b[0m",
			overlayLine: "X",
			startX:      4,
			maxWidth:    8,
			wantWidth:   8,
			wantPlain:   "hi  X   ",
			wantContain: []string{ansiResetWithBg + "X" + ansiReset + "   " + ansiReset},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := compositeLineANSI(tt.baseLine, tt.overlayLine, tt.startX, tt.maxWidth)
			if !strings.HasSuffix(got, ansiReset) {
				t.Errorf("compositeLineANSI() should end with ansiReset, got %q", got)
			}
			if gotWidth := lipgloss.Width(got); gotWidth != tt.wantWidth {
				t.Errorf("lipgloss.Width(compositeLineANSI()) = %d, want %d (got=%q)", gotWidth, tt.wantWidth, got)
			}
			if gotPlain := ansi.Strip(got); gotPlain != tt.wantPlain {
				t.Errorf("ansi.Strip(compositeLineANSI()) = %q, want %q", gotPlain, tt.wantPlain)
			}
			for _, sub := range tt.wantContain {
				if !strings.Contains(got, sub) {
					t.Errorf("compositeLineANSI() missing %q in %q", sub, got)
				}
			}
		})
	}
}

func TestRenderOverlay_WideAndANSI(t *testing.T) {
	t.Parallel()

	base := strings.Join([]string{
		"\x1b[36m日本語テスト🚀🌟\x1b[0m",
		"\x1b[36m日本語テスト🚀🌟\x1b[0m",
		"\x1b[36m日本語テスト🚀🌟\x1b[0m",
		"\x1b[36m日本語テスト🚀🌟\x1b[0m",
		"\x1b[36m日本語テスト🚀🌟\x1b[0m",
	}, "\n")

	rendered := RenderOverlay(base, "Hi", 20, 5)
	lines := strings.Split(rendered, "\n")
	if len(lines) != 5 {
		t.Fatalf("RenderOverlay() produced %d lines, want 5", len(lines))
	}
	if !strings.Contains(ansi.Strip(rendered), "Hi") {
		t.Errorf("RenderOverlay() output missing overlay text 'Hi': %q", ansi.Strip(rendered))
	}
	for i, line := range lines {
		if !strings.HasSuffix(line, ansiReset) {
			t.Errorf("line %d missing trailing ansiReset: %q", i, line)
		}
		if w := lipgloss.Width(line); w < 16 {
			t.Errorf("line %d unexpected narrow width %d: %q", i, w, line)
		}
	}
}
