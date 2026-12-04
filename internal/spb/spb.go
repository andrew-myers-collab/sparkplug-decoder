// Package spb maps protobuf fields to the Sparkplug B Payload and Metric messages.
package spb

import (
	"fmt"

	"sparkplugdecoder/internal/wire"
)

// MaxPayload is the largest payload the decoder accepts (1 MiB).
const MaxPayload = 1 << 20

// Metric is one decoded Sparkplug B metric. Each Has flag records field presence.
type Metric struct {
	Name            string
	HasName         bool
	Alias           uint64
	HasAlias        bool
	Timestamp       uint64
	HasTimestamp    bool
	Datatype        uint32
	HasDatatype     bool
	IsHistorical    bool
	HasIsHistorical bool
	IsTransient     bool
	HasIsTransient  bool
	IsNull          bool
	HasIsNull       bool
	MetadataLen     int
	HasMetadata     bool
	PropertiesLen   int
	HasProperties   bool

	// ValueField is the field number of the value (10 to 19), or 0 for no value.
	ValueField int
	// ValueUint holds int, long, bool (0 or 1), and float or double bits.
	ValueUint uint64
	// ValueBytes holds string, bytes, and skipped message values.
	ValueBytes []byte
}

// Payload is one decoded Sparkplug B payload.
type Payload struct {
	Timestamp    uint64
	HasTimestamp bool
	Seq          uint64
	HasSeq       bool
	UUID         string
	HasUUID      bool
	Body         []byte
	HasBody      bool
	Metrics      []Metric
	// Unknown counts unknown fields in the payload and in all metrics.
	Unknown int
}

// Expected wire types of the known fields.
var payloadTypes = map[int]int{1: wire.Varint, 2: wire.Len, 3: wire.Varint, 4: wire.Len, 5: wire.Len}

var metricTypes = map[int]int{
	1: wire.Len, 2: wire.Varint, 3: wire.Varint, 4: wire.Varint, 5: wire.Varint,
	6: wire.Varint, 7: wire.Varint, 8: wire.Len, 9: wire.Len,
	10: wire.Varint, 11: wire.Varint, 12: wire.I32, 13: wire.I64, 14: wire.Varint,
	15: wire.Len, 16: wire.Len, 17: wire.Len, 18: wire.Len, 19: wire.Len,
}

// checkType returns an error when a known field has the wrong wire type (rule W5).
// It returns known=false for an unknown field number.
func checkType(types map[int]int, f wire.Field) (known bool, err error) {
	want, ok := types[f.Num]
	if !ok {
		return false, nil
	}
	if f.Type != want {
		return true, &wire.Error{Offset: f.Offset, Msg: fmt.Sprintf("field %d: wire type %d, want %d", f.Num, f.Type, want)}
	}
	return true, nil
}

// Decode decodes one Sparkplug B payload. Errors are *wire.Error values.
func Decode(b []byte) (*Payload, error) {
	if len(b) > MaxPayload {
		return nil, &wire.Error{Offset: 0, Msg: "payload larger than 1 MiB"}
	}
	p := &Payload{Metrics: []Metric{}}
	r := wire.NewReader(b)
	for !r.Done() {
		f, err := r.Next()
		if err != nil {
			return nil, err
		}
		known, err := checkType(payloadTypes, f)
		if err != nil {
			return nil, err
		}
		if !known {
			p.Unknown++
			continue
		}
		// A repeated scalar field keeps the last value (rule W6).
		switch f.Num {
		case 1:
			p.Timestamp, p.HasTimestamp = f.Value, true
		case 2:
			sub, err := r.Sub(f)
			if err != nil {
				return nil, err
			}
			m, unknown, err := decodeMetric(sub)
			if err != nil {
				return nil, err
			}
			p.Unknown += unknown
			p.Metrics = append(p.Metrics, m)
		case 3:
			p.Seq, p.HasSeq = f.Value, true
		case 4:
			p.UUID, p.HasUUID = string(f.Bytes), true
		case 5:
			p.Body, p.HasBody = f.Bytes, true
		}
	}
	return p, nil
}

func decodeMetric(r *wire.Reader) (Metric, int, error) {
	var m Metric
	unknown := 0
	for !r.Done() {
		f, err := r.Next()
		if err != nil {
			return m, 0, err
		}
		known, err := checkType(metricTypes, f)
		if err != nil {
			return m, 0, err
		}
		if !known {
			unknown++
			continue
		}
		switch f.Num {
		case 1:
			m.Name, m.HasName = string(f.Bytes), true
		case 2:
			m.Alias, m.HasAlias = f.Value, true
		case 3:
			m.Timestamp, m.HasTimestamp = f.Value, true
		case 4:
			m.Datatype, m.HasDatatype = uint32(f.Value), true
		case 5:
			m.IsHistorical, m.HasIsHistorical = f.Value != 0, true
		case 6:
			m.IsTransient, m.HasIsTransient = f.Value != 0, true
		case 7:
			m.IsNull, m.HasIsNull = f.Value != 0, true
		case 8:
			m.MetadataLen, m.HasMetadata = len(f.Bytes), true
		case 9:
			m.PropertiesLen, m.HasProperties = len(f.Bytes), true
		default:
			// Fields 10 to 19 are one value; the last one wins.
			m.ValueField = f.Num
			m.ValueUint = f.Value
			m.ValueBytes = f.Bytes
			if f.Num == FieldInt {
				// int_value is a uint32 field.
				m.ValueUint = uint64(uint32(f.Value))
			}
			if f.Num == FieldBool && f.Value != 0 {
				m.ValueUint = 1
			}
		}
	}
	return m, unknown, nil
}
