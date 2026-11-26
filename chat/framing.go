package chat

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

const maxMessageSize = 10 * 1024 * 1024 //10MB

func WriteMessage(w io.Writer, p []byte) error {
	if len(p) > maxMessageSize {
		return errors.New("Message is large")
	}

	var header [4]byte
	binary.BigEndian.PutUint32(header[:], uint32(len(p)))

	if _, err := w.Write(header[:]); err != nil {
		return err
	}
	_, err := w.Write(p)
	return err

}

func ReadMessage(r io.Reader) ([]byte, error) {
	var header [4]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return nil, err
	}
	len := binary.BigEndian.Uint32(header[:])
	if len > maxMessageSize {

		return nil, fmt.Errorf("msg len is high that allowed %d", len)
	}
	buf := make([]byte, len)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, err
	}

	return buf, nil
}
