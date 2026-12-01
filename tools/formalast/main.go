// SPDX-License-Identifier: MPL-2.0

// Command formalast extracts Go declarations, receiver methods, test functions,
// and function spans as deterministic JSON for Invowk's formal verification scripts.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
)

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "formalast: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string, stdin io.Reader, stdout io.Writer) error {
	fs := flag.NewFlagSet("formalast", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	batchStdin := fs.Bool("batch-stdin", false, "read JSON BatchRequest from stdin")
	singleStdin := fs.Bool("stdin", false, "read a single Go source file from stdin")
	filename := fs.String("filename", "<stdin>", "filename label for -stdin parse errors")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("parse flags: %w", err)
	}

	if *batchStdin && *singleStdin {
		return errors.New("-batch-stdin and -stdin are mutually exclusive")
	}

	if *batchStdin {
		if fs.NArg() > 0 {
			return errors.New("-batch-stdin takes no positional file arguments")
		}
		raw, err := io.ReadAll(stdin)
		if err != nil {
			return fmt.Errorf("read batch stdin: %w", err)
		}
		var req BatchRequest
		if err := json.Unmarshal(raw, &req); err != nil {
			return fmt.Errorf("decode batch JSON: %w", err)
		}
		return writeJSON(stdout, ExtractBatch(req))
	}

	if *singleStdin {
		if fs.NArg() > 0 {
			return errors.New("-stdin takes no positional file arguments")
		}
		src, err := io.ReadAll(stdin)
		if err != nil {
			return fmt.Errorf("read Go stdin: %w", err)
		}
		info, err := ExtractSource(*filename, src)
		if err != nil {
			return err
		}
		return writeJSON(stdout, info)
	}

	if fs.NArg() == 0 {
		return errors.New("provide file paths, -stdin, or -batch-stdin")
	}

	resp := ExtractBatch(BatchRequest{Paths: fs.Args()})
	for _, path := range fs.Args() {
		if info := resp.Files[path]; info.Error != "" {
			return errors.New(info.Error)
		}
	}
	return writeJSON(stdout, resp)
}

func writeJSON(w io.Writer, value any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(value); err != nil {
		return fmt.Errorf("encode JSON: %w", err)
	}
	return nil
}
