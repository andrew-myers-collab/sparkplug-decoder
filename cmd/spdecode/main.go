// Command spdecode decodes Sparkplug B payloads and checks captures of messages.
package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"sparkplugdecoder/internal/session"
	"sparkplugdecoder/internal/spb"
	"sparkplugdecoder/internal/synth"
	"sparkplugdecoder/internal/topic"
)

const usage = `usage:
  spdecode decode FILE [--hex] [--pretty]
  spdecode check CAPTURE.jsonl [--format text|json] [--min-severity info|warning|error]
  spdecode topic TOPIC
  spdecode gen-samples DIR
  spdecode codes
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	rest := args[1:]
	switch args[0] {
	case "decode":
		return cmdDecode(rest, stdout, stderr)
	case "check":
		return cmdCheck(rest, stdout, stderr)
	case "topic":
		return cmdTopic(rest, stdout, stderr)
	case "gen-samples":
		return cmdGen(rest, stdout, stderr)
	case "codes":
		return cmdCodes(stdout)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return 0
	}
	fmt.Fprintf(stderr, "unknown command %q\n%s", args[0], usage)
	return 2
}

// parseArgs splits positional arguments and --flags. In known, true means the flag takes a value.
func parseArgs(args []string, known map[string]bool) ([]string, map[string]string, error) {
	var pos []string
	flags := map[string]string{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "--") {
			pos = append(pos, a)
			continue
		}
		name, val, hasVal := strings.Cut(a[2:], "=")
		takesValue, ok := known[name]
		switch {
		case !ok:
			return nil, nil, fmt.Errorf("unknown flag --%s", name)
		case takesValue && !hasVal:
			if i+1 >= len(args) {
				return nil, nil, fmt.Errorf("--%s needs a value", name)
			}
			i++
			val = args[i]
		case !takesValue && hasVal:
			return nil, nil, fmt.Errorf("--%s takes no value", name)
		}
		flags[name] = val
	}
	return pos, flags, nil
}

func badUsage(stderr io.Writer, err error) int {
	if err != nil {
		fmt.Fprintln(stderr, err)
	}
	fmt.Fprint(stderr, usage)
	return 2
}

func cmdDecode(args []string, stdout, stderr io.Writer) int {
	pos, fl, err := parseArgs(args, map[string]bool{"hex": false, "pretty": false})
	if err != nil || len(pos) != 1 {
		return badUsage(stderr, err)
	}
	data, err := os.ReadFile(pos[0])
	if err != nil {
		fmt.Fprintf(stderr, "decode: %v\n", err)
		return 2
	}
	if _, ok := fl["hex"]; ok {
		// Spaces and newlines in hex text are allowed.
		data, err = hex.DecodeString(strings.Join(strings.Fields(string(data)), ""))
		if err != nil {
			fmt.Fprintf(stderr, "decode: offset 0: bad hex text: %v\n", err)
			return 2
		}
	}
	p, err := spb.Decode(data)
	if err != nil {
		fmt.Fprintf(stderr, "decode: %v\n", err)
		return 2
	}
	out := p.JSON()
	if _, ok := fl["pretty"]; ok {
		var buf bytes.Buffer
		if err := json.Indent(&buf, out, "", "  "); err == nil {
			out = buf.Bytes()
		}
	}
	stdout.Write(out)
	fmt.Fprintln(stdout)
	return 0
}

func cmdCheck(args []string, stdout, stderr io.Writer) int {
	pos, fl, err := parseArgs(args, map[string]bool{"format": true, "min-severity": true})
	if err != nil || len(pos) != 1 {
		return badUsage(stderr, err)
	}
	format := "text"
	if v, ok := fl["format"]; ok {
		format = v
	}
	minSev := session.Info
	if v, ok := fl["min-severity"]; ok {
		minSev = v
	}
	if format != "text" && format != "json" {
		return badUsage(stderr, fmt.Errorf("bad --format %q", format))
	}
	if session.Rank(minSev) < 0 {
		return badUsage(stderr, fmt.Errorf("bad --min-severity %q", minSev))
	}
	f, err := os.Open(pos[0])
	if err != nil {
		fmt.Fprintf(stderr, "check: %v\n", err)
		return 2
	}
	defer f.Close()
	all, err := session.Check(f)
	if err != nil {
		fmt.Fprintf(stderr, "check: %v\n", err)
		return 2
	}
	shown := session.Filter(all, minSev)
	if format == "json" {
		if err := session.WriteJSON(stdout, pos[0], shown); err != nil {
			fmt.Fprintf(stderr, "check: %v\n", err)
			return 2
		}
	} else {
		session.WriteText(stdout, shown)
	}
	for _, x := range all {
		if x.Code == "SPB090" {
			return 2
		}
	}
	if c := session.Count(shown); c.Error+c.Warning > 0 {
		return 1
	}
	return 0
}

func cmdTopic(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		return badUsage(stderr, nil)
	}
	t, err := topic.Parse(args[0])
	if err != nil {
		fmt.Fprintf(stdout, "SPB001 %v\n", err)
		return 1
	}
	stdout.Write(t.JSON())
	fmt.Fprintln(stdout)
	return 0
}

func cmdGen(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		return badUsage(stderr, nil)
	}
	if err := synth.WriteSamples(args[0]); err != nil {
		fmt.Fprintf(stderr, "gen-samples: %v\n", err)
		return 2
	}
	for _, f := range synth.Samples() {
		fmt.Fprintf(stdout, "wrote %s\n", f.Name)
	}
	return 0
}

func cmdCodes(stdout io.Writer) int {
	for _, c := range session.Codes {
		fmt.Fprintf(stdout, "%s  %-7s  %s\n", c.Code, c.Severity, c.Text)
	}
	return 0
}
