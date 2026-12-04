// Package session checks a JSON Lines capture of Sparkplug B messages.
package session

import (
	"bufio"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"sparkplugdecoder/internal/spb"
	"sparkplugdecoder/internal/topic"
)

// Finding is one result of a check.
type Finding struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Line     int    `json:"line"`
	Topic    string `json:"topic"`
	Message  string `json:"message"`
}

type metricInfo struct {
	name     string
	datatype uint32
	hasType  bool
}

// birth holds the metrics of one BIRTH message.
type birth struct {
	byName  map[string]metricInfo
	byAlias map[uint64]metricInfo
}

type device struct {
	online bool
	b      birth
}

type node struct {
	online   bool
	born     bool
	bdSeq    uint64
	hasBdSeq bool
	lastSeq  int // -1 when not known
	b        birth
	devices  map[string]*device
}

type checker struct {
	nodes map[string]*node
	out   []Finding
	line  int
	topic string
}

type capLine struct {
	TS          string          `json:"ts"`
	Topic       string          `json:"topic"`
	PayloadHex  *string         `json:"payload_hex"`
	PayloadB64  *string         `json:"payload_b64"`
	PayloadJSON json.RawMessage `json:"payload_json"`
}

// Check reads a capture and returns the findings in capture order.
// The error is only for a read error; bad lines give SPB090 findings.
func Check(r io.Reader) ([]Finding, error) {
	c := &checker{nodes: map[string]*node{}, out: []Finding{}}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 8<<20)
	n := 0
	for sc.Scan() {
		n++
		text := strings.TrimSpace(strings.TrimPrefix(sc.Text(), "\xef\xbb\xbf"))
		if text == "" {
			continue
		}
		c.line, c.topic = n, ""
		c.checkLine(text)
	}
	return c.out, sc.Err()
}

func (c *checker) addf(code, format string, args ...any) {
	c.out = append(c.out, Finding{
		Code:     code,
		Severity: SeverityOf(code),
		Line:     c.line,
		Topic:    c.topic,
		Message:  fmt.Sprintf(format, args...),
	})
}

func (c *checker) checkLine(text string) {
	var l capLine
	if err := json.Unmarshal([]byte(text), &l); err != nil {
		c.addf("SPB090", "line is not valid JSON: %v", err)
		return
	}
	c.topic = l.Topic
	t, err := topic.Parse(l.Topic)
	if err != nil {
		c.addf("SPB001", "%v", err)
		return
	}
	var raw []byte
	switch {
	case l.PayloadHex != nil:
		raw, err = hex.DecodeString(*l.PayloadHex)
		if err != nil {
			c.addf("SPB013", "payload_hex: %v", err)
			return
		}
	case l.PayloadB64 != nil:
		raw, err = base64.StdEncoding.DecodeString(*l.PayloadB64)
		if err != nil {
			c.addf("SPB013", "payload_b64: %v", err)
			return
		}
	case t.Type == topic.STATE && len(l.PayloadJSON) > 0:
		raw = l.PayloadJSON
	default:
		c.addf("SPB090", "line has no payload")
		return
	}
	if t.Type == topic.STATE {
		c.checkState(raw)
		return
	}
	p, err := spb.Decode(raw)
	if err != nil {
		c.addf("SPB013", "%v", err)
		return
	}
	if p.Unknown > 0 {
		c.addf("SPB020", "%d unknown fields", p.Unknown)
	}
	n := c.nodes[t.Node()]
	if n == nil {
		n = &node{lastSeq: -1, devices: map[string]*device{}}
		c.nodes[t.Node()] = n
	}
	switch t.Type {
	case topic.NBIRTH:
		c.nbirth(n, p)
	case topic.NDEATH:
		c.ndeath(n, p)
	case topic.NCMD, topic.DCMD:
		// Commands get the decode checks only.
	default:
		c.inSession(n, t, p)
	}
}

// checkState checks a STATE payload (rule SPB030).
func (c *checker) checkState(raw []byte) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil || m == nil {
		c.addf("SPB030", "STATE payload is not a JSON object")
		return
	}
	online := strings.TrimSpace(string(m["online"]))
	if online != "true" && online != "false" {
		c.addf("SPB030", "STATE online is missing or not a Boolean")
		return
	}
	ts := strings.TrimSpace(string(m["timestamp"]))
	if _, err := strconv.ParseInt(ts, 10, 64); err != nil {
		c.addf("SPB030", "STATE timestamp is missing or not an integer")
	}
}

func findMetric(p *spb.Payload, name string) (spb.Metric, bool) {
	for _, m := range p.Metrics {
		if m.HasName && m.Name == name {
			return m, true
		}
	}
	return spb.Metric{}, false
}

func label(m spb.Metric) string {
	switch {
	case m.HasName:
		return strconv.Quote(m.Name)
	case m.HasAlias:
		return "alias " + strconv.FormatUint(m.Alias, 10)
	}
	return "(no name or alias)"
}

func intValue(m spb.Metric) bool {
	return m.ValueField == spb.FieldLong || m.ValueField == spb.FieldInt
}

