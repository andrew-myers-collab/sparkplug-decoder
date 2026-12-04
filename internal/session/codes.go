package session

// Severity levels.
const (
	Info    = "info"
	Warning = "warning"
	Error   = "error"
)

// Code is one entry of the code table.
type Code struct {
	Code     string
	Severity string
	Text     string
}

// Codes is the code table.
var Codes = []Code{
	{"SPB001", Error, "topic does not parse"},
	{"SPB002", Error, "NBIRTH has no seq or seq above 255"},
	{"SPB003", Error, "seq of NDATA, DBIRTH, DDATA, or DDEATH is not (previous + 1) mod 256"},
	{"SPB004", Error, "NBIRTH has no bdSeq metric of type UInt64, or NDEATH has no bdSeq metric"},
	{"SPB005", Error, "NDATA, DBIRTH, DDATA, or DDEATH before NBIRTH of the node or after its NDEATH"},
	{"SPB006", Error, "DDATA or DDEATH before DBIRTH of the device"},
	{"SPB007", Error, "DATA metric name or alias not in the matching BIRTH"},
	{"SPB008", Error, "two metrics in one BIRTH share an alias"},
	{"SPB009", Error, "DATA metric datatype differs from the BIRTH"},
	{"SPB010", Error, "BIRTH or DATA payload has no timestamp"},
	{"SPB011", Error, "NBIRTH has no Node Control/Rebirth Boolean metric"},
	{"SPB012", Error, "value field does not fit the data type and is_null is not true"},
	{"SPB013", Error, "payload does not decode"},
	{"SPB014", Info, "NBIRTH seq is not 0"},
	{"SPB020", Info, "unknown fields present"},
	{"SPB021", Info, "metric of a skipped type (DataSet, Template, PropertySet, arrays)"},
	{"SPB022", Warning, "NDEATH bdSeq differs from the current NBIRTH bdSeq (stale death)"},
	{"SPB030", Error, "STATE payload is not an object with Boolean online and integer timestamp"},
	{"SPB090", Error, "capture line is not valid JSON or has no payload"},
}

// SeverityOf returns the severity of a code.
func SeverityOf(code string) string {
	for _, c := range Codes {
		if c.Code == code {
			return c.Severity
		}
	}
	return Error
}

// Rank orders severities: info 0, warning 1, error 2. It returns -1 for an unknown name.
func Rank(sev string) int {
	switch sev {
	case Info:
		return 0
	case Warning:
		return 1
	case Error:
		return 2
	}
	return -1
}
