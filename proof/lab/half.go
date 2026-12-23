package lab

import (
	"bufio"
	"crypto/tls"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type Half struct {
	lab        *Lab
	address    string
	call       Call
	connection *tls.Conn
}

func (l *Lab) SendHalf(address string, call Call, half []byte) *Half {
	l.t.Helper()
	connection, err := tls.Dial("tcp", strings.TrimPrefix(address, "https://"), &tls.Config{RootCAs: l.Authority.Roots})
	l.must(err)
	l.t.Cleanup(func() { connection.Close() })
	fmt.Fprintf(connection, "%s %s HTTP/1.1\r\nHost: p2p\r\nAuthorization: Bearer %s\r\nContent-Type: application/json\r\nContent-Length: %d\r\n\r\n",
		call.Method, call.Path, call.Credential, 2*len(half))
	connection.Write(half)
	return &Half{l, address, call, connection}
}

func (h *Half) End() { h.connection.CloseWrite() }

func (h *Half) Close() { h.connection.Close() }

func (h *Half) Answer(within time.Duration) (Answer, bool) {
	h.lab.t.Helper()
	h.connection.SetReadDeadline(time.Now().Add(within))
	reply, err := http.ReadResponse(bufio.NewReader(h.connection), nil)
	if err != nil {
		return Answer{}, false
	}
	answer, err := h.lab.read(h.address, h.call, reply)
	return answer, err == nil
}
