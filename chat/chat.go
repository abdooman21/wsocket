package chat

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
)

func ChatSession(conn net.Conn) {
	defer conn.Close()

	done := make(chan struct{})

	go func() {
		defer close(done)
		for {
			msg, err := ReadMessage(conn)
			if err != nil {
				if !errors.Is(err, io.EOF) {
					log.Println("read error:", err)
				}
				return
			}
			fmt.Printf("\rpeer: %s\n> ", string(msg))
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
		if err := WriteMessage(conn, scanner.Bytes()); err != nil {
			log.Println("write error:", err)
			return
		}
		fmt.Print("> ")
	}
}
