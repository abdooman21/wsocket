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
	"time"
)

func Ws(conn net.Conn, isServer bool) {
	c := NewwsConn(conn, isServer)
	defer conn.Close()
	done := make(chan struct{})
	alive := time.NewTicker(30 * time.Second)
	go func() {
		defer close(done)
		for {
			op, payload, err := c.ReadMessage() // will not return control Opcode
			if err != nil {
				if !errors.Is(err, io.EOF) && !errors.Is(err, ErrClosed) {
					log.Println("read error:", err)
				}
				return
			}
			switch op {

			case opBinary:
				fmt.Printf("msg: %v", payload)
			case opText:
				fmt.Printf("msg: %s", payload)
			}

		}
	}()

	defer alive.Stop()
	for {
		select {
		case <-done:
			return
		case <-alive.C:
			err := c.Ping(nil)
			if err != nil {
				return
			}
		}
	}

}

func WsSession(conn net.Conn) {
	c := NewwsConn(conn, false)
	defer conn.Close()

	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			_, payload, err := c.ReadMessage()
			if err != nil {
				if !errors.Is(err, io.EOF) && !errors.Is(err, ErrClosed) {
					log.Println("read error:", err)
				}
				return
			}
			fmt.Printf("\rpeer: %s\n> ", payload)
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

		text := scanner.Text()
		if text == "close" {
			if err := c.Close(1000, ""); err == nil {
				conn.SetReadDeadline(time.Now().Add(5 * time.Second))
				<-done // wait for the server's close
			}
			return
		}
		if err := c.WriteMessage(opText, []byte(text)); err != nil {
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
