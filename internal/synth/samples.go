package synth

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"sparkplugdecoder/internal/spb"
)

// File is one sample file.
type File struct {
	Name string
	Data []byte
}

const group = "spBv1.0/DemoGroup/"

type capLine struct {
	TS          string          `json:"ts"`
	Topic       string          `json:"topic"`
	PayloadHex  *string         `json:"payload_hex,omitempty"`
	PayloadJSON json.RawMessage `json:"payload_json,omitempty"`
}

// TS returns a capture time text: 2026-11-02T08:00:00Z plus n x 100 ms.
func TS(n int) string {
	t := time.Date(2026, 11, 2, 8, 0, 0, 0, time.UTC).Add(time.Duration(n) * 100 * time.Millisecond)
	return t.Format("2006-01-02T15:04:05.000Z")
}

// Line returns one capture line with a hex payload.
func Line(n int, topic string, payload []byte) string {
	h := hex.EncodeToString(payload)
	b, _ := json.Marshal(capLine{TS: TS(n), Topic: topic, PayloadHex: &h})
	return string(b)
}

// StateLine returns one capture line with a JSON payload.
func StateLine(n int, topic, payloadJSON string) string {
	b, _ := json.Marshal(capLine{TS: TS(n), Topic: topic, PayloadJSON: json.RawMessage(payloadJSON)})
	return string(b)
}

// capture builds capture lines with a running line count.
type capture struct {
	lines []string
}

func (c *capture) ts() uint64 { return T0 + uint64(len(c.lines))*100 }

func (c *capture) add(topic string, p Payload) {
	c.lines = append(c.lines, Line(len(c.lines), topic, p.Encode()))
}

func (c *capture) raw(topic string, b []byte) {
	c.lines = append(c.lines, Line(len(c.lines), topic, b))
}

func (c *capture) state(topic, js string) {
	c.lines = append(c.lines, StateLine(len(c.lines), topic, js))
}

func (c *capture) text() []byte {
	return []byte(strings.Join(c.lines, "\n") + "\n")
}

// Good returns a capture with no finding.
func Good() []byte {
	c := &capture{}
	c.state("spBv1.0/STATE/DemoHost", `{"online":true,"timestamp":1767225600000}`)
	c.add(group+"NBIRTH/Edge1", NodeBirth(c.ts(), 0, 0))
	c.add(group+"DBIRTH/Edge1/Filler1", DeviceBirth(c.ts(), 1))
	for i := 0; i < 5; i++ {
		c.add(group+"DDATA/Edge1/Filler1", Data(c.ts(), uint64(2+i),
			A(6, Float(72.5+float32(i))), A(7, Int(uint32(i+1)))))
	}
	c.add(group+"NDATA/Edge1", Data(c.ts(), 7, A(3, Double(1.75)), A(4, Int(5))))
	c.add(group+"DDEATH/Edge1/Filler1", Data(c.ts(), 8))
	c.add(group+"NDEATH/Edge1", NodeDeath(0))
	return c.text()
}

// BadCodes lists the codes planted in Bad, in line order.
var BadCodes = []string{
	"SPB030", "SPB001", "SPB002", "SPB003", "SPB004", "SPB005", "SPB006", "SPB007",
	"SPB008", "SPB009", "SPB010", "SPB011", "SPB012", "SPB013", "SPB020", "SPB022",
}

