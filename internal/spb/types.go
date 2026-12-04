package spb

import "strconv"

// Sparkplug B data type values.
const (
	Int8            = 1
	Int16           = 2
	Int32           = 3
	Int64           = 4
	UInt8           = 5
	UInt16          = 6
	UInt32          = 7
	UInt64          = 8
	Float           = 9
	Double          = 10
	Boolean         = 11
	String          = 12
	DateTime        = 13
	Text            = 14
	UUID            = 15
	DataSet         = 16
	Bytes           = 17
	File            = 18
	Template        = 19
	PropertySet     = 20
	PropertySetList = 21
	FirstArray      = 22
	LastArray       = 34
)

// Metric value field numbers (one of).
const (
	FieldInt       = 10
	FieldLong      = 11
	FieldFloat     = 12
	FieldDouble    = 13
	FieldBool      = 14
	FieldString    = 15
	FieldBytes     = 16
	FieldDataSet   = 17
	FieldTemplate  = 18
	FieldExtension = 19
)

var typeNames = []string{
	"Unknown", "Int8", "Int16", "Int32", "Int64", "UInt8", "UInt16", "UInt32", "UInt64",
	"Float", "Double", "Boolean", "String", "DateTime", "Text", "UUID", "DataSet", "Bytes",
	"File", "Template", "PropertySet", "PropertySetList",
	"Int8Array", "Int16Array", "Int32Array", "Int64Array", "UInt8Array", "UInt16Array",
	"UInt32Array", "UInt64Array", "FloatArray", "DoubleArray", "BooleanArray",
	"StringArray", "DateTimeArray",
}

// TypeName returns the name of a data type value.
func TypeName(t uint32) string {
	if int(t) < len(typeNames) {
		return typeNames[t]
	}
	return "Type" + strconv.FormatUint(uint64(t), 10)
}

var fieldNames = map[int]string{
	FieldInt: "int_value", FieldLong: "long_value", FieldFloat: "float_value",
	FieldDouble: "double_value", FieldBool: "boolean_value", FieldString: "string_value",
	FieldBytes: "bytes_value", FieldDataSet: "dataset_value", FieldTemplate: "template_value",
	FieldExtension: "extension_value",
}

// FieldName returns the name of a metric value field.
func FieldName(f int) string {
	if s, ok := fieldNames[f]; ok {
		return s
	}
	return "field " + strconv.Itoa(f)
}

// Skipped tells if the decoder does not show the detail of this data type.
func Skipped(t uint32) bool {
	return t == DataSet || t == Template || t == PropertySet || t == PropertySetList ||
		(t >= FirstArray && t <= LastArray)
}

// Fits tells if a value field suits a data type. Unknown data types fit any field.
func Fits(t uint32, field int) bool {
	switch t {
	case Int8, Int16, Int32, UInt8, UInt16:
		return field == FieldInt
	case UInt32:
		// Some encoders put UInt32 in long_value; accept both.
		return field == FieldInt || field == FieldLong
	case Int64, UInt64, DateTime:
		return field == FieldLong
	case Float:
		return field == FieldFloat
	case Double:
		return field == FieldDouble
	case Boolean:
		return field == FieldBool
	case String, Text, UUID:
		return field == FieldString
	case Bytes, File:
		return field == FieldBytes
	case DataSet:
		return field == FieldDataSet
	case Template:
		return field == FieldTemplate
	}
	if t >= FirstArray && t <= LastArray {
		return field == FieldBytes
	}
	return true
}