func (c *checker) nbirth(n *node, p *spb.Payload) {
	if !p.HasTimestamp {
		c.addf("SPB010", "NBIRTH has no timestamp")
	}
	switch {
	case !p.HasSeq:
		c.addf("SPB002", "NBIRTH has no seq")
	case p.Seq > 255:
		c.addf("SPB002", "NBIRTH seq %d above 255", p.Seq)
	case p.Seq != 0:
		c.addf("SPB014", "NBIRTH seq %d is not 0", p.Seq)
	}
	bd, hasBd := findMetric(p, "bdSeq")
	if !hasBd || !bd.HasDatatype || bd.Datatype != spb.UInt64 {
		c.addf("SPB004", "NBIRTH has no bdSeq metric of type UInt64")
	}
	rb, ok := findMetric(p, "Node Control/Rebirth")
	if !ok || !rb.HasDatatype || rb.Datatype != spb.Boolean {
		c.addf("SPB011", "NBIRTH has no Node Control/Rebirth Boolean metric")
	}
	// A new NBIRTH starts a new node session.
	n.b = c.birthMetrics(p, "NBIRTH")
	n.online, n.born = true, true
	n.devices = map[string]*device{}
	n.hasBdSeq = hasBd && intValue(bd)
	n.bdSeq = bd.ValueUint
	n.lastSeq = -1
	if p.HasSeq {
		n.lastSeq = int(p.Seq % 256)
	}
}

func (c *checker) ndeath(n *node, p *spb.Payload) {
	bd, ok := findMetric(p, "bdSeq")
	if !ok {
		c.addf("SPB004", "NDEATH has no bdSeq metric")
	} else if n.online && n.hasBdSeq && intValue(bd) && bd.ValueUint != n.bdSeq {
		// A host ignores a stale death, so the session stays open.
		c.addf("SPB022", "NDEATH bdSeq %d differs from NBIRTH bdSeq %d; node stays online", bd.ValueUint, n.bdSeq)
		return
	}
	// A good NDEATH ends the node session and all its device sessions.
	n.online = false
	n.devices = map[string]*device{}
}

// inSession checks NDATA, DBIRTH, DDATA, and DDEATH.
func (c *checker) inSession(n *node, t topic.Topic, p *spb.Payload) {
	if !n.online {
		if n.born {
			c.addf("SPB005", "%s after NDEATH of node %s", t.Type, t.Node())
		} else {
			c.addf("SPB005", "%s before NBIRTH of node %s", t.Type, t.Node())
		}
		return
	}
	c.checkSeq(n, p)
	if t.Type != topic.DDEATH && !p.HasTimestamp {
		c.addf("SPB010", "%s has no timestamp", t.Type)
	}
	switch t.Type {
	case topic.NDATA:
		c.dataMetrics(p, n.b, "NBIRTH")
	case topic.DBIRTH:
		n.devices[t.Device] = &device{online: true, b: c.birthMetrics(p, "DBIRTH")}
	case topic.DDATA, topic.DDEATH:
		d := n.devices[t.Device]
		if d == nil || !d.online {
			c.addf("SPB006", "%s before DBIRTH of device %s", t.Type, t.Device)
			return
		}
		if t.Type == topic.DDEATH {
			d.online = false
			return
		}
		c.dataMetrics(p, d.b, "DBIRTH")
	}
}

// checkSeq checks seq against (previous + 1) mod 256, then resets to the received value.
func (c *checker) checkSeq(n *node, p *spb.Payload) {
	if !p.HasSeq {
		if n.lastSeq >= 0 {
			n.lastSeq = (n.lastSeq + 1) % 256
			c.addf("SPB003", "seq missing, expected %d", n.lastSeq)
		} else {
			c.addf("SPB003", "seq missing")
		}
		return
	}
	if n.lastSeq >= 0 {
		exp := (n.lastSeq + 1) % 256
		if p.Seq != uint64(exp) {
			c.addf("SPB003", "seq %d expected %d", p.Seq, exp)
		}
	}
	n.lastSeq = int(p.Seq % 256)
}

// birthMetrics records the metrics of a BIRTH and checks aliases and values.
func (c *checker) birthMetrics(p *spb.Payload, kind string) birth {
	b := birth{byName: map[string]metricInfo{}, byAlias: map[uint64]metricInfo{}}
	for _, m := range p.Metrics {
		info := metricInfo{name: m.Name, datatype: m.Datatype, hasType: m.HasDatatype}
		if m.HasAlias {
			if prev, dup := b.byAlias[m.Alias]; dup {
				c.addf("SPB008", "%s metrics %q and %q share alias %d", kind, prev.name, m.Name, m.Alias)
			} else {
				b.byAlias[m.Alias] = info
			}
		}
		if m.HasName {
			b.byName[m.Name] = info
		}
		c.valueChecks(m, m.Datatype, m.HasDatatype)
	}
	return b
}

// dataMetrics checks DATA metrics against the matching BIRTH.
func (c *checker) dataMetrics(p *spb.Payload, b birth, kind string) {
	for _, m := range p.Metrics {
		var info metricInfo
		var ok bool
		switch {
		case m.HasName:
			info, ok = b.byName[m.Name]
		case m.HasAlias:
			info, ok = b.byAlias[m.Alias]
		}
		if !ok {
			c.addf("SPB007", "metric %s not in %s", label(m), kind)
			continue
		}
		dt, hasDT := info.datatype, info.hasType
		if m.HasDatatype {
			if info.hasType && m.Datatype != info.datatype {
				c.addf("SPB009", "metric %s datatype %s differs from %s datatype %s",
					label(m), spb.TypeName(m.Datatype), kind, spb.TypeName(info.datatype))
			}
			dt, hasDT = m.Datatype, true
		}
		c.valueChecks(m, dt, hasDT)
	}
}

// valueChecks runs SPB021 and SPB012 for one metric with its effective data type.
func (c *checker) valueChecks(m spb.Metric, dt uint32, hasDT bool) {
	if !hasDT {
		return
	}
	if spb.Skipped(dt) {
		c.addf("SPB021", "metric %s has skipped type %s", label(m), spb.TypeName(dt))
	}
	if m.ValueField != 0 && !m.IsNull && !spb.Fits(dt, m.ValueField) {
		c.addf("SPB012", "metric %s: %s value in %s", label(m), spb.TypeName(dt), spb.FieldName(m.ValueField))
	}
}
