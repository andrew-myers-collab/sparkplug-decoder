package spb

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"math"
	"strconv"
	"time"
)

// obj writes JSON object keys in a fixed order.
type obj struct {
	b *bytes.Buffer
	n int
}

func (o *obj) key(k string) {
	if o.n > 0 {
		o.b.WriteByte(',')
	}
	o.n++
	o.b.WriteString(jstr(k))
	o.b.WriteByte(':')
}

func jstr(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func skippedJSON(kind string, n int) string {
	return `{"skipped":` + jstr(kind) + `,"bytes":` + strconv.Itoa(n) + `}`
}

// FormatFloat prints a float as a JSON number, or NaN and infinity as strings.
func FormatFloat(f float64, bits int) string {
	switch {
	case math.IsNaN(f):
		return `"NaN"`
	case math.IsInf(f, 1):
		return `"+Inf"`
	case math.IsInf(f, -1):
		return `"-Inf"`
	}
	return strconv.FormatFloat(f, 'g', -1, bits)
}

// ISO returns a UTC time text for milliseconds since the epoch.
func ISO(ms uint64) string {
	return time.UnixMilli(int64(ms)).UTC().Format("2006-01-02T15:04:05.000Z")
}

// ValueJSON returns the JSON text of the metric value and, for DateTime, the ISO time.
// It returns ok=false when the metric has no value field.
func (m Metric) ValueJSON() (value string, iso string, ok bool) {
	v := m.ValueUint
	switch m.ValueField {
	case 0:
		return "", "", false
	case FieldInt:
		// Signed types take the low bits and sign-extend.
		switch m.Datatype {
		case Int8:
			return strconv.FormatInt(int64(int8(v)), 10), "", true
		case Int16:
			return strconv.FormatInt(int64(int16(v)), 10), "", true
		case Int32:
			return strconv.FormatInt(int64(int32(v)), 10), "", true
		case UInt8:
			return strconv.FormatUint(uint64(uint8(v)), 10), "", true
		case UInt16:
			return strconv.FormatUint(uint64(uint16(v)), 10), "", true
		}
		return strconv.FormatUint(v, 10), "", true
	case FieldLong:
		if m.Datatype == Int64 {
			return strconv.FormatInt(int64(v), 10), "", true
		}
		if m.Datatype == DateTime {
			return strconv.FormatUint(v, 10), ISO(v), true
		}
		return strconv.FormatUint(v, 10), "", true
	case FieldFloat:
		return FormatFloat(float64(math.Float32frombits(uint32(v))), 32), "", true
	case FieldDouble:
		return FormatFloat(math.Float64frombits(v), 64), "", true
	case FieldBool:
		return strconv.FormatBool(v != 0), "", true
	case FieldString:
		return jstr(string(m.ValueBytes)), "", true
	case FieldBytes:
		return jstr(hex.EncodeToString(m.ValueBytes)), "", true
	case FieldDataSet:
		return skippedJSON("DataSet", len(m.ValueBytes)), "", true
	case FieldTemplate:
		return skippedJSON("Template", len(m.ValueBytes)), "", true
	}
	return skippedJSON("Extension", len(m.ValueBytes)), "", true
}

func (m Metric) writeJSON(b *bytes.Buffer) {
	o := &obj{b: b}
	b.WriteByte('{')
	if m.HasName {
		o.key("name")
		b.WriteString(jstr(m.Name))
	}
	if m.HasAlias {
		o.key("alias")
		b.WriteString(strconv.FormatUint(m.Alias, 10))
	}
	if m.HasTimestamp {
		o.key("timestamp")
		b.WriteString(strconv.FormatUint(m.Timestamp, 10))
	}
	if m.HasDatatype {
		o.key("datatype")
		b.WriteString(jstr(TypeName(m.Datatype)))
	}
	if m.HasIsHistorical {
		o.key("is_historical")
		b.WriteString(strconv.FormatBool(m.IsHistorical))
	}
	if m.HasIsTransient {
		o.key("is_transient")
		b.WriteString(strconv.FormatBool(m.IsTransient))
	}
	if m.HasIsNull {
		o.key("is_null")
		b.WriteString(strconv.FormatBool(m.IsNull))
	}
	if v, iso, ok := m.ValueJSON(); ok {
		o.key("value")
		b.WriteString(v)
		if iso != "" {
			o.key("iso")
			b.WriteString(jstr(iso))
		}
	} else if m.IsNull {
		o.key("value")
		b.WriteString("null")
	}
	if m.HasMetadata {
		o.key("metadata")
		b.WriteString(skippedJSON("MetaData", m.MetadataLen))
	}
	if m.HasProperties {
		o.key("properties")
		b.WriteString(skippedJSON("PropertySet", m.PropertiesLen))
	}
	b.WriteByte('}')
}

// JSON returns the compact JSON of the payload with keys in a fixed order.
func (p *Payload) JSON() []byte {
	var b bytes.Buffer
	o := &obj{b: &b}
	b.WriteByte('{')
	if p.HasTimestamp {
		o.key("timestamp")
		b.WriteString(strconv.FormatUint(p.Timestamp, 10))
	}
	if p.HasSeq {
		o.key("seq")
		b.WriteString(strconv.FormatUint(p.Seq, 10))
	}
	if p.HasUUID {
		o.key("uuid")
		b.WriteString(jstr(p.UUID))
	}
	if p.HasBody {
		o.key("body")
		b.WriteString(jstr(hex.EncodeToString(p.Body)))
	}
	o.key("metrics")
	b.WriteByte('[')
	for i, m := range p.Metrics {
		if i > 0 {
			b.WriteByte(',')
		}
		m.writeJSON(&b)
	}
	b.WriteByte(']')
	o.key("unknown_fields")
	b.WriteString(strconv.Itoa(p.Unknown))
	b.WriteByte('}')
	return b.Bytes()
}
