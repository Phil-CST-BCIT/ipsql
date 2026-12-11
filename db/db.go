package db

import (
	"context"
	"fmt"
	"os"
	"syscall"

	"github.com/jackc/pgx/v5"
	"golang.org/x/term"
)

// Connect establishes and returns a database connection.
func Connect(host, db, user string, port int) (*pgx.Conn, error) {
	conninfo := fmt.Sprintf("host=%s port=%d dbname=%s user=%s sslmode=prefer", host, port, db, user)
	cfg, err := pgx.ParseConfig(conninfo)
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
			fmt.Fprintf(os.Stderr, "Failed to read password: %v\n", err)
			os.Exit(1)
		}
		cfg.Password = string(bytePassword)
	}

	return pgx.ConnectConfig(context.TODO(), cfg)
}
