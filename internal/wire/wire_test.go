package wire_test

import (
	"errors"
	"math"
	"strings"
	"testing"

	"sparkplugdecoder/internal/spb"
	"sparkplugdecoder/internal/wire"
)

// All byte vectors in this file are written by hand.

func TestVarint(t *testing.T) {
	cases := []struct {
		name string
		in   []byte
		want uint64
	}{
		{"08 96 01 is field 1 = 150", []byte{0x08, 0x96, 0x01}, 150},
		{"zero", []byte{0x08, 0x00}, 0},
		{"max uint64 in 10 bytes", []byte{0x08, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x01}, math.MaxUint64},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f, err := wire.NewReader(c.in).Next()
			if err != nil {
				t.Fatal(err)
			}
			if f.Num != 1 || f.Type != wire.Varint || f.Value != c.want {
				t.Fatalf("got field %d type %d value %d, want field 1 type 0 value %d", f.Num, f.Type, f.Value, c.want)
			}
		})
	}
}

func TestErrors(t *testing.T) {
	cases := []struct {
		name   string
		in     []byte
		want   string
		offset int
	}{
		{"overflow: 10th byte above 0x01", []byte{0x08, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x02}, "varint overflow", 1},
		{"overflow: 11 bytes", []byte{0x08, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x01}, "varint overflow", 1},
		{"truncated varint", []byte{0x08, 0x96}, "truncated", 1},
		{"truncated LEN", []byte{0x12, 0x05, 0x01, 0x02}, "truncated", 2},
		{"truncated i64", []byte{0x09, 0x01, 0x02}, "truncated", 1},
		{"field 0", []byte{0x00, 0x01}, "field number 0", 0},
		{"group wire type 3 refused", []byte{0x0b}, "group wire type 3", 0},
		{"wire type 6 refused", []byte{0x0e}, "invalid wire type 6", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := wire.NewReader(c.in).Next()
			var we *wire.Error
			if !errors.As(err, &we) {
				t.Fatalf("got %v, want a *wire.Error", err)
			}
			if !strings.Contains(we.Msg, c.want) || we.Offset != c.offset {
				t.Fatalf("got %q, want %q at offset %d", err, c.want, c.offset)
			}
		})
	}
}

func TestI32FloatBits(t *testing.T) {
	// Field 12, wire type 5, 1.5 = 0x3FC00000 little-endian.
	f, err := wire.NewReader([]byte{0x65, 0x00, 0x00, 0xc0, 0x3f}).Next()
	if err != nil {
		t.Fatal(err)
	}
	if f.Num != 12 || f.Type != wire.I32 || math.Float32frombits(uint32(f.Value)) != 1.5 {
		t.Fatalf("got field %d type %d bits %#x", f.Num, f.Type, f.Value)
	}
}

func TestI64DoubleBits(t *testing.T) {
	// Field 13, wire type 1, -2.25 = 0xC002000000000000 little-endian.
	f, err := wire.NewReader([]byte{0x69, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x02, 0xc0}).Next()
	if err != nil {
		t.Fatal(err)
	}
	if f.Num != 13 || f.Type != wire.I64 || math.Float64frombits(f.Value) != -2.25 {
		t.Fatalf("got field %d type %d bits %#x", f.Num, f.Type, f.Value)
	}
}

func TestUnknownFieldSkipped(t *testing.T) {
	// Field 100 varint 5 (unknown), then field 1 = 150.
	p, err := spb.Decode([]byte{0xa0, 0x06, 0x05, 0x08, 0x96, 0x01})
	if err != nil {
		t.Fatal(err)
	}
	if p.Unknown != 1 || !p.HasTimestamp || p.Timestamp != 150 {
		t.Fatalf("got unknown %d timestamp %d", p.Unknown, p.Timestamp)
	}
}

func TestWrongWireTypeForKnownField(t *testing.T) {
	// Field 1 (timestamp) sent as LEN.
	_, err := spb.Decode([]byte{0x0a, 0x00})
	if err == nil || !strings.Contains(err.Error(), "wire type 2, want 0") {
		t.Fatalf("got %v", err)
	}
}

func TestDepthLimit(t *testing.T) {
	// Ten messages, each nested in field 1 of the one outside it.
	b := []byte{}
	for i := 0; i < 10; i++ {
		b = append([]byte{0x0a, byte(len(b))}, b...)
	}
	r := wire.NewReader(b)
	for i := 0; i < 10; i++ {
		f, err := r.Next()
		if err != nil {
			t.Fatal(err)
		}
		sub, err := r.Sub(f)
		if err != nil {
			if !strings.Contains(err.Error(), "depth") || r.Depth() != wire.MaxDepth {
				t.Fatalf("got %v at depth %d", err, r.Depth())
			}
			return
		}
		r = sub
	}
	t.Fatal("no depth error")
}

func TestEmptyInputIsEmptyPayload(t *testing.T) {
	p, err := spb.Decode([]byte{})
	if err != nil {
		t.Fatal(err)
	}
	if got := string(p.JSON()); got != `{"metrics":[],"unknown_fields":0}` {
		t.Fatalf("got %s", got)
	}
}

func TestLastValueWins(t *testing.T) {
	// seq (field 3) two times: 1 then 2.
	p, err := spb.Decode([]byte{0x18, 0x01, 0x18, 0x02})
	if err != nil {
		t.Fatal(err)
	}
	if p.Seq != 2 {
		t.Fatalf("got seq %d", p.Seq)
	}
}

func TestMetricsRepeat(t *testing.T) {
	// Two empty metrics (field 2).
	p, err := spb.Decode([]byte{0x12, 0x00, 0x12, 0x00})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Metrics) != 2 {
		t.Fatalf("got %d metrics", len(p.Metrics))
	}
}

func TestNestedErrorOffset(t *testing.T) {
	// A metric whose name (LEN 5) has no bytes; the error is at byte 4 of the input.
	_, err := spb.Decode([]byte{0x12, 0x02, 0x0a, 0x05})
	var we *wire.Error
	if !errors.As(err, &we) || we.Offset != 4 || we.Msg != "truncated" {
		t.Fatalf("got %v", err)
	}
}
