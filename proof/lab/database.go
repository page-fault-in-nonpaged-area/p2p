package lab

import (
	"context"
	"crypto/rand"
	"errors"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	serverVariable = "P2P_TEST_DATABASE"
	databaseLimit  = time.Minute
	databaseTries  = 40
	databasePause  = 250 * time.Millisecond
)

var errNoServer = errors.New("The tests need a Postgres: put its address into " + serverVariable + ", such as postgres://p2p_m:try@127.0.0.1:5432/postgres?sslmode=disable.")

type Database struct {
	PasswordFile string

	lab    *Lab
	name   string
	mutex  sync.Mutex
	secret string
}

func server() (*url.URL, error) {
	address, err := url.Parse(os.Getenv(serverVariable))
	if err != nil || address.Host == "" || address.User.Username() == "" {
		return nil, errNoServer
	}
	return address, nil
}

func (l *Lab) newDatabase(template string) *Database {
	l.t.Helper()
	name := "p2p_proof_" + strings.ToLower(rand.Text())
	d := &Database{lab: l, name: name, PasswordFile: l.path(name + "-password")}
	d.NewPassword()
	statement := "CREATE DATABASE " + name
	if template != "" {
		statement += " TEMPLATE " + template
	}
	l.must(administer(statement))
	l.t.Cleanup(func() {
		if err := administer("DROP DATABASE IF EXISTS " + name + " WITH (FORCE)"); err != nil {
			l.t.Errorf("the database %s of this test stays: %v", name, err)
		}
	})
	return d
}

func administer(statement string) error {
	address, err := server()
	if err != nil {
		return err
	}
	for try := 1; ; try++ {
		err = onServer(address.String(), func(ctx context.Context, connection *pgx.Conn) error {
			_, err := connection.Exec(ctx, statement)
			return err
		})
		if err == nil || try == databaseTries {
			return err
		}
		time.Sleep(databasePause)
	}
}

func onServer(address string, work func(ctx context.Context, connection *pgx.Conn) error) error {
	ctx, stop := context.WithTimeout(context.Background(), databaseLimit)
	defer stop()
	connection, err := pgx.Connect(ctx, address)
	if err != nil {
		return err
	}
	defer connection.Close(ctx)
	return work(ctx, connection)
}

func (d *Database) address() string {
	address, err := server()
	d.lab.must(err)
	address.Path = "/" + d.name
	return address.String()
}

func (d *Database) NewPassword() (password string) {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	d.secret = rand.Text() + rand.Text()
	d.lab.must(os.WriteFile(d.PasswordFile, []byte(d.secret+"\n"), 0o600))
	return d.secret
}

func (d *Database) Password() string {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	return d.secret
}

func (d *Database) connect(program string) (*pgconn.HijackedConn, error) {
	ctx, stop := context.WithTimeout(context.Background(), databaseLimit)
	defer stop()
	config, err := pgconn.ParseConfig(d.address())
	if err != nil {
		return nil, err
	}
	config.RuntimeParams["application_name"] = program
	connection, err := pgconn.ConnectConfig(ctx, config)
	if err != nil {
		return nil, err
	}
	return connection.Hijack()
}

func (d *Database) Copy() *Database {
	d.lab.t.Helper()
	return d.lab.newDatabase(d.name)
}

func (d *Database) ByHand(statement string, values ...any) int64 {
	d.lab.t.Helper()
	var rows int64
	if err := onServer(d.address(), func(ctx context.Context, connection *pgx.Conn) error {
		done, err := connection.Exec(ctx, statement, values...)
		rows = done.RowsAffected()
		return err
	}); err != nil {
		d.lab.t.Fatalf("%s: %v", statement, err)
	}
	return rows
}

func (d *Database) Rows(statement string, values ...any) []string {
	d.lab.t.Helper()
	var texts []string
	if err := onServer(d.address(), func(ctx context.Context, connection *pgx.Conn) (err error) {
		texts, err = textsOf(ctx, connection, statement, values...)
		return err
	}); err != nil {
		d.lab.t.Fatalf("%s: %v", statement, err)
	}
	return texts
}

func textsOf(ctx context.Context, connection *pgx.Conn, statement string, values ...any) ([]string, error) {
	rows, err := connection.Query(ctx, statement, values...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func (d *Database) Content() []byte {
	d.lab.t.Helper()
	var content strings.Builder
	d.lab.must(onServer(d.address(), func(ctx context.Context, connection *pgx.Conn) error {
		tables, err := textsOf(ctx, connection, "SELECT quote_ident(tablename) FROM pg_tables WHERE schemaname = 'public' ORDER BY tablename")
		if err != nil {
			return err
		}
		for _, table := range tables {
			rows, err := textsOf(ctx, connection, "SELECT t::text FROM "+table+" t")
			if err != nil {
				return err
			}
			content.WriteString(table + "\n" + strings.Join(rows, "\n") + "\n")
		}
		return nil
	}))
	return []byte(content.String())
}

func (d *Database) User() string {
	d.lab.t.Helper()
	address, err := server()
	d.lab.must(err)
	return address.User.Username()
}
