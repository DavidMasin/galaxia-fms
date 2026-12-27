// Echo sends back what it gets on port 5006, for TestOnThisComputer: it runs in a container that the tested computer
// opens connections to.
package main

import (
	"io"
	"log"
	"net"
)

func main() {
	packets, err := net.ListenPacket("udp4", ":5006")
	if err != nil {
		log.Fatal(err)
	}
	go func() {
		buffer := make([]byte, 1500)
		for {
			n, from, err := packets.ReadFrom(buffer)
			if err != nil {
				log.Fatal(err)
			}
			_, _ = packets.WriteTo(buffer[:n], from)
		}
	}()
	listener, err := net.Listen("tcp4", ":5006")
	if err != nil {
		log.Fatal(err)
	}
	for {
		connection, err := listener.Accept()
		if err != nil {
			log.Fatal(err)
		}
		go func() {
			defer connection.Close()
			_, _ = io.Copy(connection, connection)
		}()
	}
}
