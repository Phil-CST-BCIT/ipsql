package cli

import (
	"errors"
	"fmt"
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

// ParseFlags reads and parses flags from the cli and return a PgCfg
func ParseFlags() PgCfg {
	// create a named set of flags
	fs := flag.NewFlagSet("ipsql", flag.ContinueOnError)
	// avoid defaultUsage
	fs.Usage = func() {}

	// read cli args from the user input
	host := fs.StringP("host", "h", "localhost", "Specifies the host name of the machine on which the server is running")
	port := fs.IntP("port", "p", 5432, "Specifies the TCP port on which the server is listening for connections")
	dbname := fs.StringP("dbname", "d", "", "Specifies the name of the database to connect to (required)")
	username := fs.StringP("username", "U", "", "Connect to the database as the user username (required)")
	mcpServer := fs.String("mcp-server", "ipsql-mcp", "MCP server executable used by \\plan and \\advise")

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

	return PgCfg{
		Host:      *host,
		Port:      *port,
		Dbname:    *dbname,
		Username:  *username,
		MCPServer: *mcpServer,
	}
}
