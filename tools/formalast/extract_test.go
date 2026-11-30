// SPDX-License-Identifier: MPL-2.0

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestExtractSource_DeclarationsReceiversAndSpans(t *testing.T) {
	t.Parallel()

	src := `//go:build linux || darwin

package sample

const Version = "1.0"

var (
	ErrBoom = error(nil)
	hidden  = 42
)

type (
	Server[T any] struct {
		state int
	}

	Backend interface {
		Watch() error
	}

	Alias = Server[int]
)

// Plain has nested closures, braces in strings, and multi-line parameters.
func Plain(
	a int,
	b string,
) string {
	fn := func() string {
		if a > 0 {
			return "}"
		}
		return b
	}
	return fn()
}

func (s *Server[T]) Start(ctx any) {
	_ = ctx
}

func (Server[T]) OneLine() int { return 1 }

func TestHelperStyle(t *testing.T) {}

func (s *Server[T]) TestNotATest() {}
`

	info, err := ExtractSource("sample.go", []byte(src))
	if err != nil {
		t.Fatalf("ExtractSource() error = %v", err)
	}

	wantFuncs := []FuncInfo{
		{Receiver: "", Name: "Plain", StartLine: 25, EndLine: 36},
		{Receiver: "Server", Name: "Start", StartLine: 38, EndLine: 40},
		{Receiver: "Server", Name: "OneLine", StartLine: 42, EndLine: 42},
		{Receiver: "", Name: "TestHelperStyle", StartLine: 44, EndLine: 44, IsTest: true},
		{Receiver: "Server", Name: "TestNotATest", StartLine: 46, EndLine: 46},
	}
	if len(info.Functions) != len(wantFuncs) {
		t.Fatalf("len(Functions) = %d, want %d: %+v", len(info.Functions), len(wantFuncs), info.Functions)
	}
	for i, want := range wantFuncs {
		got := info.Functions[i]
		if got.Receiver != want.Receiver || got.Name != want.Name ||
			got.StartLine != want.StartLine || got.EndLine != want.EndLine ||
			got.IsTest != want.IsTest {
			t.Errorf("Functions[%d] = %+v, want %+v", i, got, want)
		}
		if got.BodyStartLine == 0 || got.BodyEndLine != got.EndLine {
			t.Errorf("Functions[%d] body lines = %d..%d, want >0..%d", i, got.BodyStartLine, got.BodyEndLine, got.EndLine)
		}
		body := src[got.BodyStartByte:got.BodyEndByte]
		if !strings.HasPrefix(body, "{") || !strings.HasSuffix(body, "}") {
			t.Errorf("Functions[%d] body span = %q, want braced body", i, body)
		}
	}

	wantTests := []string{"TestHelperStyle"}
	if !slices.Equal(info.TestFunctions, wantTests) {
		t.Errorf("TestFunctions = %v, want %v", info.TestFunctions, wantTests)
	}

	wantValues := []string{"ErrBoom", "Version", "hidden"}
	if !slices.Equal(info.Values, wantValues) {
		t.Errorf("Values = %v, want %v", info.Values, wantValues)
	}

	wantTypes := []TypeInfo{
		{Name: "Server", Kind: "struct", Members: []string{"state"}},
		{Name: "Backend", Kind: "interface", Members: []string{"Watch"}},
		{Name: "Alias", Kind: "alias"},
	}
	if len(info.Types) != len(wantTypes) {
		t.Fatalf("len(Types) = %d, want %d: %+v", len(info.Types), len(wantTypes), info.Types)
	}
	for i, want := range wantTypes {
		got := info.Types[i]
		if got.Name != want.Name || got.Kind != want.Kind || !slices.Equal(got.Members, want.Members) {
			t.Errorf("Types[%d] = %+v, want %+v", i, got, want)
		}
	}
}

func TestExtractSource_UnformattedBraces(t *testing.T) {
	t.Parallel()

	src := "package a\nfunc Indented() {\n\tif true {\n\t\treturn\n\t}\n  }\n"
	info, err := ExtractSource("unformatted.go", []byte(src))
	if err != nil {
		t.Fatalf("ExtractSource() error = %v", err)
	}
	if len(info.Functions) != 1 {
		t.Fatalf("len(Functions) = %d, want 1", len(info.Functions))
	}
	if info.Functions[0].StartLine != 2 || info.Functions[0].EndLine != 6 {
		t.Errorf("lines = %d..%d, want 2..6", info.Functions[0].StartLine, info.Functions[0].EndLine)
	}
}

func TestExtractSource_FailClosedOnSyntaxError(t *testing.T) {
	t.Parallel()

	if _, err := ExtractSource("broken.go", []byte("package a\n\nfunc Open() {\n\treturn\n")); err == nil {
		t.Fatal("ExtractSource() succeeded on unclosed function, want parse error")
	}
}

func TestRun_BatchAndSingleModes(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	goodPath := filepath.Join(dir, "good.go")
	if err := os.WriteFile(goodPath, []byte("package p\n\nfunc Good() {}\n"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	reqPayload, err := json.Marshal(BatchRequest{
		Paths: []string{goodPath, filepath.Join(dir, "missing.go")},
		Sources: map[string]string{
			"inline.go": "package p\nfunc TestInline(t *testing.T) {}\n",
			"broken.go": "package p\nfunc Broken() {\n",
		},
	})
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}

	var out bytes.Buffer
	if err := run([]string{"-batch-stdin"}, bytes.NewReader(reqPayload), &out); err != nil {
		t.Fatalf("run(-batch-stdin) error = %v", err)
	}

	var resp BatchResponse
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	if resp.Files[goodPath].Error != "" || len(resp.Files[goodPath].Functions) != 1 {
		t.Errorf("good.go result = %+v", resp.Files[goodPath])
	}
	if resp.Files[filepath.Join(dir, "missing.go")].Error == "" {
		t.Error("missing.go error is empty, want error")
	}
	if !slices.Equal(resp.Files["inline.go"].TestFunctions, []string{"TestInline"}) {
		t.Errorf("inline.go TestFunctions = %v, want [TestInline]", resp.Files["inline.go"].TestFunctions)
	}
	if resp.Files["broken.go"].Error == "" {
		t.Error("broken.go error is empty, want parse error")
	}

	// Positional CLI mode fails closed on parse/read errors.
	out.Reset()
	if err := run([]string{filepath.Join(dir, "missing.go")}, nil, &out); err == nil {
		t.Fatal("run(missing.go) succeeded, want error")
	}

	// -stdin mode parses a single buffer and rejects syntax errors.
	out.Reset()
	if err := run([]string{"-stdin", "-filename", "s.go"}, strings.NewReader("package p\nfunc S() {}\n"), &out); err != nil {
		t.Fatalf("run(-stdin) error = %v", err)
	}
	var single FileInfo
	if err := json.Unmarshal(out.Bytes(), &single); err != nil {
		t.Fatalf("Unmarshal(single) error = %v", err)
	}
	if len(single.Functions) != 1 || single.Functions[0].Name != "S" {
		t.Errorf("single.Functions = %+v, want S", single.Functions)
	}
}
