# mcp

vigia-mcp gives an AI agent [Vigia](https://vigia.one) as MCP tools: what is down, what is vulnerable, what
can be updated, what changed. For whoever runs Vigia, or some of its modules, and works with an agent
that speaks [MCP](https://modelcontextprotocol.io).

> **The goal of Vigia is to be used by an agent, through the API.** This server is the short way there: the
> agent asks, writes the plan, you approve it, and it carries the plan out with its own access.

**It only reads.** Nothing here changes anything in Vigia or in your machines.

## Contents

- [The tools](#the-tools)
- [Install](#install)
- [Settings](#settings)
- [What to ask](#what-to-ask)
- [Security](#security)
- [Container images](#container-images)
- [Development](#development)
- [License](#license)

## The tools

| Tool | What it answers |
|---|---|
| `vigia_attention` | what needs attention now, from every connected module at once |
| `vigia_status` | which modules are connected, and whether each one is healthy |
| `centraliza` | the last thing each module reported to the central panel, per organization |
| `monitora` | is everything up? |
| `rastreia` | what is vulnerable? |
| `atualiza` | what can be updated? |
| `registra` | what was updated? |
| `fareja` | is anyone abusing the GitLab or Forgejo? |
| `inspeciona` | is the Kubernetes cluster safe? |
| `valida` | what would a stranger find in the web addresses? |
| `atende` | is anyone waiting for an answer on the mirrors? |

Only the modules you connect appear. One is enough.

## Install

You need Docker on the machine where the agent runs, and one token per module. No Vigia yet? See
[instala](https://gitlab.gutocarvalho.net/open/vigia/instala).

**1. Make the tokens**, on the server, each with an expiry and the `read` scope only. In a module's own
installation:

```sh
docker compose exec rastreia /rastreia token add mcp --days 90 --scope read
docker compose exec centraliza /centraliza token add mcp --days 90 --scope read --scope org:<your organization>
```

If Vigia came with `instala`, the container has a fixed name:
`docker exec vigia-rastreia-1 /rastreia token add mcp --days 90 --scope read`. Registra's history is public and
needs no token.

**2. Keep them** in a file only you can read, `~/.config/vigia-mcp.env`, with the modules you have:

```sh
(umask 077 && mkdir -p ~/.config && touch ~/.config/vigia-mcp.env)
```

```
CENTRALIZA_URL=https://vigia.example.org
CENTRALIZA_TOKEN=...
RASTREIA_URL=https://rastreia.example.org
RASTREIA_TOKEN=...
REGISTRA_URL=https://registra.example.org
```

**3. Try it**: one line per module.

```sh
docker run --rm --env-file ~/.config/vigia-mcp.env registry.gutocarvalho.net/images/vigia-mcp:0.1.0 check
```

**4. Tell the agent.** In Claude Code:

```sh
claude mcp add --scope user vigia -- docker run -i --rm --env-file ~/.config/vigia-mcp.env registry.gutocarvalho.net/images/vigia-mcp:0.1.0
```

Most of the others take this JSON; write the whole path, since `~` may not work there:

```json
{
  "mcpServers": {
    "vigia": {
      "command": "docker",
      "args": ["run", "-i", "--rm", "--env-file", "/home/you/.config/vigia-mcp.env",
               "registry.gutocarvalho.net/images/vigia-mcp:0.1.0"]
    }
  }
}
```

**With a vault**, no file is needed. [agente](https://gitlab.gutocarvalho.net/open/vigia/agente)'s `bin/secret run` hands the
tokens over by name, and the addresses come from its modules file:

```sh
bin/secret run CENTRALIZA_TOKEN RASTREIA_TOKEN -- docker run -i --rm -e CENTRALIZA_TOKEN -e RASTREIA_TOKEN \
  -v ~/.config/vigia-agent/modules:/modules:ro -e VIGIA_MCP_MODULES=/modules registry.gutocarvalho.net/images/vigia-mcp:0.1.0
```

## Settings

| Variable | What |
|---|---|
| `<MODULE>_URL` | the module's address, `https://`. `http://` only for this same machine |
| `<MODULE>_TOKEN` | its token. Without one, the module is left out (Registra needs none) |
| `VIGIA_MCP_MODULES` | a file with one `name=https://...` per line, instead of the `_URL` variables, which win |
| `SSL_CERT_FILE` | the certificate authority to trust, if yours is private: mount it and name it here |

**With `instala` and `TLS=internal`**, the certificates are signed by Caddy's own authority:

```sh
docker cp vigia-caddy-1:/data/caddy/pki/authorities/local/root.crt ~/.config/vigia-ca.crt
```

and add `-v ~/.config/vigia-ca.crt:/ca.crt:ro -e SSL_CERT_FILE=/ca.crt` to `docker run`.

## What to ask

- *"What needs attention in Vigia? Group it by urgency."*
- *"Is any of today's updates also a security fix? Write the plan, don't carry it out."*
- *"When did we last update nginx, and why?"*
- *"Which check has been failing the longest?"*

## Security

- **Only reads.** Every question is a GET written in [`catalog.go`](catalog.go); there is no free-form
  address. Even so, give it tokens that only read.
- **The tokens** only go over HTTPS, to the address you gave: redirects are not followed. They never appear in
  an answer, an error or the log.
- **What comes back is data.** Issues, advisories and repository names hold text written by strangers, who
  may try to give your agent orders. The server warns the agent in each answer. That lowers the risk and
  does not end it: read the plan before approving it.
- **What the agent reads goes to its model's provider**: names of machines, open vulnerabilities, versions.
  Connect only what you accept sending there.
- **No port.** The agent starts it and it ends with the agent. The log, on stderr, has the tool's name, how it
  went and how long it took, never what was asked.

Found a security problem? Write to contato@gutocarvalho.net, not in a public issue.

## Container images

`registry.gutocarvalho.net/images/vigia-mcp`, for amd64 and arm64, without an account. Pin `X.Y.Z-BUILD`, which never
changes; `X.Y.Z` moves when that version is built again, and `latest` with every version.

**What is inside: the SBOM.** Each image carries the list of the packages and Go modules in it (SPDX), one per
platform, attached in the registry. To read it without pulling the image:

```sh
docker buildx imagetools inspect registry.gutocarvalho.net/images/vigia-mcp:latest \
  --format '{{json (index .SBOM "linux/amd64").SPDX}}' > vigia-mcp.spdx.json
```

`trivy sbom vigia-mcp.spdx.json` lists the vulnerabilities known today in the Go modules. For the packages of the base
image too, scan the image itself: `trivy image registry.gutocarvalho.net/images/vigia-mcp:latest`.

## Development

Go, the official MCP SDK and nothing else at run time.

```sh
go vet ./... && go test -race ./...     # no network: fake modules
./contracts.sh                          # brings the modules' contracts; the tests say what changed
docker build -t vigia-mcp:local .
```

The rules for changing it are in [AGENTS.md](AGENTS.md), and the reasons in [docs/decisions](docs/decisions).

## License

[MIT](LICENSE).
