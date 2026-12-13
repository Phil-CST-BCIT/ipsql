## Intelligent PSQL

An interactive Postgres client for performance tuning on SELECT queries

### Prerequisites

1. Install [Go](https://github.com/golang/go) at version >= 1.27.4

2. Run `go mod tidy` under the project root directory to sync dependencies

### Build MCP Server

#### Build the CLI

- Run `go build -o ~/.bin/ipsql ./cmd/ipsql`

#### Build the MCP server

- run `go build -o ~/.bin/ipsql-mcp ./cmd/ipsql-mcp`

## Usage

```bash
~/.bin/ipsql -d <dbname> -U <username> -m ~/.bin/ipsql-mcp

dbname=# \advise SELECT 1;
```

## Supported Commands

| Name                   | Description                |
| ---------------------- | -------------------------- |
| `\l`                   | List databases             |
| `\dt`                  | List tables                |
| `\d <table name>`      | Describe the table         |
| `\advise <SELECT ...>` | Advise on the SELECT query |

## Acceptable Flags

| Full Name    | Shorthand | Description                                                       | Required | Default   |
| ------------ | --------- | ----------------------------------------------------------------- | -------- | --------- |
| --host       | -h        | the host name                                                     | false    | localhost |
| --port       | -p        | the port number                                                   | false    | 5432      |
| --dbname     | -d        | the database name                                                 | true     | n/a       |
| --username   | -U        | the login user                                                    | true     | n/a       |
| --mcp-server | -m        | the executable for the mcp server which the iPSQL will connect to | false    | ipsql-mcp |

## Environment Variables

| Name                 | Description                                                                                                           | Default |
| -------------------- | --------------------------------------------------------------------------------------------------------------------- | ------- |
| IPSQL_MODEL_BASE_URL | An OpenAI-compatible API base URL for the model; If it's a remote-hosted model, connections to the URL must be HTTPS. | n/a     |
| IPSQL_MODEL_API_KEY  | the API key the model uses to authorize the requests                                                                  | n/a     |
| IPSQL_MODEL_ID       | the model id                                                                                                          | n/a     |
