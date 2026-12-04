package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// gen writes the samples to a temp folder and returns it.
func gen(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	var out, errb bytes.Buffer
	if code := run([]string{"gen-samples", dir}, &out, &errb); code != 0 {
		t.Fatalf("gen-samples exit %d: %s", code, errb.String())
	}
	return dir
}

func runCLI(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := run(args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestCheckExit0Good(t *testing.T) {
	dir := gen(t)
	code, out, _ := runCLI("check", filepath.Join(dir, "good.jsonl"))
	if code != 0 || !strings.Contains(out, "findings: 0") {
		t.Fatalf("exit %d: %s", code, out)
	}
}

func TestCheckExit1Bad(t *testing.T) {
	dir := gen(t)
	code, out, _ := runCLI("check", filepath.Join(dir, "bad.jsonl"), "--format", "json")
	if code != 1 || !strings.Contains(out, `"code": "SPB003"`) {
		t.Fatalf("exit %d: %s", code, out)
	}
}

func TestCheckExit2NotJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "broken.jsonl")
	if err := os.WriteFile(path, []byte("not json\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, _ := runCLI("check", path)
	if code != 2 || !strings.Contains(out, "SPB090") {
		t.Fatalf("exit %d: %s", code, out)
	}
}

func TestDecodeHexEqualsBin(t *testing.T) {
	dir := gen(t)
	c1, bin, e1 := runCLI("decode", filepath.Join(dir, "nbirth.bin"))
	c2, hx, e2 := runCLI("decode", filepath.Join(dir, "nbirth.hex"), "--hex")
	if c1 != 0 || c2 != 0 {
		t.Fatalf("exit %d %d: %s %s", c1, c2, e1, e2)
	}
	if bin != hx || !strings.Contains(bin, `"name":"bdSeq"`) {
		t.Fatalf("bin: %s\nhex: %s", bin, hx)
	}
}

func TestDecodeErrorExit2(t *testing.T) {
	path := filepath.Join(t.TempDir(), "trunc.bin")
	if err := os.WriteFile(path, []byte{0x12, 0x05, 0x01}, 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, errText := runCLI("decode", path)
	if code != 2 || !strings.HasPrefix(errText, "decode: offset 2: truncated") {
		t.Fatalf("exit %d: %s", code, errText)
	}
}

func TestTopicExit(t *testing.T) {
	if code, _, _ := runCLI("topic", "spBv1.0/G1/DDATA/N1/D1"); code != 0 {
		t.Fatalf("valid topic exit %d", code)
	}
	if code, out, _ := runCLI("topic", "spBv1.0/G1/DDATA/N1"); code != 1 || !strings.HasPrefix(out, "SPB001") {
		t.Fatalf("invalid topic exit %d: %s", code, out)
	}
}
