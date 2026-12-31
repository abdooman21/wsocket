package wsutils

import (
	"encoding/binary"
	"errors"
	"io"
	"net"
	"sync"
)

const defaultMaxMessage = 10 * 1024 * 1024 // 10 MB

// ErrClosed is returned by ReadMessage after the peer closes.
var ErrClosed = errors.New("ws: connection closed by peer")

// Conn is one WebSocket connection, after the handshake.
type Conn struct {
	conn       net.Conn
	isServer   bool // client mask msg, servers dosen't
	writeMu    sync.Mutex
	maxMessage uint64
	closeSent  bool // guarded by writeMu
}

func NewwsConn(c net.Conn, isServer bool) *Conn {
	return &Conn{conn: c, isServer: isServer, maxMessage: defaultMaxMessage}
}

// writeFrame sends one frame
func (c *Conn) writeFrame(op Opcode, fin bool, payload []byte) error {
	h := Header{Fin: fin, Op: op, Len: uint64(len(payload))}
	if !c.isServer {
		h.Masked = true
		h.Key = generateMaskingKey()
	}

	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return WriteFrame(c.conn, h, payload) // not same method, need to change name
}

// WriteMessage sends p as one unfragmented text or binary message.
func (c *Conn) WriteMessage(op Opcode, p []byte) error {
	if op != opText && op != opBinary {
		return errors.New("ws: message must be text or binary")
	}
	return c.writeFrame(op, true, p)
}

func (c *Conn) Ping(payload []byte) error {
	if len(payload) > 125 {
		return errors.New("len shouldn't be bigger than 125")
	}

	return c.writeFrame(opPing, true, payload)

}

func (c *Conn) Close(code uint16, reason string) error {

	if len(reason) > 123 {
		return errors.New("len of close msg should be less than 126")
	}

	msg := make([]byte, 2)
	binary.BigEndian.PutUint16(msg[:], code)
	msg = append(msg, reason...)
	return c.writeFrame(opClose, true, []byte{})

}

// readFrame reads one whole frame and returns its payload unmasked.
func (c *Conn) readFrame() (Header, []byte, error) {
	h, err := ReadHeader(c.conn)
	if err != nil {
		return Header{}, nil, err
	}

	switch {
	case h.Rsv != 0:
		return h, nil, errors.New("ws: RSV bits set")
	case h.Op.IsReserved():
		return h, nil, errors.New("ws: reserved opcode")
	case h.Masked != c.isServer:
		return h, nil, errors.New("ws: wrong masking for this side")
	case h.Op.IsControl() && (!h.Fin || h.Len > 125):
		return h, nil, errors.New("ws: fragmented or oversized control frame")
	case h.Len > c.maxMessage:
		return h, nil, errors.New("ws: frame too large")
	}

	payload := make([]byte, h.Len)
	if _, err := io.ReadFull(c.conn, payload); err != nil {
		if errors.Is(err, io.EOF) {
			err = io.ErrUnexpectedEOF
		}
		return h, nil, err
	}
	if h.Masked {
		mask(h.Key, payload, 0)
	}
	return h, payload, nil
}

// returns messages (text/binary) not control Op codes
// controls are handeled in this function
func (c *Conn) ReadMessage() (Opcode, []byte, error) {
	var (
		op      Opcode // opcode of the message being assembled
		msg     []byte
		started bool
	)

	for {
		h, payload, err := c.readFrame()
		if err != nil {
			return 0, nil, err
		}

		switch h.Op {
		case opPing:
			if err := c.handlePing(payload); err != nil {
				return 0, nil, err
			}
			continue
		case opPong:
			continue
		case opClose:
			if err := c.handleClose(payload); err != nil {
				return 0, nil, err
			}
			return 0, nil, ErrClosed
		case opText, opBinary:
			if started {
				return 0, nil, errors.New("ws: new message before the last one finished")
			}
			op, started = h.Op, true
		case opContinuation:
			if !started {
				return 0, nil, errors.New("ws: continuation with no message")
			}
		}

		if uint64(len(msg))+uint64(len(payload)) > c.maxMessage {
			return 0, nil, errors.New("ws: message too large")
		}
		msg = append(msg, payload...)

		if h.Fin {
			return op, msg, nil
		}
	}
}

// handlePing answers a ping with a pong carrying the same payload.
func (c *Conn) handlePing(payload []byte) error {
	return c.writeFrame(opPong, true, payload)
}

// handleClose answers the peer's close. The server then closes TCP.
func (c *Conn) handleClose(payload []byte) error {
	if c.isServer {
		defer c.conn.Close()
	}

	// A status code is 2 bytes, so 1 byte is a protocol error (1002).
	if len(payload) == 1 {
		if err := c.sendClose([]byte{0x03, 0xEA}); err != nil {
			return err
		}
		return errors.New("ws: close payload of 1 byte")
	}

	// Echo the peer's code, if it sent one. The reason is not echoed.
	return c.sendClose(payload[:min(len(payload), 2)])
}

// sendClose sends a close frame, unless one has already been sent.
func (c *Conn) sendClose(payload []byte) error {
	c.writeMu.Lock()
	sent := c.closeSent
	c.closeSent = true
	c.writeMu.Unlock()

	if sent {
		return nil
	}
	return c.writeFrame(opClose, true, payload)
}
