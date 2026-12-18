// Package tmc ports linejs's TMoreCompactProtocol decoder (itself a port
// of CHRLINE's) to Go: it decodes the Huffman-typed payloads that arrive
// as legy sign-on responses into generic field-id trees, which Fill then
// maps onto the generated thrift structs.
package tmc

import (
	"encoding/binary"
	"fmt"
	"math"
	"unicode/utf8"
)

// Value kinds produced by Decode: map[int]any (struct), map[string]any
// (map), []any (list/set), string, []byte (binary string), bool, int64,
// float64.
type Decoder struct {
	data         []byte
	pos          int
	typeSeq      []int
	seqIdx       int
	stringTable  []string
	lastStringID int64
	huffmanTree  [512]int
}

func newDecoder(data []byte) *Decoder {
	d := &Decoder{data: data}
	d.buildHuffman([]string{"1", "0", "1", "1"}, 2)
	d.buildHuffman([]string{"1", "0", "1", "0", "1", "0", "0", "1"}, 3)
	d.buildHuffman([]string{"1", "0", "1", "0", "1", "0", "0", "0"}, 4)
	d.buildHuffman([]string{"1", "0", "1", "0", "1", "1", "1"}, 6)
	d.buildHuffman([]string{"0", "1"}, 8)
	d.buildHuffman([]string{"0", "0"}, 10)
	d.buildHuffman([]string{"1", "0", "1", "0", "0"}, 11)
	d.buildHuffman([]string{"1", "1", "0", "1"}, 12)
	d.buildHuffman([]string{"1", "0", "1", "0", "1", "1", "0"}, 13)
	d.buildHuffman([]string{"1", "0", "1", "0", "1", "0", "1"}, 14)
	d.buildHuffman([]string{"1", "1", "0", "0"}, 15)
	d.buildHuffman([]string{"1", "1", "1"}, 16)
	d.buildHuffman([]string{"1", "0", "0"}, 17)
	return d
}

func (d *Decoder) buildHuffman(pattern []string, typeID int) {
	node := 0
	for _, bit := range pattern {
		if bit == "0" {
			node = (node << 1) + 1
		} else {
			node = (node << 1) + 2
		}
	}
	d.huffmanTree[node] = typeID
}

// Decode parses a TMoreCompact payload and returns the result struct as a
// field-id tree ({0: success, 1: exception}).
func Decode(data []byte) (map[int]any, error) {
	d := newDecoder(data)
	if err := d.parseHeader(); err != nil {
		return nil, err
	}
	return d.parseMessageBody()
}

func (d *Decoder) parseHeader() error {
	d.pos = 3 // linejs skips the first 3 bytes
	if len(d.data) == 4 {
		return fmt.Errorf("tmc: invalid data (code 20)")
	}
	headerLen, err := d.readVarint()
	if err != nil {
		return err
	}
	if d.pos+int(headerLen) > len(d.data) {
		return fmt.Errorf("tmc: header overruns payload")
	}
	headerBytes := d.data[d.pos : d.pos+int(headerLen)]
	d.typeSeq = make([]int, headerLen*2)
	typeIdx := 0
	node := 0
	for _, b := range headerBytes {
		for bit := 7; bit >= 0; bit-- {
			if (b>>uint(bit))&1 == 0 {
				node = (node << 1) + 1
			} else {
				node = (node << 1) + 2
			}
			if d.huffmanTree[node] != 0 {
				if typeIdx >= len(d.typeSeq) {
					grown := make([]int, len(d.typeSeq)*4+8)
					copy(grown, d.typeSeq)
					d.typeSeq = grown
				}
				d.typeSeq[typeIdx] = d.huffmanTree[node]
				typeIdx++
				node = 0
			}
		}
	}
	d.pos += int(headerLen)
	// string table
	tableSize, err := d.readVarint()
	if err != nil {
		return err
	}
	for i := int64(0); i < tableSize; i++ {
		if d.pos+17 > len(d.data) {
			return fmt.Errorf("tmc: string table overruns payload")
		}
		entry := fmt.Sprintf("%c%x", d.data[d.pos], d.data[d.pos+1:d.pos+17])
		d.stringTable = append(d.stringTable, entry)
		d.pos += 17
	}
	return nil
}

func (d *Decoder) parseMessageBody() (map[int]any, error) {
	result := map[int]any{}
	fieldIDBits, err := d.readVarint()
	if err != nil {
		return nil, err
	}
	if fieldIDBits == 0 {
		return result, nil
	}
	if fieldIDBits == 1 || fieldIDBits == 2 {
		fids := decodeFieldBitmap(fieldIDBits)
		if len(fids) != 1 {
			return nil, fmt.Errorf("tmc: unexpected bitmap %d", fieldIDBits)
		}
		fid := fids[0]
		if fid != 0 && fid != 1 {
			return nil, fmt.Errorf("tmc: fid %d not implemented", fid)
		}
		t := d.nextType()
		v, err := d.readData(t)
		if err != nil {
			return nil, err
		}
		result[fid] = v
		return result, nil
	}
	return nil, fmt.Errorf("tmc: recv fid %d, expected 1", fieldIDBits)
}

