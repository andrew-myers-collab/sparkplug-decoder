package session_test

import (
	"bytes"
	"strings"
	"testing"

	"sparkplugdecoder/internal/session"
	"sparkplugdecoder/internal/spb"
	"sparkplugdecoder/internal/synth"
)

const g = "spBv1.0/DemoGroup/"

func line(topic string, p synth.Payload) string {
	return synth.Line(0, topic, p.Encode())
}

func birth(node string) string {
	return line(g+"NBIRTH/"+node, synth.NodeBirth(synth.T0, 0, 0))
}

func data(seq uint64, metrics ...synth.Metric) synth.Payload {
	return synth.Data(synth.T0, seq, metrics...)
}

func check(t *testing.T, lines ...string) []session.Finding {
	t.Helper()
	fs, err := session.Check(strings.NewReader(strings.Join(lines, "\n") + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	return fs
}

func codes(fs []session.Finding) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.Code)
	}
	return out
}

func TestCodes(t *testing.T) {
	noBdSeq := synth.NodeBirth(synth.T0, 0, 0)
	noBdSeq.Metrics = noBdSeq.Metrics[1:]
	dupAlias := synth.NodeBirth(synth.T0, 0, 0)
	dupAlias.Metrics[3].Alias = 3
	floatTyped := synth.A(3, synth.Float(2))
	floatTyped.Type = spb.Float
	noTS := data(1, synth.A(3, synth.Double(2)))
	noTS.HasTimestamp = false
	noRebirth := synth.NodeBirth(synth.T0, 0, 0)
	noRebirth.Metrics = append(noRebirth.Metrics[:1], noRebirth.Metrics[2:]...)
	extra := synth.NodeBirth(synth.T0, 0, 0)
	extra.Extra = []byte{0x98, 0x06, 0x01}
	dataSet := synth.NodeBirth(synth.T0, 0, 0)
	dataSet.Metrics = append(dataSet.Metrics, synth.M("Table", 6, spb.DataSet, synth.Raw(spb.FieldDataSet, []byte{1})))

	cases := []struct {
		name  string
		lines []string
		code  string
		msg   string
	}{
		{"SPB001 bad topic", []string{line(g+"NFOO/N1", synth.NodeBirth(synth.T0, 0, 0))}, "SPB001", "unknown message type"},
		{"SPB002 seq 300", []string{line(g+"NBIRTH/N1", synth.NodeBirth(synth.T0, 300, 0))}, "SPB002", "300"},
		{"SPB003 seq gap", []string{birth("N1"), line(g+"NDATA/N1", data(1)), line(g+"NDATA/N1", data(3))}, "SPB003", "seq 3 expected 2"},
		{"SPB004 NBIRTH without bdSeq", []string{line(g+"NBIRTH/N1", noBdSeq)}, "SPB004", "NBIRTH"},
		{"SPB004 NDEATH without bdSeq", []string{birth("N1"), line(g+"NDEATH/N1", synth.Payload{})}, "SPB004", "NDEATH"},
		{"SPB005 before NBIRTH", []string{line(g+"NDATA/N1", data(1))}, "SPB005", "before NBIRTH"},
		{"SPB005 after NDEATH", []string{birth("N1"), line(g+"NDEATH/N1", synth.NodeDeath(0)), line(g+"NDATA/N1", data(1))}, "SPB005", "after NDEATH"},
		{"SPB006 DDATA before DBIRTH", []string{birth("N1"), line(g+"DDATA/N1/D1", data(1))}, "SPB006", "D1"},
		{"SPB007 unknown alias", []string{birth("N1"), line(g+"NDATA/N1", data(1, synth.A(9, synth.Double(2))))}, "SPB007", "alias 9"},
		{"SPB008 shared alias", []string{line(g+"NBIRTH/N1", dupAlias)}, "SPB008", "alias 3"},
		{"SPB009 datatype differs", []string{birth("N1"), line(g+"NDATA/N1", data(1, floatTyped))}, "SPB009", "Float"},
		{"SPB010 no timestamp", []string{birth("N1"), line(g+"NDATA/N1", noTS)}, "SPB010", "timestamp"},
		{"SPB011 no rebirth metric", []string{line(g+"NBIRTH/N1", noRebirth)}, "SPB011", "Rebirth"},
		{"SPB012 Double with int_value", []string{birth("N1"), line(g+"NDATA/N1", data(1, synth.A(3, synth.Int(7))))}, "SPB012", "int_value"},
		{"SPB013 truncated LEN", []string{synth.Line(0, g+"NDATA/N1", []byte{0x12, 0x05, 0x01})}, "SPB013", "truncated"},
		{"SPB014 NBIRTH seq not 0", []string{line(g+"NBIRTH/N1", synth.NodeBirth(synth.T0, 3, 0))}, "SPB014", "3"},
		{"SPB020 unknown field", []string{line(g+"NBIRTH/N1", extra)}, "SPB020", "1 unknown"},
		{"SPB021 DataSet metric", []string{line(g+"NBIRTH/N1", dataSet)}, "SPB021", "DataSet"},
		{"SPB022 stale NDEATH", []string{line(g+"NBIRTH/N1", synth.NodeBirth(synth.T0, 0, 5)), line(g+"NDEATH/N1", synth.NodeDeath(4))}, "SPB022", "bdSeq 4"},
		{"SPB030 bad STATE", []string{synth.StateLine(0, "spBv1.0/STATE/H1", `{"online":1,"timestamp":5}`)}, "SPB030", "online"},
		{"SPB090 not JSON", []string{"not json"}, "SPB090", "JSON"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fs := check(t, c.lines...)
			for _, f := range fs {
				if f.Code == c.code && strings.Contains(f.Message, c.msg) {
					if f.Severity != session.SeverityOf(c.code) {
						t.Fatalf("severity %s", f.Severity)
					}
					return
				}
			}
			t.Fatalf("no %s with %q in %+v", c.code, c.msg, fs)
		})
	}
}

