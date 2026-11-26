package main

import (
	"log"
	"net"

	"github.com/abdooman21/sockts/chat"
)

func main() {

	conn, err := net.Dial("tcp", "localhost:8090")
	if err != nil {
		log.Print("not Found", err)
	}
	defer conn.Close()

	chat.ChatSession(conn)
}
