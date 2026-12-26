package planserver

import (
	"bufio"
	"context"
	"encoding/binary"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/Phil-CST-BCIT/ipsql.git/internal/pg"
)

// startup is what a client sent to fakePostgres before being turned away.
type startup struct {
	params   map[string]string
	password string
}

// fakePostgres accepts connections, declines TLS, asks for a cleartext
// password, records the startup parameters and password, then rejects the
// login. It speaks just enough of the protocol to see what a client sends.
func fakePostgres(t *testing.T) (host string, port int, logins <-chan startup) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	received := make(chan startup, 8)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				if login, ok := handshake(conn); ok {
					received <- login
				}
			}()
		}
	}()
	address := listener.Addr().(*net.TCPAddr)
	return address.IP.String(), address.Port, received
}

func handshake(conn net.Conn) (startup, bool) {
	reader := bufio.NewReader(conn)
	for {
		var header [8]byte
		if _, err := io.ReadFull(reader, header[:]); err != nil {
			return startup{}, false
		}
		length := binary.BigEndian.Uint32(header[:4])
		code := binary.BigEndian.Uint32(header[4:])
		if code == 80877103 || code == 80877104 { // SSLRequest, GSSENCRequest
			conn.Write([]byte{'N'})
			continue
		}
		body := make([]byte, length-8)
		if _, err := io.ReadFull(reader, body); err != nil {
			return startup{}, false
		}
		login := startup{params: map[string]string{}}
		fields := strings.Split(string(body), "\x00")
		for i := 0; i+1 < len(fields) && fields[i] != ""; i += 2 {
			login.params[fields[i]] = fields[i+1]
		}

		conn.Write([]byte{'R', 0, 0, 0, 8, 0, 0, 0, 3}) // AuthenticationCleartextPassword
		var kind [5]byte
		if _, err := io.ReadFull(reader, kind[:]); err != nil || kind[0] != 'p' {
			return login, true
		}
		password := make([]byte, binary.BigEndian.Uint32(kind[1:])-4)
		if _, err := io.ReadFull(reader, password); err != nil {
			return login, true
		}
		login.password = strings.TrimSuffix(string(password), "\x00")

		fields = []string{"SFATAL", "C28P01", "Mtest server rejects every login", "", ""}
		message := strings.Join(fields, "\x00")
		reply := binary.BigEndian.AppendUint32([]byte{'E'}, uint32(len(message)+4))
		conn.Write(append(reply, message...))
		return login, true
	}
}

func TestPlanUsesSessionConnection(t *testing.T) {
	host, port, logins := fakePostgres(t)

	// Inherited PG* settings must not redirect the plan to another database.
	t.Setenv("PGHOST", "wrong.invalid")
	t.Setenv("PGPORT", "1")
	t.Setenv("PGDATABASE", "wrong_db")
	t.Setenv("PGUSER", "wrong_user")
	t.Setenv("PGSSLMODE", "disable")
	t.Setenv("PGPASSFILE", t.TempDir()+"/none")
	t.Setenv(pg.ConnInfoEnv, pg.ConnString(host, "app db", "alice", port))
	t.Setenv("PGPASSWORD", "s3cret")

	config, err := connConfig()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := getQueryPlan(context.Background(), config, "SELECT 1"); err == nil {
		t.Fatal("expected the fake server to reject the login")
	}

	var login startup
	select {
	case login = <-logins:
	case <-time.After(5 * time.Second):
		t.Fatal("the server never connected to the session's host and port")
	}
	if login.params["database"] != "app db" || login.params["user"] != "alice" || login.password != "s3cret" {
		t.Fatalf("server connected with database=%q user=%q password=%q; want database=\"app db\" user=\"alice\" password=\"s3cret\"",
			login.params["database"], login.params["user"], login.password)
	}
	if login.params["statement_timeout"] != "10s" {
		t.Fatalf("statement_timeout = %q; want 10s", login.params["statement_timeout"])
	}
}

func TestConnConfigFromSession(t *testing.T) {
	t.Setenv("PGHOST", "wrong.invalid")
	t.Setenv("PGDATABASE", "wrong_db")
	t.Setenv(pg.ConnInfoEnv, pg.ConnString("db.internal", "app", "alice", 6543))
	config, err := connConfig()
	if err != nil {
		t.Fatal(err)
	}
	if config.Host != "db.internal" || config.Port != 6543 || config.Database != "app" || config.User != "alice" {
		t.Fatalf("config = %s:%d %s %s", config.Host, config.Port, config.Database, config.User)
	}
	// sslmode=prefer from ipsql's connection string wins over the environment.
	if config.TLSConfig == nil || len(config.Fallbacks) == 0 {
		t.Fatal("expected sslmode=prefer from the session connection string")
	}
}

func TestConnConfigStandalone(t *testing.T) {
	// Run without ipsql, the server keeps using the PG* environment.
	t.Setenv(pg.ConnInfoEnv, "")
	t.Setenv("PGHOST", "env.internal")
	t.Setenv("PGPORT", "7000")
	t.Setenv("PGDATABASE", "env_db")
	config, err := connConfig()
	if err != nil {
		t.Fatal(err)
	}
	if config.Host != "env.internal" || config.Port != 7000 || config.Database != "env_db" {
		t.Fatalf("config = %s:%d %s", config.Host, config.Port, config.Database)
	}
}

func TestConnConfigInvalid(t *testing.T) {
	t.Setenv(pg.ConnInfoEnv, "host='unterminated")
	if _, err := connConfig(); err == nil {
		t.Fatal("expected an error for an invalid connection string")
	}
}