func (d *Decoder) nextType() int {
	t := d.typeSeq[d.seqIdx]
	d.seqIdx++
	return t
}

func (d *Decoder) readVarint() (int64, error) {
	var result uint64
	var shift uint
	for {
		if d.pos >= len(d.data) {
			return 0, fmt.Errorf("tmc: varint overruns payload")
		}
		b := d.data[d.pos]
		d.pos++
		result |= uint64(b&0x7f) << shift
		if b&0x80 == 0 {
			return int64(result), nil
		}
		shift += 7
		if shift > 70 {
			return 0, fmt.Errorf("tmc: varint too long")
		}
	}
}

func zigzag(n int64) int64 {
	u := uint64(n)
	return int64((u >> 1) ^ uint64(-int64(u&1)))
}

func decodeFieldBitmap(bitmap int64) []int {
	var fids []int
	for bit := 0; ; bit++ {
		mask := int64(1) << uint(bit)
		if mask > bitmap {
			break
		}
		if bitmap&mask != 0 {
			fids = append(fids, bit)
		}
	}
	return fids
}

func (d *Decoder) readData(typeID int) (any, error) {
	switch typeID {
	case 2: // BOOL
		v, err := d.readVarint()
		if err != nil {
			return nil, err
		}
		return v != 0, nil
	case 3: // BYTE
		if d.pos >= len(d.data) {
			return nil, fmt.Errorf("tmc: byte overruns payload")
		}
		b := d.data[d.pos]
		d.pos++
		return int64(int8(b)), nil
	case 4: // DOUBLE (little endian)
		if d.pos+8 > len(d.data) {
			return nil, fmt.Errorf("tmc: double overruns payload")
		}
		bits := binary.LittleEndian.Uint64(d.data[d.pos:])
		d.pos += 8
		return math.Float64frombits(bits), nil
	case 8, 10: // I32 / I64 zigzag varint
		v, err := d.readVarint()
		if err != nil {
			return nil, err
		}
		return zigzag(v), nil
	case 11: // STRING
		return d.readString()
	case 12: // STRUCT
		bitmap, err := d.readVarint()
		if err != nil {
			return nil, err
		}
		out := map[int]any{}
		for _, fid := range decodeFieldBitmap(bitmap) {
			v, err := d.readData(d.nextType())
			if err != nil {
				return nil, err
			}
			out[fid] = v
		}
		return out, nil
	case 13: // MAP
		size, err := d.readVarint()
		if err != nil {
			return nil, err
		}
		out := map[string]any{}
		if size == 0 {
			return out, nil
		}
		if d.pos >= len(d.data) {
			return nil, fmt.Errorf("tmc: map types overrun payload")
		}
		typesByte := d.data[d.pos]
		d.pos++
		keyType := convertCompactType(int(typesByte >> 4))
		valType := convertCompactType(int(typesByte & 0x0f))
		for i := int64(0); i < size; i++ {
			k, err := d.readData(keyType)
			if err != nil {
				return nil, err
			}
			v, err := d.readData(valType)
			if err != nil {
				return nil, err
			}
			out[fmt.Sprintf("%v", k)] = v
		}
		return out, nil
	case 14, 15: // LIST / SET
		if d.pos >= len(d.data) {
			return nil, fmt.Errorf("tmc: list header overruns payload")
		}
		sizeType := d.data[d.pos]
		d.pos++
		count := int64(sizeType >> 4)
		elemType := convertCompactType(int(sizeType & 0x0f))
		if count == 15 {
			c, err := d.readVarint()
			if err != nil {
				return nil, err
			}
			count = c
		}
		out := make([]any, 0, count)
		for i := int64(0); i < count; i++ {
			v, err := d.readData(elemType)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	case 16: // STRING id delta
		raw, err := d.readVarint()
		if err != nil {
			return nil, err
		}
		delta := zigzag(raw)
		id := delta + d.lastStringID
		d.lastStringID = id
		return fmt.Sprintf("%d", id), nil
	case 17: // STRING table reference
		idx, err := d.readVarint()
		if err != nil {
			return nil, err
		}
		if idx >= 0 && int(idx) < len(d.stringTable) {
			return d.stringTable[idx], nil
		}
		return nil, fmt.Errorf("tmc: string table index %d out of range", idx)
	}
	return nil, fmt.Errorf("tmc: can't read type %d", typeID)
}

func (d *Decoder) readString() (any, error) {
	length, err := d.readVarint()
	if err != nil {
		return nil, err
	}
	if length < 0 || d.pos+int(length) > len(d.data) {
		return nil, fmt.Errorf("tmc: string overruns payload")
	}
	b := d.data[d.pos : d.pos+int(length)]
	d.pos += int(length)
	if utf8.Valid(b) {
		return string(b), nil
	}
	return append([]byte(nil), b...), nil
}

func convertCompactType(ct int) int {
	switch ct {
	case 0:
		return 0
	case 1, 2:
		return 2
	case 3:
		return 3
	case 4:
		return 6
	case 5:
		return 8
	case 6:
		return 10
	case 7:
		return 4
	case 8:
		return 11
	case 9:
		return 15
	case 10:
		return 14
	case 11:
		return 13
	case 12:
		return 12
	}
	return -1
}
