package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"

	"github.com/Phil-CST-BCIT/ipsql.git/internal/mcpclient"
)

func main() {
	sql := flag.String("sql", "", "SELECT statement to send to get_query_plan")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "Usage: ipsql-mcp-client -sql 'SELECT 1' -- SERVER [ARG ...]")
		flag.PrintDefaults()
	}
	flag.Parse()
	if strings.TrimSpace(*sql) == "" || flag.NArg() == 0 {
		flag.Usage()
		os.Exit(2)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	if err := mcpclient.WriteQueryPlan(ctx, mcpclient.Server{Command: flag.Args()}, *sql, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		stop()
		os.Exit(1)
	}
}
