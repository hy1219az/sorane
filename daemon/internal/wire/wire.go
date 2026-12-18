// Package wire implements the LINE thrift wire framing used by linejs:
// TCompact struct bodies with the LINE message header dialect
// (0x82, version|type, seqid varint, name, struct, trailing 0x00).
// Apache Thrift's TCompact message begin orders name/seqid differently,
// so the header is handled here and only struct bodies go through the
// generated types.
package wire

import (
	"fmt"

	"github.com/apache/thrift/lib/go/thrift"
)

// MarshalStruct renders a generated thrift struct as TCompact bytes.
func MarshalStruct(s thrift.TStruct) ([]byte, error) {
	buf := thrift.NewTMemoryBuffer()
	proto := thrift.NewTCompactProtocol(buf)
	if err := s.Write(proto); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// UnmarshalStruct parses TCompact bytes into a generated thrift struct.
func UnmarshalStruct(data []byte, s thrift.TStruct) error {
	buf := thrift.NewTMemoryBuffer()
	if _, err := buf.Write(data); err != nil {
		return err
	}
	proto := thrift.NewTCompactProtocol(buf)
	return s.Read(proto)
}

// EncodeRequest builds a full request body for a method call:
// [0x82 0x21 0x00 nameLen name] + struct + [0x00].
func EncodeRequest(method string, structBytes []byte) ([]byte, error) {
	name := []byte(method)
	if len(name) > 0xff {
		return nil, fmt.Errorf("method name too long")
	}
	out := make([]byte, 0, 4+len(name)+len(structBytes)+1)
	out = append(out, 0x82, 0x21, 0x00, byte(len(name)))
	out = append(out, name...)
	out = append(out, structBytes...)
	out = append(out, 0x00)
	return out, nil
}

// Message is a parsed response header.
type Message struct {
	Name  string
	Type  int // 1=CALL 2=REPLY 3=EXCEPTION 4=ONEWAY
	SeqID int32
	Body  []byte // struct bytes following the header
}

// DecodeResponse parses a response in the LINE TCompact dialect:
// [0x82 version|type seqid(varint) nameLen(varint) name struct...].
func DecodeResponse(data []byte) (*Message, error) {
	if len(data) < 3 {
		return nil, fmt.Errorf("response too short: %d bytes", len(data))
	}
	if data[0] != 0x82 {
		return nil, fmt.Errorf("bad protocol id: %#x", data[0])
	}
	m := &Message{Type: int(data[1] & 0x1f)}
	pos := 2
	seq, n, err := readVarint(data[pos:])
	if err != nil {
		return nil, err
	}
	m.SeqID = int32(seq)
	pos += n
	nlen, n, err := readVarint(data[pos:])
	if err != nil {
		return nil, err
	}
	pos += n
	if nlen < 0 || pos+int(nlen) > len(data) {
		return nil, fmt.Errorf("name overruns body")
	}
	m.Name = string(data[pos : pos+int(nlen)])
	pos += int(nlen)
	m.Body = data[pos:]
	return m, nil
}

func readVarint(b []byte) (int64, int, error) {
	var result uint64
	var shift uint
	for i, c := range b {
		result |= uint64(c&0x7f) << shift
		if c&0x80 == 0 {
			return int64(result), i + 1, nil
		}
		shift += 7
		if shift > 63 {
			return 0, 0, fmt.Errorf("varint too long")
		}
	}
	return 0, 0, fmt.Errorf("truncated varint")
}
