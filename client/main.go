package main

import (
	"log"
	"net"

	httputils "github.com/abdooman21/sockts/utils"
	"github.com/abdooman21/sockts/wsutils"
)

func main() {

	conn, err := net.Dial("tcp", "localhost:8090")
	if err != nil {
		log.Print("not Found", err)
		return
	}
	defer conn.Close()

	conn, err = httputils.ClientWebsocketHandshake(conn, "localhost:8090", "/chat")
	if err != nil {
		log.Print("Failed to start session: ", err)
		return
	}
	wsutils.WsSession(conn)
}
