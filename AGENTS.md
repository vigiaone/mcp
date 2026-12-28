# AGENTS.md — mcp

An MCP server over stdio (go-sdk) that reads Vigia's central panel and modules. No page, no port, no state.

## Commands

```sh
gofmt -l .                  # must print nothing
go vet ./...
go test -race ./...         # no network: fake modules, and the real program over stdio
./contracts.sh              # the modules' contracts again, from their repositories
docker build -t vigia-mcp:local .
```

## Map

| File | What it holds |
|---|---|
| `catalog.go` | every question: module, path, arguments, and what `vigia_attention` asks |
| `client.go` | the only code that calls a module: arguments to address, GET, errors, cutting long answers |
| `server.go` | the tools, their descriptions and schemas, `vigia_attention`, `vigia_status` |
| `config.go` | addresses and tokens |
| `main.go` | the command: serve, `check`, `version` |
| `testdata/contracts` | copies of the modules' `openapi.yaml` |

## Rules a change must keep

1. **Only GET, only the catalog.** No free-form path or query (`TestEveryQuestionIsAGet`,
   `TestArgumentsAreChecked`). What writes gets its own tools and its own decision.
2. **The catalog follows the contracts** (`TestCatalogMatchesTheContracts`). A GET left out on purpose goes in
   `left`, with the reason.
3. **The token** goes only over https or to this machine, follows no redirect, and is in no error, answer or
   log. Errors never quote a module's body (`TestErrorsKeepSecrets`, `TestLogsNeverHoldWhatWasAsked`).
4. **Every result says it is data** (`asData`), and no answer passes `maxAnswer` (`TestLongAnswersAreCut`).
5. **stdout is the protocol's.** Anything else goes to stderr.
6. **Neutral**: no name of ours in the catalog (`TestNeutral`).
7. **The image is `images/vigia-mcp`.** `images/mcp` belongs to another project: `.gitlab-ci.yml` sets the name.

## Releasing

`VERSION` is `X.Y.Z` and CI adds the build. Every version has its `CHANGELOG.md` entry, and the README names
the same version. Code, comments, commits and documents in English.
