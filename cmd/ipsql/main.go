// Command ipsql is an interactive PostgreSQL client with plan-based query advice.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/Phil-CST-BCIT/ipsql.git/internal/config"
	"github.com/Phil-CST-BCIT/ipsql.git/internal/meta"
	"github.com/Phil-CST-BCIT/ipsql.git/internal/pg"
	"github.com/Phil-CST-BCIT/ipsql.git/internal/planner"
	"github.com/Phil-CST-BCIT/ipsql.git/internal/repl"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run keeps deferred cleanup out of main, since os.Exit skips defers.
func run() error {
	cfg := config.ParseFlags()
	fmt.Printf("Connecting to %s:%d, %s, %s\n", cfg.Host, cfg.Port, cfg.Dbname, cfg.Username)

	conn, err := pg.Connect(context.Background(), cfg.Host, cfg.Dbname, cfg.Username, cfg.Port)
	if err != nil {
		return fmt.Errorf("unable to connect to database: %w", err)
	}
	defer func() {
		if err := conn.Close(context.Background()); err != nil {
			fmt.Fprintf(os.Stderr, "failed to close database connection: %v\n", err)
		}
	}()

	// \plan and \advise must use the same database, user and password as this session.
	conninfo := pg.ConnString(cfg.Host, cfg.Dbname, cfg.Username, cfg.Port)
	plans := planner.New(cfg.MCPServer, conninfo, conn.Config().Password)

	return repl.Run(context.Background(), repl.Options{
		Database: cfg.Dbname,
		Handler:  meta.New(conn, plans, os.Stdout),
		Out:      os.Stdout,
		Err:      os.Stderr,
	})
}
