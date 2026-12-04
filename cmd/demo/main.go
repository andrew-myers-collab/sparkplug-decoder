// Command demo writes the samples to a temp folder, decodes nbirth.bin, and checks both captures.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"sparkplugdecoder/internal/session"
	"sparkplugdecoder/internal/spb"
	"sparkplugdecoder/internal/synth"
)

func main() {
	if err := run(os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "demo:", err)
		os.Exit(1)
	}
}

func run(w io.Writer) error {
	dir, err := os.MkdirTemp("", "spdecode-demo-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if err := synth.WriteSamples(dir); err != nil {
		return err
	}

	fmt.Fprintln(w, "== spdecode decode nbirth.bin --pretty ==")
	data, err := os.ReadFile(filepath.Join(dir, "nbirth.bin"))
	if err != nil {
		return err
	}
	p, err := spb.Decode(data)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, p.JSON(), "", "  "); err != nil {
		return err
	}
	fmt.Fprintln(w, buf.String())

	for _, name := range []string{"good.jsonl", "bad.jsonl"} {
		fmt.Fprintf(w, "\n== spdecode check %s ==\n", name)
		f, err := os.Open(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		fs, err := session.Check(f)
		f.Close()
		if err != nil {
			return err
		}
		session.WriteText(w, fs)
	}
	return nil
}
