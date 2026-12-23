package main

import (
	"bytes"
	"crypto/tls"
	"flag"
	"fmt"
	"log"
	"net"

	"github.com/page-fault-in-nonpaged-area/p2p/proof/question"
)

func main() {
	address := flag.String("listen", "127.0.0.1:8443", "")
	certificate := flag.String("certificate", "", "")
	key := flag.String("key", "", "")
	flag.Parse()
	pair, err := tls.LoadX509KeyPair(*certificate, *key)
	if err != nil {
		log.Fatal(err)
	}
	listener, err := tls.Listen("tcp", *address, &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS13})
	if err != nil {
		log.Fatal(err)
	}
	for {
		connection, err := listener.Accept()
		if err != nil {
			log.Fatal(err)
		}
		go answer(connection)
	}
}

func answer(connection net.Conn) {
	defer connection.Close()
	text := fmt.Appendf(nil, "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: %d\r\n\r\n%s", len(question.EmptyAnswer), question.EmptyAnswer)
	question := make([]byte, 8192)
	for {
		n, err := connection.Read(question)
		if err != nil {
			return
		}
		if !bytes.HasSuffix(question[:n], []byte("}")) {
			continue
		}
		if _, err := connection.Write(text); err != nil {
			return
		}
	}
}
