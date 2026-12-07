package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Phil-CST-BCIT/ipsql.git/cli"
	"github.com/Phil-CST-BCIT/ipsql.git/db"
	"github.com/Phil-CST-BCIT/ipsql.git/internal/mcpclient"
	"github.com/Phil-CST-BCIT/ipsql.git/internal/model"
	"github.com/jackc/pgx/v5"
	"github.com/reeflective/readline"
)

func main() {
	cfg := cli.ParseFlags()
	fmt.Printf("Connecting to %s:%d, %s, %s\n", cfg.Host, cfg.Port, cfg.Dbname, cfg.Username)

	conn, err := db.Connect(cfg.Host, cfg.Dbname, cfg.Username, cfg.Port)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Unable to connect to database: %v\n", err)
		os.Exit(1)
	}
	defer func() {
		if err = conn.Close(context.TODO()); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to close database connection: %v\n", err)
		}
	}()

	primaryPrompt := cfg.Dbname + "=# "
	secondaryPrompt := cfg.Dbname + "-# "

	rl := readline.NewShell()
	rl.Config.Set("multiline-column", true)
	// Insert a terminal paste as one buffer so embedded newlines don't submit commands.
	rl.Config.Set("enable-bracketed-paste", true)
	rl.Prompt.Primary(func() string { return primaryPrompt })
	rl.Prompt.Secondary(func() string { return secondaryPrompt })

	rl.AcceptMultiline = func(line []rune) bool {
		input := strings.TrimSpace(string(line))

		if input == "" || input == "exit" {
			return true
		}

		if strings.HasPrefix(input, "\\") {
			return true
		}

		return strings.HasSuffix(input, ";")
	}
	// Display the prompt, read user input.
	for {
		line, err := rl.Readline()
		if errors.Is(err, readline.ErrInterrupt) {
			continue
		}

		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			break
		}

		input := strings.TrimSpace(line)
		switch input {
		case "":
			continue
		case `\q`, "exit":
			fmt.Println("Bye bye")
			return
		}

		ctx := context.Background()
		if strings.HasPrefix(input, `\`) {
			if err := runMetaCommand(ctx, conn, cfg.MCPServer, input); err != nil {
				fmt.Fprintln(os.Stderr, err)
			}
			continue
		}

		if err = runQuery(ctx, conn, line); err != nil {
			fmt.Fprintf(os.Stderr, "query failed: %v\n", line)
			fmt.Fprintf(os.Stderr, "error: %+v\n", err)
		}
	}
}

func runQuery(ctx context.Context, conn *pgx.Conn, sql string, args ...any) error {
	return runQueryWithEmptyMessage(ctx, conn, "", sql, args...)
}

func runMetaCommand(ctx context.Context, conn *pgx.Conn, server string, input string) error {
	command, argument := input, ""
	if separator := strings.IndexFunc(input, unicode.IsSpace); separator >= 0 {
		command, argument = input[:separator], strings.TrimSpace(input[separator:])
	}
	const emptyMsg = "Did not find any relations."
	switch command {
	case `\advise`:
		if argument == "" {
			return fmt.Errorf(`usage: \advise SELECT ...`)
		}
		ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
		defer stop()
		advice, err := model.Advise(ctx, argument, func(ctx context.Context, sql string) (json.RawMessage, error) {
			return mcpclient.QueryPlan(ctx, []string{server}, sql)
		})
		if err != nil {
			return err
		}
		fmt.Println(advice)
		return nil

	case `\plan`:
		if argument == "" {
			return fmt.Errorf(`usage: \plan SELECT ...`)
		}
		ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
		defer stop()
		return mcpclient.WriteQueryPlan(ctx, []string{server}, argument, os.Stdout)

	case `\dt`, `\d`:
		if command == `\d` && argument != "" {
			return runQueryWithEmptyMessage(ctx, conn, emptyMsg, `
                SELECT attname AS column_name,
                       pg_catalog.format_type(atttypid, atttypmod) AS data_type,
                       NOT attnotnull AS nullable
                FROM pg_catalog.pg_attribute
                WHERE attrelid = pg_catalog.to_regclass($1)
                  AND attnum > 0
                  AND NOT attisdropped
                ORDER BY attnum
            `, argument)
		}
		if argument != "" {
			return fmt.Errorf(`usage: \dt`)
		}

		return runQueryWithEmptyMessage(ctx, conn, emptyMsg, `
            SELECT n.nspname AS schema,
                   c.relname AS name,
                   pg_catalog.pg_get_userbyid(c.relowner) AS owner
            FROM pg_catalog.pg_class AS c
            JOIN pg_catalog.pg_namespace AS n ON n.oid = c.relnamespace
            WHERE c.relkind IN ('r', 'p', 'v', 'm', 'S')
              AND (NOT $1 OR c.relkind IN ('r', 'p'))
              AND n.nspname NOT IN ('pg_catalog', 'information_schema')
              AND pg_catalog.pg_table_is_visible(c.oid)
            ORDER BY n.nspname, c.relname
        `, command == `\dt`)

	case `\l`:
		if argument != "" {
			return fmt.Errorf(`usage: \l`)
		}

		return runQuery(ctx, conn, `
            SELECT datname AS name,
                   pg_catalog.pg_get_userbyid(datdba) AS owner,
                   pg_catalog.pg_encoding_to_char(encoding) AS encoding
            FROM pg_catalog.pg_database
            ORDER BY datname
        `)

	default:
		return fmt.Errorf("unknown meta-command %q", command)
	}
}

func runQueryWithEmptyMessage(ctx context.Context, conn *pgx.Conn, emptyMessage string, sql string, args ...any) error {
	rows, err := conn.Query(ctx, sql, args...)
	if err != nil {
		return err
	}
	defer rows.Close()

	fields := rows.FieldDescriptions()
	if len(fields) == 1 && isExplain(sql) {
		fmt.Println(fields[0].Name)
		fmt.Println(strings.Repeat("-", utf8.RuneCountInString(fields[0].Name)))
		for rows.Next() {
			var line string
			if err := rows.Scan(&line); err != nil {
				return err
			}
			fmt.Println(line)
		}
		return rows.Err()
	}

	nameWidth := 0
	for _, field := range fields {
		nameWidth = max(nameWidth, utf8.RuneCountInString(field.Name))
	}

	record := 0
	for rows.Next() {
		values, err := rows.Values()
		if err != nil {
			return err
		}

		record++
		fmt.Printf("-[ RECORD %d ]----\n", record)

		for i, value := range values {
			cell := "NULL"
			if value != nil {
				cell = fmt.Sprint(value)
			}

			// Keep multiline values aligned under the value column.
			lines := strings.Split(cell, "\n")
			fmt.Printf("%-*s | %s\n", nameWidth, fields[i].Name, lines[0])
			for _, line := range lines[1:] {
				fmt.Printf("%-*s | %s\n", nameWidth, "", line)
			}
		}
	}

	if err := rows.Err(); err != nil {
		return err
	}
	if record == 0 && emptyMessage != "" {
		fmt.Println(emptyMessage)
	}
	return nil
}

func isExplain(sql string) bool {
	for {
		sql = strings.TrimLeftFunc(sql, unicode.IsSpace)
		switch {
		case strings.HasPrefix(sql, "--"):
			_, rest, found := strings.Cut(sql, "\n")
			if !found {
				return false
			}
			sql = rest
		case strings.HasPrefix(sql, "/*"):
			sql = sql[2:]
			depth := 1
			for depth > 0 && len(sql) >= 2 {
				switch sql[:2] {
				case "/*":
					depth++
					sql = sql[2:]
				case "*/":
					depth--
					sql = sql[2:]
				default:
					sql = sql[1:]
				}
			}
			if depth > 0 {
				return false
			}
		default:
			const keyword = "EXPLAIN"
			if len(sql) <= len(keyword) || !strings.EqualFold(sql[:len(keyword)], keyword) {
				return false
			}
			rest := sql[len(keyword):]
			next, _ := utf8.DecodeRuneInString(rest)
			return unicode.IsSpace(next) || next == '(' ||
				strings.HasPrefix(rest, "/*") || strings.HasPrefix(rest, "--")
		}
	}
}
