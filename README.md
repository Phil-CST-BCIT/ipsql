# Intelligent PSQL

`ipsql` is an interactive PostgreSQL client that helps you tune the performance of SELECT queries.

## Prerequisites

1. Install [Go](https://go.dev/dl/) 1.27.4 or later.
2. From the project root, run `go mod download` to download the dependencies.

## Build

Build the CLI:

```bash
go build -o ~/.bin/ipsql ./cmd/ipsql
```

Build the MCP server, which `ipsql` uses to get query plans:

```bash
go build -o ~/.bin/ipsql-mcp ./cmd/ipsql-mcp
```

## Usage

Start `ipsql`, passing the path to the MCP server with `-m`:

```bash
~/.bin/ipsql -d <dbname> -U <username> -m ~/.bin/ipsql-mcp
```

Then enter SQL or a command at the prompt:

```text
<dbname>=# \advise SELECT * FROM users WHERE email = 'a@example.com';
```

## Supported Commands

| Command                 | Description                                                  |
| ----------------------- | ------------------------------------------------------------ |
| `\l`                    | List databases.                                              |
| `\dt`                   | List tables.                                                 |
| `\d <table>`            | Describe a table's columns.                                  |
| `\plan <SELECT ...>`    | Show the estimated query plan as JSON.                       |
| `\advise <SELECT ...>`  | Get performance advice on a SELECT query from the model.     |
| `\q` or `exit`          | Quit.                                                        |

## Flags

| Flag           | Short | Description                                                                 | Required | Default     |
| -------------- | ----- | --------------------------------------------------------------------------- | -------- | ----------- |
| `--host`       | `-h`  | Host name of the database server.                                           | No       | `localhost` |
| `--port`       | `-p`  | Port of the database server.                                                | No       | `5432`      |
| `--dbname`     | `-d`  | Name of the database to connect to.                                         | Yes      |             |
| `--username`   | `-U`  | User to connect as.                                                         | Yes      |             |
| `--mcp-server` | `-m`  | MCP server executable used by `\plan` and `\advise`: a name on your `PATH` or a full path. | No       | `ipsql-mcp` |

## Environment Variables

`\advise` requires all three of these variables. Other commands do not use them.

| Variable               | Description                                                                                                                                  |
| ---------------------- | -------------------------------------------------------------------------------------------------------------------------------------------- |
| `IPSQL_MODEL_BASE_URL` | Base URL of an OpenAI-compatible API, for example `https://api.example.com/v1`. It must use HTTPS unless the host is `localhost` or a loopback address. |
| `IPSQL_MODEL_API_KEY`  | API key sent to the model endpoint.                                                                                                          |
| `IPSQL_MODEL_ID`       | ID of the model to use.                                                                                                                      |