// Bad returns a capture with one planted case for each code in BadCodes.
// Each case uses its own edge node, so the cases do not touch each other.
func Bad() []byte {
	c := &capture{}
	birth := func(node string) {
		c.add(group+"NBIRTH/"+node, NodeBirth(c.ts(), 0, 0))
	}
	// SPB030: online is not a Boolean.
	c.state("spBv1.0/STATE/DemoHost", `{"online":"yes","timestamp":1767225600000}`)
	// SPB001: unknown message type.
	c.add(group+"NFOO/Edge9", NodeBirth(c.ts(), 0, 0))
	// SPB002: NBIRTH seq above 255.
	c.add(group+"NBIRTH/SeqNode", NodeBirth(c.ts(), 300, 0))
	// SPB003: seq gap 4 to 6.
	birth("GapNode")
	for s := uint64(1); s <= 4; s++ {
		c.add(group+"NDATA/GapNode", Data(c.ts(), s, A(3, Double(2))))
	}
	c.add(group+"NDATA/GapNode", Data(c.ts(), 6, A(3, Double(2))))
	// SPB004: NBIRTH without bdSeq.
	p := NodeBirth(c.ts(), 0, 0)
	p.Metrics = p.Metrics[1:]
	c.add(group+"NBIRTH/NoBdSeq", p)
	// SPB005: NDATA with no NBIRTH.
	c.add(group+"NDATA/Ghost", Data(c.ts(), 1, A(3, Double(2))))
	// SPB006: DDATA with no DBIRTH.
	birth("DevNode")
	c.add(group+"DDATA/DevNode/Ghost1", Data(c.ts(), 1))
	// SPB007: alias 9 is not in the NBIRTH.
	birth("AliasNode")
	c.add(group+"NDATA/AliasNode", Data(c.ts(), 1, A(9, Double(2))))
	// SPB008: two metrics with alias 3.
	p = NodeBirth(c.ts(), 0, 0)
	p.Metrics[3].Alias = 3
	c.add(group+"NBIRTH/DupNode", p)
	// SPB009: DATA says Float, BIRTH says Double.
	birth("TypeNode")
	m := A(3, Float(2))
	m.Type = spb.Float
	c.add(group+"NDATA/TypeNode", Data(c.ts(), 1, m))
	// SPB010: NDATA without timestamp.
	birth("NoTsNode")
	p = Data(0, 1, A(3, Double(2)))
	p.HasTimestamp = false
	c.add(group+"NDATA/NoTsNode", p)
	// SPB011: NBIRTH without Node Control/Rebirth.
	p = NodeBirth(c.ts(), 0, 0)
	p.Metrics = append(p.Metrics[:1], p.Metrics[2:]...)
	c.add(group+"NBIRTH/NoRebirth", p)
	// SPB012: Double metric with int_value.
	birth("FitNode")
	c.add(group+"NDATA/FitNode", Data(c.ts(), 1, A(3, Int(7))))
	// SPB013: metrics LEN says 5 bytes, 1 byte follows.
	c.raw(group+"NDATA/TruncNode", []byte{0x12, 0x05, 0x01})
	// SPB020: unknown field 99 (varint) in the NBIRTH.
	p = NodeBirth(c.ts(), 0, 0)
	p.Extra = []byte{0x98, 0x06, 0x01}
	c.add(group+"NBIRTH/ExtraNode", p)
	// SPB022: NDEATH bdSeq 4 does not match NBIRTH bdSeq 5.
	c.add(group+"NBIRTH/StaleNode", NodeBirth(c.ts(), 0, 5))
	c.add(group+"NDEATH/StaleNode", NodeDeath(4))
	return c.text()
}

// Negative returns a payload with Int8 value -5 and Int32 value -100000.
func Negative() []byte {
	return Payload{
		Timestamp: T0, HasTimestamp: true, Seq: 0, HasSeq: true,
		Metrics: []Metric{
			M("Neg/Int8", 1, spb.Int8, IntSigned(-5)),
			M("Neg/Int32", 2, spb.Int32, IntSigned(-100000)),
		},
	}.Encode()
}

// HexText returns bytes as hex text, 16 bytes on each line.
func HexText(b []byte) []byte {
	var sb strings.Builder
	for i, x := range b {
		if i > 0 && i%16 == 0 {
			sb.WriteByte('\n')
		} else if i > 0 {
			sb.WriteByte(' ')
		}
		sb.WriteString(hex.EncodeToString([]byte{x}))
	}
	sb.WriteByte('\n')
	return []byte(sb.String())
}

// Samples returns all sample files.
func Samples() []File {
	nb := NodeBirth(T0, 0, 0).Encode()
	return []File{
		{"nbirth.bin", nb},
		{"nbirth.hex", HexText(nb)},
		{"good.jsonl", Good()},
		{"bad.jsonl", Bad()},
		{"negative.bin", Negative()},
	}
}

// WriteSamples writes all sample files to dir.
func WriteSamples(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, f := range Samples() {
		if err := os.WriteFile(filepath.Join(dir, f.Name), f.Data, 0o644); err != nil {
			return err
		}
	}
	return nil
}
