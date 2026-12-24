package lab

import (
	"bufio"
	"crypto/tls"
	"encoding/binary"
	"io"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgproto3"
)

const (
	databasePort  = 23432
	databaseName  = "p2p"
	frameHeader   = 5
	frameLength   = 4
	statementKind = 'Q'
	wrongPassword = "28P01"
	greetingLimit = 10 * time.Second
)

type Commits string

const (
	NoCommits      Commits = "none"
	CommitsOfReads Commits = "reads"
	CommitsOfWork  Commits = "changes"
)

type DatabaseGate struct {
	Address string

	database *Database
	config   *tls.Config
	mutex    sync.Mutex
	cut      bool
	open     map[net.Conn]bool
	loses    Commits
	watch    func(sent []byte)
}

type relay struct {
	gate           *DatabaseGate
	client, server net.Conn
	loses          atomic.Bool
}

func (d *Database) newGate(name string) *DatabaseGate {
	host := d.lab.address()
	at := net.JoinHostPort(host, strconv.Itoa(databasePort))
	g := &DatabaseGate{
		Address:  (&url.URL{Scheme: "postgres", User: url.User(d.User()), Host: at, Path: "/" + databaseName}).String(),
		database: d, config: d.lab.Authority.serverConfig(name+"-database", host), open: map[net.Conn]bool{},
	}
	listener, err := net.Listen("tcp", at)
	d.lab.must(err)
	d.lab.t.Cleanup(func() { listener.Close(); g.Cut() })
	go func() {
		for {
			client, err := listener.Accept()
			if err != nil {
				return
			}
			go g.serve(client)
		}
	}()
	return g
}

func (g *DatabaseGate) Cut() {
	g.mutex.Lock()
	defer g.mutex.Unlock()
	g.cut = true
	for client := range g.open {
		client.Close()
	}
}

func (g *DatabaseGate) Open() {
	g.mutex.Lock()
	defer g.mutex.Unlock()
	g.cut = false
}

func (g *DatabaseGate) LoseCommits(which Commits) {
	g.mutex.Lock()
	defer g.mutex.Unlock()
	g.loses = which
}

func (g *DatabaseGate) losesCommit(isRead bool) bool {
	g.mutex.Lock()
	defer g.mutex.Unlock()
	return isRead && g.loses == CommitsOfReads || !isRead && g.loses == CommitsOfWork
}

func (g *DatabaseGate) Watch(watch func(sent []byte)) {
	g.mutex.Lock()
	defer g.mutex.Unlock()
	g.watch = watch
}

func (g *DatabaseGate) tell(sent []byte) {
	g.mutex.Lock()
	watch := g.watch
	g.mutex.Unlock()
	if watch != nil {
		watch(sent)
	}
}

func (g *DatabaseGate) enter(client net.Conn) bool {
	g.mutex.Lock()
	defer g.mutex.Unlock()
	if !g.cut {
		g.open[client] = true
	}
	return !g.cut
}

func (g *DatabaseGate) leave(client net.Conn) {
	g.mutex.Lock()
	defer g.mutex.Unlock()
	delete(g.open, client)
}

func (g *DatabaseGate) serve(plain net.Conn) {
	defer plain.Close()
	if !g.enter(plain) {
		return
	}
	defer g.leave(plain)
	plain.SetDeadline(time.Now().Add(greetingLimit))
	first, err := pgproto3.NewBackend(plain, plain).ReceiveStartupMessage()
	if _, encrypted := first.(*pgproto3.SSLRequest); err != nil || !encrypted {
		return
	}
	plain.Write([]byte("S"))
	client := tls.Server(plain, g.config)
	backend := pgproto3.NewBackend(client, client)
	first, err = backend.ReceiveStartupMessage()
	if err != nil {
		return
	}
	switch first := first.(type) {
	case *pgproto3.CancelRequest:
		g.cancel(first)
	case *pgproto3.StartupMessage:
		if server := g.welcome(backend, first); server != nil {
			plain.SetDeadline(time.Time{})
			(&relay{gate: g, client: client, server: server}).run()
		}
	}
}

func (g *DatabaseGate) cancel(request *pgproto3.CancelRequest) {
	config, err := pgconn.ParseConfig(g.database.address())
	if err != nil {
		return
	}
	connection, err := net.DialTimeout("tcp", net.JoinHostPort(config.Host, strconv.Itoa(int(config.Port))), greetingLimit)
	if err != nil {
		return
	}
	defer connection.Close()
	if message, err := request.Encode(nil); err == nil {
		connection.Write(message)
		io.Copy(io.Discard, connection)
	}
}

func (g *DatabaseGate) welcome(client *pgproto3.Backend, startup *pgproto3.StartupMessage) net.Conn {
	client.Send(&pgproto3.AuthenticationCleartextPassword{})
	if client.Flush() != nil || client.SetAuthType(pgproto3.AuthTypeCleartextPassword) != nil {
		return nil
	}
	answer, err := client.Receive()
	given, isPassword := answer.(*pgproto3.PasswordMessage)
	if err != nil || !isPassword {
		return nil
	}
	if given.Password != g.database.Password() || startup.Parameters["database"] != databaseName {
		client.Send(&pgproto3.ErrorResponse{Severity: "FATAL", SeverityUnlocalized: "FATAL", Code: wrongPassword, Message: "password authentication failed"})
		client.Flush()
		return nil
	}
	server, err := g.database.connect(startup.Parameters["application_name"])
	if err != nil {
		return nil
	}
	client.Send(&pgproto3.AuthenticationOk{})
	for name, value := range server.ParameterStatuses {
		client.Send(&pgproto3.ParameterStatus{Name: name, Value: value})
	}
	client.Send(&pgproto3.BackendKeyData{ProcessID: server.PID, SecretKey: server.SecretKey})
	client.Send(&pgproto3.ReadyForQuery{TxStatus: server.TxStatus})
	if client.Flush() != nil {
		server.Conn.Close()
		return nil
	}
	return server.Conn
}

func (r *relay) run() {
	defer r.client.Close()
	defer r.server.Close()
	go r.answers()
	r.requests()
}

func (r *relay) requests() {
	from, to := bufio.NewReader(r.client), bufio.NewWriter(r.server)
	isRead := false
	for {
		frame, err := readFrame(from)
		if err != nil {
			return
		}
		r.gate.tell(frame)
		if frame[0] == statementKind {
			statement := strings.ToLower(string(frame[frameHeader:min(len(frame), 200)]))
			if strings.HasPrefix(statement, "begin") {
				isRead = strings.Contains(statement, "read only")
			}
			if strings.HasPrefix(statement, "commit") && r.gate.losesCommit(isRead) {
				r.loses.Store(true)
			}
		}
		if _, err := to.Write(frame); err != nil {
			return
		}
		if from.Buffered() == 0 && to.Flush() != nil {
			return
		}
	}
}

func readFrame(from io.Reader) ([]byte, error) {
	header := make([]byte, frameHeader)
	if _, err := io.ReadFull(from, header); err != nil {
		return nil, err
	}
	size := int(binary.BigEndian.Uint32(header[1:])) - frameLength
	if size < 0 {
		return nil, io.ErrUnexpectedEOF
	}
	frame := append(header, make([]byte, size)...)
	_, err := io.ReadFull(from, frame[frameHeader:])
	return frame, err
}

func (r *relay) answers() {
	defer r.client.Close()
	buffer := make([]byte, 64<<10)
	for {
		size, err := r.server.Read(buffer)
		if err != nil || r.loses.Load() {
			return
		}
		if _, err := r.client.Write(buffer[:size]); err != nil {
			return
		}
	}
}
