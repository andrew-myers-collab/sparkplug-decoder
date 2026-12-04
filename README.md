# sparkplug-decoder

[![ci](https://github.com/andrew-myers-collab/sparkplug-decoder/actions/workflows/ci.yml/badge.svg)](https://github.com/andrew-myers-collab/sparkplug-decoder/actions/workflows/ci.yml)

## Problem

MQTT Sparkplug B payloads are binary Protocol Buffers messages. You cannot read a captured message without generated code, and session errors (data before birth, sequence gaps, unknown aliases) stay hidden. `spdecode` decodes Sparkplug B payload files to JSON with a hand-written protobuf wire decoder. It also checks a saved capture of messages for topic, birth and death order, sequence, and alias rules. It never connects to a broker.

## Quick start

Requires Go 1.25. No external module.

```
go run ./cmd/spdecode gen-samples samples
go run ./cmd/spdecode decode samples/nbirth.bin --pretty
go run ./cmd/spdecode check samples/bad.jsonl
go run ./cmd/spdecode topic "spBv1.0/G1/DDATA/N1/D1"
go run ./cmd/demo
```

Commands:

| Command | Exit codes |
|---|---|
| `spdecode decode FILE [--hex] [--pretty]` | 0 ok; 2 file or decode error (`decode: offset <n>: <message>` on stderr) |
| `spdecode check CAPTURE.jsonl [--format text\|json] [--min-severity info\|warning\|error]` | 0 no warning or error; 1 at least one; 2 file error or a line that is not valid JSON (SPB090) |
| `spdecode topic TOPIC` | 0 valid (parts as JSON); 1 not valid (SPB001 reason) |
| `spdecode gen-samples DIR` | 0 |
| `spdecode codes` | 0 |

`--hex` reads hex text; spaces and newlines are allowed. The `--min-severity` filter also sets the exit code: only shown findings count.

## How the wire decoder works

The decoder in `internal/wire` reads a message as a list of fields. Each field starts with a tag varint: `field << 3 | wire type`.

- W1: A varint holds 7 bits per byte, low group first. A byte below 0x80 ends it. An 11th byte, or a 10th byte above 0x01, is "varint overflow".
- W2: A field that runs past the end of the input is "truncated".
- W3: A LEN length above the remaining bytes is "truncated".
- W4: Unknown field numbers are skipped by wire type and counted in `unknown_fields`.
- W5: A known field with the wrong wire type is an error.
- W6: A non-repeated field that occurs two times keeps the last value. `metrics` (field 2) is the only repeated field.

Example: `08 96 01`. The tag `0x08` is field 1, wire type 0 (varint). `0x96` gives the low 7 bits `0x16` (22) and has the continue bit. `0x01` gives 1 x 128. The value is 22 + 128 = 150.

Wire types: 0 varint, 1 i64 (8 bytes little-endian), 2 LEN, 5 i32 (4 bytes little-endian). Wire types 3 and 4 (groups), 6 and 7 are errors. Field number 0 is an error. Every error gives the byte offset in the input. Limits: payload 1 MiB, nesting depth 8, varint 10 bytes.

## Field and data type table

| Message | Field | Name | Wire type |
|---|---|---|---|
| Payload | 1 | timestamp (uint64) | varint |
| Payload | 2 | metrics (repeated Metric) | LEN |
| Payload | 3 | seq (uint64) | varint |
| Payload | 4 | uuid (string) | LEN |
| Payload | 5 | body (bytes, shown as hex) | LEN |
| Metric | 1 | name | LEN |
| Metric | 2 | alias | varint |
| Metric | 3 | timestamp | varint |
| Metric | 4 | datatype | varint |
| Metric | 5, 6, 7 | is_historical, is_transient, is_null | varint |
| Metric | 8, 9 | metadata, properties (skipped, byte count shown) | LEN |
| Metric | 10, 11 | int_value (uint32), long_value (uint64) | varint |
| Metric | 12, 13 | float_value, double_value | i32, i64 |
| Metric | 14 | boolean_value | varint |
| Metric | 15, 16 | string_value, bytes_value | LEN |
| Metric | 17, 18, 19 | dataset_value, template_value, extension_value (skipped) | LEN |

| Value | Data type | JSON value |
|---|---|---|
| 1, 2, 3 | Int8, Int16, Int32 | low 8/16/32 bits of `int_value`, sign-extended |
| 4 | Int64 | `long_value` cast to int64 |
| 5, 6, 7, 8 | UInt8, UInt16, UInt32, UInt64 | unsigned number |
| 9, 10 | Float, Double | number, or `"NaN"`, `"+Inf"`, `"-Inf"` |
| 11 | Boolean | true or false |
| 12, 14, 15 | String, Text, UUID | string |
| 13 | DateTime | ms since epoch, plus `"iso"` in UTC |
| 16 | DataSet | `{"skipped":"DataSet","bytes":n}` |
| 17, 18 | Bytes, File | lower-case hex |
| 19 | Template | `{"skipped":"Template","bytes":n}` |
| 20, 21 | PropertySet, PropertySetList | skipped |
| 22 to 34 | arrays | lower-case hex |

Decoded JSON keeps this key order and leaves out absent fields:

```
{"timestamp":1767225600000,"seq":0,"uuid":"...","metrics":[{"name":"bdSeq","alias":1,"datatype":"UInt64","value":0}],"unknown_fields":0}
```

## Code table

Output of `spdecode codes`:

| Code | Severity | Meaning |
|---|---|---|
| SPB001 | error | topic does not parse |
| SPB002 | error | NBIRTH has no seq or seq above 255 |
| SPB003 | error | seq of NDATA, DBIRTH, DDATA, or DDEATH is not (previous + 1) mod 256 for the edge node; the expected value then resets to the received one |
| SPB004 | error | NBIRTH has no bdSeq metric of type UInt64, or NDEATH has no bdSeq metric |
| SPB005 | error | NDATA, DBIRTH, DDATA, or DDEATH before NBIRTH of the node or after its NDEATH |
| SPB006 | error | DDATA or DDEATH before DBIRTH of the device |
| SPB007 | error | DATA metric name or alias not in the matching BIRTH |
| SPB008 | error | two metrics in one BIRTH share an alias |
| SPB009 | error | DATA metric datatype differs from the BIRTH |
| SPB010 | error | BIRTH or DATA payload has no timestamp |
| SPB011 | error | NBIRTH has no Node Control/Rebirth Boolean metric |
| SPB012 | error | value field does not fit the data type and is_null is not true |
| SPB013 | error | payload does not decode |
| SPB014 | info | NBIRTH seq is not 0 |
| SPB020 | info | unknown fields present |
| SPB021 | info | metric of a skipped type (DataSet, Template, PropertySet, arrays) |
| SPB022 | warning | NDEATH bdSeq differs from the current NBIRTH bdSeq (stale death; the node stays online) |
| SPB030 | error | STATE payload is not an object with Boolean online and integer timestamp |
| SPB090 | error | capture line is not valid JSON or has no payload (exit 2) |

Session state is kept per edge node (`group/edge`) and per device. A good NDEATH ends the node session and all its device sessions. The next NBIRTH starts a new one. NCMD and DCMD get the decode checks only.

## Capture file format

JSON Lines, UTF-8, one message on each line, checked in file order:

```
{"ts":"2026-11-02T08:00:00.120Z","topic":"spBv1.0/DemoGroup/NBIRTH/Edge1","payload_hex":"08..."}
{"ts":"2026-11-02T08:00:00.000Z","topic":"spBv1.0/STATE/DemoHost","payload_json":{"online":true,"timestamp":1767225600000}}
```

`payload_b64` (standard base64) can replace `payload_hex`. A STATE line uses `payload_json`. `ts` is shown only. Blank lines are skipped.

## Sample output

Tests and the demo run only in GitHub Actions; this computer cannot run Go programs. The text below is the real `check` part of `go run ./cmd/demo` from the GitHub Actions run of 2026-12-04 (Linux). The full output is in the `demo-output-*` artifact of each CI run.

```
== spdecode check good.jsonl ==
findings: 0

== spdecode check bad.jsonl ==
SPB030 error  line 1  spBv1.0/STATE/DemoHost  STATE online is missing or not a Boolean
SPB001 error  line 2  spBv1.0/DemoGroup/NFOO/Edge9  unknown message type "NFOO"
SPB002 error  line 3  spBv1.0/DemoGroup/NBIRTH/SeqNode  NBIRTH seq 300 above 255
SPB003 error  line 9  spBv1.0/DemoGroup/NDATA/GapNode  seq 6 expected 5
SPB004 error  line 10  spBv1.0/DemoGroup/NBIRTH/NoBdSeq  NBIRTH has no bdSeq metric of type UInt64
SPB005 error  line 11  spBv1.0/DemoGroup/NDATA/Ghost  NDATA before NBIRTH of node DemoGroup/Ghost
SPB006 error  line 13  spBv1.0/DemoGroup/DDATA/DevNode/Ghost1  DDATA before DBIRTH of device Ghost1
SPB007 error  line 15  spBv1.0/DemoGroup/NDATA/AliasNode  metric alias 9 not in NBIRTH
SPB008 error  line 16  spBv1.0/DemoGroup/NBIRTH/DupNode  NBIRTH metrics "Line/Speed" and "Line/Count" share alias 3
SPB009 error  line 18  spBv1.0/DemoGroup/NDATA/TypeNode  metric alias 3 datatype Float differs from NBIRTH datatype Double
SPB010 error  line 20  spBv1.0/DemoGroup/NDATA/NoTsNode  NDATA has no timestamp
SPB011 error  line 21  spBv1.0/DemoGroup/NBIRTH/NoRebirth  NBIRTH has no Node Control/Rebirth Boolean metric
SPB012 error  line 23  spBv1.0/DemoGroup/NDATA/FitNode  metric alias 3: Double value in int_value
SPB013 error  line 24  spBv1.0/DemoGroup/NDATA/TruncNode  offset 2: truncated
SPB020 info   line 25  spBv1.0/DemoGroup/NBIRTH/ExtraNode  1 unknown fields
SPB022 warning line 27  spBv1.0/DemoGroup/NDEATH/StaleNode  NDEATH bdSeq 4 differs from NBIRTH bdSeq 5; node stays online
findings: 14 error, 1 warning, 1 info
```

## Design notes

- No generated code. `internal/wire` reads tags and values by hand; `internal/spb` maps field numbers to the Payload and Metric messages.
- Presence flags. The schema uses `optional` fields, so `alias: 0` and "no alias" are different. Each scalar field has a `Has` flag, and absent fields are left out of the JSON.
- Sign-extension. Int8, Int16, and Int32 take the low 8, 16, or 32 bits of `int_value` and sign-extend them. So an encoder that writes -5 as `0xFB` and one that writes `0xFFFFFFFB` both decode to -5.
- UInt32 values in `long_value` are accepted, because some encoders put them there.
- `internal/synth` encodes the samples for the tests and the demo only. The wire tests use fixed byte vectors written by hand, so the decoder is not only checked against its own encoder.
- Standard library only. No goroutines and no reflection in the decoder.

## Limits

- No MQTT broker, socket, or live subscription.
- `DataSet`, `Template`, `PropertySet`, and `MetaData` detail is not decoded; the output shows `{"skipped":"<type>","bytes":n}`.
- Array types 22 to 34 are shown as hex.
- No compressed payloads, no Sparkplug A, no `.proto` parsing or code generation, no pcap files.
- No encoding of JSON back to binary as a user command.
- `decode` has no BIRTH context, so a DATA metric without a `datatype` shows `int_value` as an unsigned number.
- The tool runs the listed checks on a capture. It does not certify a device as Sparkplug compliant.

## References

- Sparkplug Specification version 3.0.0 (Eclipse Foundation, 2022) and ISO/IEC 20237:2023: topic namespace, message types, bdSeq, seq, and STATE rules.
- `sparkplug_b.proto` in the Eclipse Tahu project: field numbers and data type values only.
- Protocol Buffers Encoding guide (protobuf.dev): wire types and varint rules.
- MQTT Version 3.1.1 (OASIS Standard): topic character rules.

All data is synthetic. Sparkplug is an Eclipse Foundation specification; this project is not affiliated with it.
