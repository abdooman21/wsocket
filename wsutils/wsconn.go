package wsutils

import (
	"bufio"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
)

func WsSession(conn net.Conn) {

	defer conn.Close()

	done := make(chan struct{})

	go func() {
		defer close(done)
		for {
			h, err := ReadHeader(conn)
			if err != nil {
				if !errors.Is(err, io.EOF) {
					log.Println("read error:", err)
				}
				return
			}
			fmt.Printf("\rheader: %v\n> ", h)
			if h.Fin {
				return
			}
			payloadlen := h.Len
			msg := make([]byte, payloadlen)
			io.ReadFull(conn, msg)
			if h.Masked {
				for i := range msg {
					msg[i] ^= h.Key[i%4]
				}
			}

			fmt.Printf("msg: %s\n", msg)

		}

	}()

	scanner := bufio.NewScanner(os.Stdin)
	fmt.Print("> ")
	for scanner.Scan() {
		select {

		case <-done:
			return
		default:
		}
		msg := scanner.Text()
		if msg == "close" {
			h := Header{}
			h.Fin = true
			h.Masked = true
			h.Len = 0
			h.Op = opClose
			h.Rsv = 0
			h.Key = generateMaskingKey()
			WriteFrame(conn, h, []byte{})
			return
		}
		Header := Header{}
		Header.Len = uint64(len(msg))
		Header.Key = generateMaskingKey()
		Header.Masked = true
		Header.Fin = false
		Header.Op = opText
		Header.Rsv = 0

		if err := WriteFrame(conn, Header, []byte(msg)); err != nil {
			log.Println("write error:", err)
			return
		}
		fmt.Print("> ")
	}
}

func generateMaskingKey() (key [4]byte) {
	rand.Read(key[:])
	return
}
