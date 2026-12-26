package config

import (
	"errors"
	"fmt"
	"io"
	"os"

	flag "github.com/spf13/pflag"
)

// PgCfg contains connection info for the database
type PgCfg struct {
	Host      string
	Port      int
	Dbname    string
	Username  string
	MCPServer string
}

// ParseFlags reads and parses flags from the cli and return a PgCfg.
// It exits the process on --help (status 0) or invalid usage (status 2).
func ParseFlags() PgCfg {
	cfg, err := parse(os.Args[0], os.Args[1:], os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		os.Exit(0)
	}
	if err != nil {
		os.Exit(2)
	}
	return cfg
}

// parse parses args into a PgCfg, writing usage and error messages to output.
// It returns flag.ErrHelp when '--help' is passed.
func parse(program string, args []string, output io.Writer) (PgCfg, error) {
	// create a named set of flags
	fs := flag.NewFlagSet("ipsql", flag.ContinueOnError)
	fs.SetOutput(output)
	// avoid defaultUsage
	fs.Usage = func() {}

	// read cli args from the user input
	host := fs.StringP("host", "h", "localhost", "Specifies the host name of the machine on which the server is running")
	port := fs.IntP("port", "p", 5432, "Specifies the TCP port on which the server is listening for connections")
	dbname := fs.StringP("dbname", "d", "", "Specifies the name of the database to connect to (required)")
	username := fs.StringP("username", "U", "", "Connect to the database as the user username (required)")
	mcpServer := fs.StringP("mcp-server", "m", "ipsql-mcp", "MCP server executable used by \\plan and \\advise")

	// parse the cli args and override '-h'
	if err := fs.Parse(args); err != nil {
		// print usage only when '--help', not '-h', is passed
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprintf(output, "Usage of %s:\n", program)
			fs.PrintDefaults()
			return PgCfg{}, err
		}
		// print error when '-h' is present without a hostname
		fmt.Fprintln(output, err)
		return PgCfg{}, err
	}

	if *dbname == "" {
		err := errors.New("--dbname flag is required")
		fmt.Fprintln(output, "Error:", err)
		fs.PrintDefaults()
		return PgCfg{}, err
	}

	if *username == "" {
		err := errors.New("--username flag is required")
		fmt.Fprintln(output, "Error:", err)
		fs.PrintDefaults()
		return PgCfg{}, err
	}

	return PgCfg{
		Host:      *host,
		Port:      *port,
		Dbname:    *dbname,
		Username:  *username,
		MCPServer: *mcpServer,
	}, nil
}
