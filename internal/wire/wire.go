// Package wire reads the Protocol Buffers wire format by hand.
package wire

import (
	"encoding/binary"
	"fmt"
)

// Wire types that the decoder accepts.
const (
	Varint = 0
	I64    = 1
	Len    = 2
	I32    = 5
)

// MaxDepth is the maximum message nesting depth.
const MaxDepth = 8

// maxField is the largest legal protobuf field number.
const maxField = 1<<29 - 1

// Error is a decode error at a byte offset of the top-level input.
type Error struct {
	Offset int
	Msg    string
}

func (e *Error) Error() string {
	return fmt.Sprintf("offset %d: %s", e.Offset, e.Msg)
}

// Field is one decoded field. Varint, I64 and I32 values are in Value
// (I64 and I32 as raw bits); LEN values are in Bytes.
type Field struct {
	Num    int
	Type   int
	Value  uint64
	Bytes  []byte
	Offset int // offset of the tag
	Data   int // offset of the first value byte (LEN: after the length)
}

// Reader reads fields from one message.
type Reader struct {
	buf   []byte
	pos   int
	base  int
	depth int
}

// NewReader returns a reader for a top-level message.
func NewReader(b []byte) *Reader {
	return &Reader{buf: b, depth: 1}
}

// Done tells if all bytes are read.
func (r *Reader) Done() bool {
	return r.pos >= len(r.buf)
}

// Depth returns the nesting depth of the reader (top level is 1).
func (r *Reader) Depth() int {
	return r.depth
}

// Sub returns a reader for the bytes of a LEN field as a nested message.
func (r *Reader) Sub(f Field) (*Reader, error) {
	if f.Type != Len {
		return nil, &Error{f.Offset, fmt.Sprintf("field %d is not a message", f.Num)}
	}
	if r.depth+1 > MaxDepth {
		return nil, &Error{f.Offset, fmt.Sprintf("nesting depth above %d", MaxDepth)}
	}
	return &Reader{buf: f.Bytes, base: f.Data, depth: r.depth + 1}, nil
}

func (r *Reader) errAt(pos int, msg string) error {
	return &Error{r.base + pos, msg}
}

// varint reads 7 bits per byte, low group first (rule W1).
func (r *Reader) varint() (uint64, error) {
	start := r.pos
	var v uint64
	for i := 0; ; i++ {
		if r.pos >= len(r.buf) {
			return 0, r.errAt(start, "truncated varint")
		}
		b := r.buf[r.pos]
		// The 10th byte can hold only 1 bit; an 11th byte is never legal.
		if i == 9 && b > 1 {
			return 0, r.errAt(start, "varint overflow")
		}
		r.pos++
		v |= uint64(b&0x7f) << (7 * i)
		if b < 0x80 {
			return v, nil
		}
	}
}

// Next reads the next field.
func (r *Reader) Next() (Field, error) {
	var f Field
	f.Offset = r.base + r.pos
	tag, err := r.varint()
	if err != nil {
		return f, err
	}
	num := tag >> 3
	f.Type = int(tag & 7)
	if num == 0 {
		return f, &Error{f.Offset, "field number 0"}
	}
	if num > maxField {
		return f, &Error{f.Offset, "field number too large"}
	}
	f.Num = int(num)
	f.Data = r.base + r.pos
	switch f.Type {
	case Varint:
		f.Value, err = r.varint()
		if err != nil {
			return f, err
		}
	case I64:
		if len(r.buf)-r.pos < 8 {
			return f, r.errAt(r.pos, "truncated")
		}
		f.Value = binary.LittleEndian.Uint64(r.buf[r.pos:])
		r.pos += 8
	case I32:
		if len(r.buf)-r.pos < 4 {
			return f, r.errAt(r.pos, "truncated")
		}
		f.Value = uint64(binary.LittleEndian.Uint32(r.buf[r.pos:]))
		r.pos += 4
	case Len:
		n, err := r.varint()
		if err != nil {
			return f, err
		}
		if n > uint64(len(r.buf)-r.pos) {
			return f, r.errAt(r.pos, "truncated")
		}
		f.Data = r.base + r.pos
		f.Bytes = r.buf[r.pos : r.pos+int(n)]
		r.pos += int(n)
	case 3, 4:
		return f, &Error{f.Offset, fmt.Sprintf("group wire type %d not supported", f.Type)}
	default:
		return f, &Error{f.Offset, fmt.Sprintf("invalid wire type %d", f.Type)}
	}
	return f, nil
}
