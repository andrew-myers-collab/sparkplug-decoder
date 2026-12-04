package spb_test

import (
	"math"
	"strings"
	"testing"

	"sparkplugdecoder/internal/spb"
	"sparkplugdecoder/internal/synth"
)

func value(t *testing.T, m spb.Metric) (string, string) {
	t.Helper()
	v, iso, ok := m.ValueJSON()
	if !ok {
		t.Fatal("no value")
	}
	return v, iso
}

func TestSignExtension(t *testing.T) {
	cases := []struct {
		name string
		dt   uint32
		v    uint64
		want string
	}{
		{"Int8 0xFB", spb.Int8, 0xFB, "-5"},
		{"Int8 0xFFFFFFFB", spb.Int8, 0xFFFFFFFB, "-5"},
		{"Int16 0xFFFB", spb.Int16, 0xFFFB, "-5"},
		{"Int16 0xFFFFFFFB", spb.Int16, 0xFFFFFFFB, "-5"},
		{"Int32 0xFFFFFFFB", spb.Int32, 0xFFFFFFFB, "-5"},
		{"Int32 -100000", spb.Int32, 0xFFFE7960, "-100000"},
		{"UInt8 0xFB stays positive", spb.UInt8, 0xFB, "251"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := spb.Metric{Datatype: c.dt, HasDatatype: true, ValueField: spb.FieldInt, ValueUint: c.v}
			if got, _ := value(t, m); got != c.want {
				t.Fatalf("got %s, want %s", got, c.want)
			}
		})
	}
}

func TestInt64Negative(t *testing.T) {
	cases := []struct {
		v    uint64
		want string
	}{
		{math.MaxUint64, "-1"},
		{0xFFFFFFFFFFFFFFFB, "-5"},
	}
	for _, c := range cases {
		m := spb.Metric{Datatype: spb.Int64, HasDatatype: true, ValueField: spb.FieldLong, ValueUint: c.v}
		if got, _ := value(t, m); got != c.want {
			t.Fatalf("got %s, want %s", got, c.want)
		}
	}
}

func TestDateTimeISO(t *testing.T) {
	m := spb.Metric{Datatype: spb.DateTime, HasDatatype: true, ValueField: spb.FieldLong, ValueUint: 1767225600000}
	v, iso := value(t, m)
	if v != "1767225600000" || iso != "2026-01-01T00:00:00.000Z" {
		t.Fatalf("got %s %s", v, iso)
	}
}

func TestSpecialFloats(t *testing.T) {
	cases := []struct {
		name  string
		field int
		bits  uint64
		want  string
	}{
		{"NaN double", spb.FieldDouble, math.Float64bits(math.NaN()), `"NaN"`},
		{"+Inf double", spb.FieldDouble, math.Float64bits(math.Inf(1)), `"+Inf"`},
		{"-Inf float", spb.FieldFloat, uint64(math.Float32bits(float32(math.Inf(-1)))), `"-Inf"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := spb.Metric{ValueField: c.field, ValueUint: c.bits}
			if got, _ := value(t, m); got != c.want {
				t.Fatalf("got %s, want %s", got, c.want)
			}
		})
	}
}

func TestBytesAsHex(t *testing.T) {
	m := spb.Metric{Datatype: spb.Bytes, HasDatatype: true, ValueField: spb.FieldBytes, ValueBytes: []byte{0xde, 0xad, 0x01}}
	if got, _ := value(t, m); got != `"dead01"` {
		t.Fatalf("got %s", got)
	}
}

func TestSkippedDataSet(t *testing.T) {
	p := synth.Payload{Metrics: []synth.Metric{
		synth.M("Table", 1, spb.DataSet, synth.Raw(spb.FieldDataSet, []byte{1, 2, 3})),
	}}
	d, err := spb.Decode(p.Encode())
	if err != nil {
		t.Fatal(err)
	}
	want := `"value":{"skipped":"DataSet","bytes":3}`
	if got := string(d.JSON()); !strings.Contains(got, want) {
		t.Fatalf("got %s, want it to hold %s", got, want)
	}
}

func TestJSONKeyOrder(t *testing.T) {
	p := synth.Payload{
		Timestamp: synth.T0, HasTimestamp: true, Seq: 0, HasSeq: true, UUID: "demo-uuid",
		Metrics: []synth.Metric{synth.M("bdSeq", 1, spb.UInt64, synth.Long(0))},
	}
	d, err := spb.Decode(p.Encode())
	if err != nil {
		t.Fatal(err)
	}
	want := `{"timestamp":1767225600000,"seq":0,"uuid":"demo-uuid","metrics":[{"name":"bdSeq","alias":1,"datatype":"UInt64","value":0}],"unknown_fields":0}`
	if got := string(d.JSON()); got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestHasFlags(t *testing.T) {
	// One metric (hand-written): alias 0 and is_null false; no other field.
	p, err := spb.Decode([]byte{0x12, 0x04, 0x10, 0x00, 0x38, 0x00})
	if err != nil {
		t.Fatal(err)
	}
	m := p.Metrics[0]
	if p.HasTimestamp || p.HasSeq || m.HasName || m.HasDatatype || !m.HasAlias || !m.HasIsNull || m.IsNull {
		t.Fatalf("wrong flags: %+v %+v", p, m)
	}
	want := `{"metrics":[{"alias":0,"is_null":false}],"unknown_fields":0}`
	if got := string(p.JSON()); got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestNegativeSample(t *testing.T) {
	p, err := spb.Decode(synth.Negative())
	if err != nil {
		t.Fatal(err)
	}
	got := string(p.JSON())
	for _, want := range []string{`"datatype":"Int8","value":-5`, `"datatype":"Int32","value":-100000`} {
		if !strings.Contains(got, want) {
			t.Fatalf("got %s, want it to hold %s", got, want)
		}
	}
}