func TestGoodCaptureHasNoFinding(t *testing.T) {
	fs, err := session.Check(bytes.NewReader(synth.Good()))
	if err != nil {
		t.Fatal(err)
	}
	if len(fs) != 0 {
		t.Fatalf("got %+v", fs)
	}
}

func TestBadCaptureHasEachPlantedCode(t *testing.T) {
	fs, err := session.Check(bytes.NewReader(synth.Bad()))
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(codes(fs), " ")
	want := strings.Join(synth.BadCodes, " ")
	if got != want {
		t.Fatalf("got  %s\nwant %s\n%+v", got, want, fs)
	}
}

func TestSeqWrapIsFine(t *testing.T) {
	lines := []string{birth("N1")}
	for s := 1; s <= 255; s++ {
		lines = append(lines, line(g+"NDATA/N1", data(uint64(s))))
	}
	lines = append(lines, line(g+"NDATA/N1", data(0)))
	if fs := check(t, lines...); len(fs) != 0 {
		t.Fatalf("got %+v", fs)
	}
}

func TestStaleDeathKeepsSession(t *testing.T) {
	fs := check(t,
		line(g+"NBIRTH/N1", synth.NodeBirth(synth.T0, 0, 5)),
		line(g+"NDEATH/N1", synth.NodeDeath(4)),
		line(g+"NDATA/N1", data(1)),
	)
	if got := strings.Join(codes(fs), " "); got != "SPB022" {
		t.Fatalf("got %s", got)
	}
}

func TestTextFormat(t *testing.T) {
	fs := []session.Finding{{Code: "SPB003", Severity: "error", Line: 7, Topic: "spBv1.0/DemoGroup/NDATA/Edge1", Message: "seq 5 expected 4"}}
	var b bytes.Buffer
	session.WriteText(&b, fs)
	want := "SPB003 error  line 7  spBv1.0/DemoGroup/NDATA/Edge1  seq 5 expected 4\nfindings: 1 error, 0 warning, 0 info\n"
	if b.String() != want {
		t.Fatalf("got %q", b.String())
	}
}
