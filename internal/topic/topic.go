// Package topic parses Sparkplug B topic names.
package topic

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Namespace is the Sparkplug B topic namespace.
const Namespace = "spBv1.0"

// Message types.
const (
	NBIRTH = "NBIRTH"
	NDEATH = "NDEATH"
	NDATA  = "NDATA"
	NCMD   = "NCMD"
	DBIRTH = "DBIRTH"
	DDEATH = "DDEATH"
	DDATA  = "DDATA"
	DCMD   = "DCMD"
	STATE  = "STATE"
)

var nodeTypes = map[string]bool{NBIRTH: true, NDEATH: true, NDATA: true, NCMD: true}
var deviceTypes = map[string]bool{DBIRTH: true, DDEATH: true, DDATA: true, DCMD: true}

// Topic holds the parts of a topic name.
type Topic struct {
	Group  string
	Type   string
	Edge   string
	Device string
	Host   string
}

// IsDevice tells if the message type is a device type.
func (t Topic) IsDevice() bool { return deviceTypes[t.Type] }

// Node returns the edge node key "group/edge".
func (t Topic) Node() string { return t.Group + "/" + t.Edge }

func checkID(what, id string) error {
	if id == "" {
		return fmt.Errorf("%s ID is empty", what)
	}
	if !utf8.ValidString(id) {
		return fmt.Errorf("%s ID is not valid UTF-8", what)
	}
	if strings.ContainsAny(id, "+#") {
		return fmt.Errorf("%s ID %q holds + or #", what, id)
	}
	return nil
}

// Parse parses a topic name. The error text is the reason it is not valid.
func Parse(s string) (Topic, error) {
	var t Topic
	parts := strings.Split(s, "/")
	if parts[0] != Namespace {
		return t, fmt.Errorf("namespace %q is not %s", parts[0], Namespace)
	}
	if len(parts) >= 2 && parts[1] == STATE {
		if len(parts) != 3 {
			return t, errors.New("STATE topic must be spBv1.0/STATE/<host>")
		}
		if err := checkID("host", parts[2]); err != nil {
			return t, err
		}
		t.Type, t.Host = STATE, parts[2]
		return t, nil
	}
	if len(parts) < 4 || len(parts) > 5 {
		return t, fmt.Errorf("topic has %d levels, want 4 or 5", len(parts))
	}
	t.Group, t.Type, t.Edge = parts[1], parts[2], parts[3]
	if !nodeTypes[t.Type] && !deviceTypes[t.Type] {
		return t, fmt.Errorf("unknown message type %q", t.Type)
	}
	if deviceTypes[t.Type] && len(parts) != 5 {
		return t, fmt.Errorf("%s topic needs a device ID", t.Type)
	}
	if nodeTypes[t.Type] && len(parts) != 4 {
		return t, fmt.Errorf("%s topic must not have a device ID", t.Type)
	}
	if err := checkID("group", t.Group); err != nil {
		return t, err
	}
	if err := checkID("edge node", t.Edge); err != nil {
		return t, err
	}
	if len(parts) == 5 {
		t.Device = parts[4]
		if err := checkID("device", t.Device); err != nil {
			return t, err
		}
	}
	return t, nil
}

// JSON returns the parts as a JSON object with keys in a fixed order.
func (t Topic) JSON() []byte {
	var b bytes.Buffer
	add := func(k, v string) {
		kb, _ := json.Marshal(k)
		vb, _ := json.Marshal(v)
		b.WriteByte(',')
		b.Write(kb)
		b.WriteByte(':')
		b.Write(vb)
	}
	b.WriteString(`{"namespace":"` + Namespace + `"`)
	if t.Type == STATE {
		add("type", t.Type)
		add("host", t.Host)
	} else {
		add("group", t.Group)
		add("type", t.Type)
		add("edge", t.Edge)
		if t.Device != "" {
			add("device", t.Device)
		}
	}
	b.WriteByte('}')
	return b.Bytes()
}
