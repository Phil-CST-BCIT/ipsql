package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"syscall"

	"github.com/jackc/pgx/v5"
	"github.com/reeflective/readline"
	flag "github.com/spf13/pflag"
	"golang.org/x/term"
)

type pgcfg struct {
	host     string
	port     int
	dbname   string
	username string
}

func main() {
	cfg := parseFlags()
	fmt.Printf("Connecting to %s:%d, %s, %s\n", cfg.host, cfg.port, cfg.dbname, cfg.username)

	conn, err := connect(cfg.host, cfg.dbname, cfg.username, cfg.port)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Unable to connect to database: %v\n", err)
		os.Exit(1)
	}

	defer func() {
		if err = conn.Close(context.TODO()); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to close database connection: %v\n", err)
		}
	}()

	rl := readline.NewShell()
	rl.Prompt.Primary(func() string { return "=> " })
	// Display the prompt, read user input.
	for {
		line, err := rl.Readline()
		if err != nil {
			break
		}
		if line == `\q` {
			fmt.Println("Bye bye")
			break
		}
		if line == "exit" {
			fmt.Println("Bye bye")
			break
		}
		fmt.Println(line)
	}
}

func connect(host, db, user string, port int) (*pgx.Conn, error) {
	conninfo := fmt.Sprintf("host=%s port=%d dbname=%s user=%s sslmode=prefer", host, port, db, user)
	cfg, err := pgx.ParseConfig(conninfo)
	if err != nil {
		return nil, err
	}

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

func parseFlags() pgcfg {
	// create a named set of flags
	fs := flag.NewFlagSet("ipsql", flag.ContinueOnError)
	// avoid defaultUsage
	fs.Usage = func() {}

	// read cli args from the user input
	host := fs.StringP("host", "h", "localhost", "Specifies the host name of the machine on which the server is running")
	port := fs.IntP("port", "p", 5432, "Specifies the TCP port on which the server is listening for connections")
	dbname := fs.StringP("dbname", "d", "", "Specifies the name of the database to connect to (required)")
	username := fs.StringP("username", "U", "", "Connect to the database as the user username (required)")

	// parse the cli args and override '-h'
	if err := fs.Parse(os.Args[1:]); err != nil {
		// print usage only when '--help', not '-h', is passed
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprintf(os.Stderr, "Usage of %s:\n", os.Args)
			fs.PrintDefaults()
			os.Exit(0)
		}
		// print error when '-h' is present without a hostname
		fmt.Fprintln(os.Stderr, err)
		// exist with the incorrect cmd usage error
		os.Exit(2)
	}

	if *dbname == "" {
		fmt.Fprintln(os.Stderr, "Error: --dbname flag is required")
		fs.PrintDefaults()
		os.Exit(2)
	}

	if *username == "" {
		fmt.Fprintln(os.Stderr, "Error: --username flag is required")
		fs.PrintDefaults()
		os.Exit(2)
	}

	return pgcfg{
		host:     *host,
		port:     *port,
		dbname:   *dbname,
		username: *username,
	}
}
