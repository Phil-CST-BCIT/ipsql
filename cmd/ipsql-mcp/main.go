// Command ipsql-mcp serves get_query_plan over MCP on stdin and stdout.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/Phil-CST-BCIT/ipsql.git/internal/planserver"
)

func main() {
	if err := planserver.Serve(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
