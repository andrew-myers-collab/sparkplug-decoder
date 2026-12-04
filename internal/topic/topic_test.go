package topic

import (
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	cases := []struct {
		name string
		in   string
		json string // expected JSON when valid
		err  string // part of the reason when not valid
	}{
		{"node form", "spBv1.0/G1/NDATA/N1", `{"namespace":"spBv1.0","group":"G1","type":"NDATA","edge":"N1"}`, ""},
		{"device form", "spBv1.0/G1/DDATA/N1/D1", `{"namespace":"spBv1.0","group":"G1","type":"DDATA","edge":"N1","device":"D1"}`, ""},
		{"STATE", "spBv1.0/STATE/Host1", `{"namespace":"spBv1.0","type":"STATE","host":"Host1"}`, ""},
		{"missing device", "spBv1.0/G1/DDATA/N1", "", "needs a device ID"},
		{"extra device on node type", "spBv1.0/G1/NDATA/N1/D1", "", "must not have a device ID"},
		{"bad namespace", "spAv1.0/G1/NDATA/N1", "", "namespace"},
		{"plus in an ID", "spBv1.0/G+1/NDATA/N1", "", "+ or #"},
		{"empty ID", "spBv1.0//NDATA/N1", "", "is empty"},
		{"unknown type", "spBv1.0/G1/NFOO/N1", "", "unknown message type"},
		{"too few levels", "spBv1.0/G1/NDATA", "", "levels"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := Parse(c.in)
			if c.err != "" {
				if err == nil || !strings.Contains(err.Error(), c.err) {
					t.Fatalf("got %v, want an error with %q", err, c.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if string(got.JSON()) != c.json {
				t.Fatalf("got %s, want %s", got.JSON(), c.json)
			}
		})
	}
}
