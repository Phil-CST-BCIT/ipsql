## Intelligent PSQL

An interactive Postgres client for performance tuning on SELECT queries 

### Install Deps

1. install [Go](https://github.com/golang/go)

2. run `go mod tidy` under project root

### Build MCP Server

- run `go build -o ~/.bin/ipsql-mcp ./cmd/ipsql-mcp`

## Usage

```bash
ipsql -d <dbname> -U <username> -m <mcp-sever-executable>

dbname#=> \advise SELECT 1;
```

## Acceptable Flags

| Full Name | Shorthand | Description | Required | Default |
| ----------- | ----------- | ----------- | ----------- | ----------- |
| --host | -h | the host name | false | localhost |
| --port | -p | the port number | false | 5432 |
| --dbname | -d | the database name | true | n/a | 
| --username | -U | the login user | true | n/a |
| --mcp-server | -m | the executable for the mcp server which the iPSQL will connect to | false | ipsql-mcp |

## Environment Variables

| Name | Description | Default |
| ----------- | ----------- | ----------- |
| IPSQL_MODEL_BASE_URL | the url to communicate with the model | n/a |
| IPSQL_MODEL_API_KEY | the API key the model uses to authorize the requests | n/a |
| IPSQL_MODEL_ID | the model id | n/a |


