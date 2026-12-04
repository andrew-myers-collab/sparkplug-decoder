// Package synth encodes synthetic Sparkplug B payloads for samples, tests, and the demo only.
package synth

import (
	"encoding/binary"
	"math"

	"sparkplugdecoder/internal/spb"
	"sparkplugdecoder/internal/wire"
)

// T0 is the base payload timestamp: 2026-01-01T00:00:00Z in ms.
const T0 = 1767225600000

// Value is one metric value: the field number and its data.
type Value struct {
	Field int
	U     uint64
	B     []byte
}

// Int returns an int_value (uint32).
func Int(v uint32) Value { return Value{Field: spb.FieldInt, U: uint64(v)} }

// IntSigned returns an int_value that holds a negative number in 32 bits.
func IntSigned(v int32) Value { return Int(uint32(v)) }

// Long returns a long_value (uint64).
func Long(v uint64) Value { return Value{Field: spb.FieldLong, U: v} }

// Float returns a float_value.
func Float(f float32) Value { return Value{Field: spb.FieldFloat, U: uint64(math.Float32bits(f))} }

// Double returns a double_value.
func Double(f float64) Value { return Value{Field: spb.FieldDouble, U: math.Float64bits(f)} }

// Bool returns a boolean_value.
func Bool(b bool) Value {
	if b {
		return Value{Field: spb.FieldBool, U: 1}
	}
	return Value{Field: spb.FieldBool}
}

// Str returns a string_value.
func Str(s string) Value { return Value{Field: spb.FieldString, B: []byte(s)} }

// Raw returns a LEN value in the given field (bytes, DataSet, Template, extension).
func Raw(field int, b []byte) Value { return Value{Field: field, B: b} }

// Metric is a metric to encode. Empty Name and zero Type are left out.
type Metric struct {
	Name     string
	Alias    uint64
	HasAlias bool
	Type     uint32
	IsNull   bool
	Value    Value
}

// Payload is a payload to encode. Extra bytes go at the end as they are.
type Payload struct {
	Timestamp    uint64
	HasTimestamp bool
	Seq          uint64
	HasSeq       bool
	UUID         string
	Metrics      []Metric
	Extra        []byte
}

func appendVarint(b []byte, v uint64) []byte {
	for v >= 0x80 {
		b = append(b, byte(v)|0x80)
		v >>= 7
	}
	return append(b, byte(v))
}

func appendTag(b []byte, field, wt int) []byte {
	return appendVarint(b, uint64(field)<<3|uint64(wt))
}

func appendLen(b []byte, field int, data []byte) []byte {
	b = appendTag(b, field, wire.Len)
	b = appendVarint(b, uint64(len(data)))
	return append(b, data...)
}

func appendUint(b []byte, field int, v uint64) []byte {
	return appendVarint(appendTag(b, field, wire.Varint), v)
}

// Encode returns the protobuf bytes of the metric.
func (m Metric) Encode() []byte {
	var b []byte
	if m.Name != "" {
		b = appendLen(b, 1, []byte(m.Name))
	}
	if m.HasAlias {
		b = appendUint(b, 2, m.Alias)
	}
	if m.Type != 0 {
		b = appendUint(b, 4, uint64(m.Type))
	}
	if m.IsNull {
		b = appendUint(b, 7, 1)
	}
	v := m.Value
	switch v.Field {
	case 0:
	case spb.FieldInt, spb.FieldLong, spb.FieldBool:
		b = appendUint(b, v.Field, v.U)
	case spb.FieldFloat:
		b = appendTag(b, v.Field, wire.I32)
		b = binary.LittleEndian.AppendUint32(b, uint32(v.U))
	case spb.FieldDouble:
		b = appendTag(b, v.Field, wire.I64)
		b = binary.LittleEndian.AppendUint64(b, v.U)
	default:
		b = appendLen(b, v.Field, v.B)
	}
	return b
}

// Encode returns the protobuf bytes of the payload.
func (p Payload) Encode() []byte {
	var b []byte
	if p.HasTimestamp {
		b = appendUint(b, 1, p.Timestamp)
	}
	for _, m := range p.Metrics {
		b = appendLen(b, 2, m.Encode())
	}
	if p.HasSeq {
		b = appendUint(b, 3, p.Seq)
	}
	if p.UUID != "" {
		b = appendLen(b, 4, []byte(p.UUID))
	}
	return append(b, p.Extra...)
}

// M returns a metric with a name, an alias, a data type, and a value.
func M(name string, alias uint64, typ uint32, v Value) Metric {
	return Metric{Name: name, Alias: alias, HasAlias: true, Type: typ, Value: v}
}

// A returns a DATA metric that gives only an alias and a value.
func A(alias uint64, v Value) Metric {
	return Metric{Alias: alias, HasAlias: true, Value: v}
}

// NodeBirth returns a complete NBIRTH payload for the demo line.
func NodeBirth(ts, seq, bdSeq uint64) Payload {
	return Payload{
		Timestamp: ts, HasTimestamp: true, Seq: seq, HasSeq: true,
		Metrics: []Metric{
			M("bdSeq", 1, spb.UInt64, Long(bdSeq)),
			M("Node Control/Rebirth", 2, spb.Boolean, Bool(false)),
			M("Line/Speed", 3, spb.Double, Double(1.5)),
			M("Line/Count", 4, spb.Int32, Int(0)),
			M("Line/State", 5, spb.String, Str("IDLE")),
		},
	}
}

// DeviceBirth returns a DBIRTH payload for the demo device.
func DeviceBirth(ts, seq uint64) Payload {
	return Payload{
		Timestamp: ts, HasTimestamp: true, Seq: seq, HasSeq: true,
		Metrics: []Metric{
			M("Fill/Level", 6, spb.Float, Float(72.5)),
			M("Fill/Count", 7, spb.UInt32, Int(0)),
			M("Fill/Temp", 8, spb.Int16, IntSigned(-12)),
			M("Fill/Started", 10, spb.DateTime, Long(T0)),
		},
	}
}

// NodeDeath returns an NDEATH payload with a bdSeq metric.
func NodeDeath(bdSeq uint64) Payload {
	return Payload{Metrics: []Metric{{Name: "bdSeq", Type: spb.UInt64, Value: Long(bdSeq)}}}
}

// Data returns a DATA payload with a timestamp, a seq, and metrics.
func Data(ts, seq uint64, metrics ...Metric) Payload {
	return Payload{Timestamp: ts, HasTimestamp: true, Seq: seq, HasSeq: true, Metrics: metrics}
}
