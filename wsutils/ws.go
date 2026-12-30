package wsutils

import (
	"encoding/binary"
	"io"
)

// 0	7	FIN	1 = last fragment of this message
// 0	6–4	RSV1–3	Must be 0 unless an extension says otherwise; else fail
// 0	3–0	Opcode	0x0 continuation, 0x1 text, 0x2 binary, 0x8 close, 0x9 ping, 0xA pong; others reserved → fail
// 1	7	MASK	1 = a 4-byte masking key follows; client→server MUST be 1, server→client MUST be 0
// 1	6–0	Payload len	0–125 = actual length; 126 = next 2 bytes (uint16); 127 = next 8 bytes (uint64, top bit 0)
// next 0/2/8		Extended length	Big-endian; must use the shortest form (minimal encoding)
// next 0/4		Masking key	4 random bytes per frame
// rest		Payload	XOR-masked if MASK=1

type Header struct {
	Fin    bool
	Rsv    uint8
	Op     Opcode
	Masked bool
	Key    [4]byte
	Len    uint64
}

type Opcode byte

const (
	opContinuation Opcode = 0x0
	opText         Opcode = 0x1
	opBinary       Opcode = 0x2
	opClose        Opcode = 0x8
	opPing         Opcode = 0x9
	opPong         Opcode = 0xA
)

// IsControl reports whether o is close, ping or pong.
func (o Opcode) IsControl() bool {
	return o == opClose || o == opPing || o == opPong
}

// IsReserved reports whether RFC 6455 leaves o undefined (0x3-0x7, 0xB-0xF).
func (o Opcode) IsReserved() bool {
	return o != opClose && o != opPing && o != opPong && o != opContinuation && o != opText && o != opBinary
}

// String names o ("text", "ping", ...) for logs and test failures.
func (o Opcode) String() string {
	switch o {
	case opPing:
		return "ping"
	case opPong:
		return "pong"
	case opClose:
		return "close"
	case opText:
		return "text"
	case opBinary:
		return "binary"
	case opContinuation:
		return "continuation"

	}
	return "NA"
}

// ReadHeader reads one frame header from r and leaves the payload unread (M4).
func ReadHeader(r io.Reader) (Header, error) {
	var frame [2]byte
	_, err := io.ReadFull(r, frame[:])
	if err != nil {
		return Header{}, err
	}

	opcode := frame[0] & 0b00001111
	rsv := (frame[0] & 0b01110000) >> 4
	fin := frame[0] & 0b10000000
	mask := frame[1] & 0b10000000
	len7 := frame[1] & 0b01111111
	header := Header{}
	header.Op = Opcode(opcode)
	header.Rsv = rsv
	header.Fin = fin == 128
	header.Masked = mask == 128
	switch len7 {
	case 126:
		var extra [2]byte
		_, err := io.ReadFull(r, extra[:])
		if err != nil {
			return header, err
		}
		header.Len = uint64(binary.BigEndian.Uint16(extra[:]))
	case 127:
		var extra [8]byte
		_, err := io.ReadFull(r, extra[:])
		if err != nil {
			return header, err
		}
		header.Len = binary.BigEndian.Uint64(extra[:])
	default:
		header.Len = uint64(len7)
	}

	if header.Masked {
		var maskbits [4]byte
		_, err = io.ReadFull(r, maskbits[:])
		if err != nil {
			return header, err
		}
		header.Key = maskbits
	}

	return header, nil
}

// WriteFrame writes h and then payload to w (M5).
// Use the shortest length form that fits.
func WriteFrame(w io.Writer, h Header, payload []byte) error {
	header := []byte{0, 0}
	if h.Fin {
		header[0] = header[0] | (0b10000000)
	}
	header[0] = header[0] | (h.Rsv << 4)
	header[0] = header[0] | byte(h.Op)

	switch {
	case h.Len <= 125:
		header[1] |= byte(h.Len)

	case h.Len <= 65535:
		header[1] |= 126

		var extra [2]byte
		binary.BigEndian.PutUint16(extra[:], uint16(h.Len))
		header = append(header, extra[:]...)

	default:
		header[1] |= 127

		var extra [8]byte
		binary.BigEndian.PutUint64(extra[:], h.Len)
		header = append(header, extra[:]...)
	}
	msg := header[:]

	if h.Masked {
		msg[1] = header[1] | (0b10000000)
		msg = append(msg, h.Key[:]...)
		msg = append(msg, payload...)
		mask(h.Key, msg[len(msg)-len(payload):], 0)
	} else {
		msg = append(msg, payload...)
	}
	w.Write(msg)

	return nil
}

// mask XORs p in place with key; offset is p's position in the whole payload (M7).
func mask(key [4]byte, p []byte, offset int) {
	for i := range p {
		p[i] = key[(offset+i)%4] ^ p[i]
	}
}
