package pg

import (
	"context"
	"fmt"
	"os"
	"strings"
	"syscall"

	"github.com/jackc/pgx/v5"
	"golang.org/x/term"
)

// ConnInfoEnv names the environment variable that carries ipsql's connection
// string to the ipsql-mcp server, so plans come from the database the user
// connected to. The password travels separately, in PGPASSWORD.
const ConnInfoEnv = "IPSQL_PG_CONNINFO"

// Connect establishes and returns a database connection.
func Connect(ctx context.Context, host, db, user string, port int) (*pgx.Conn, error) {
	cfg, err := pgx.ParseConfig(ConnString(host, db, user, port))
	if err != nil {
		return nil, err
	}
	// todo: manage ENV in a central place
	if pwd := os.Getenv("PGPASSWORD"); pwd != "" {
		cfg.Password = pwd
	} else {
		fmt.Print("Enter PostgreSQL password: ")
		bytePassword, err := term.ReadPassword(int(syscall.Stdin))
		fmt.Println() // Print a newline since ReadPassword swallows the Enter key
		if err != nil {
			return nil, fmt.Errorf("read password: %w", err)
		}
		cfg.Password = string(bytePassword)
	}

	return pgx.ConnectConfig(ctx, cfg)
}

// ConnString builds a keyword/value connection string with every value quoted,
// so user-supplied values cannot contain spaces that break parsing or inject
// extra keywords such as a different host. Its settings take precedence over
// PG* environment variables and service files.
func ConnString(host, db, user string, port int) string {
	return fmt.Sprintf("host=%s port=%d dbname=%s user=%s sslmode=prefer",
		quote(host), port, quote(db), quote(user))
}

var conninfoEscaper = strings.NewReplacer(`\`, `\\`, `'`, `\'`)

func quote(value string) string {
	return "'" + conninfoEscaper.Replace(value) + "'"
}
