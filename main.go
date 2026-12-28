// vigia-mcp gives an AI agent Vigia's modules as MCP tools, over stdio. It only reads: every
// question is a GET written in catalog.go. See README.md.
package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The version is X.Y.Z-BUILD: X.Y.Z from the VERSION file, the build from CI (-X main.build=...).
//
//go:embed VERSION
var versionFile string

var build = "dev"

var version = strings.TrimSpace(versionFile) + "-" + build

const usage = `vigia-mcp            serves MCP on stdin and stdout, for an agent to start
vigia-mcp check      asks each module for its health and says which ones answer
vigia-mcp version`

func main() {
	log.SetFlags(0)
	log.SetPrefix("vigia-mcp: ")
	log.SetOutput(os.Stderr) // stdout is the protocol's
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(run(ctx, os.Args[1:], os.Getenv, os.Stdout))
}

func run(ctx context.Context, args []string, getenv func(string) string, out io.Writer) int {
	command := strings.Join(args, " ")
	switch command {
	case "version", "-version", "--version":
		fmt.Fprintln(out, version)
		return 0
	case "", "check":
	default:
		log.Print("usage:\n" + usage)
		return 2
	}
	c, err := loadConfig(getenv)
	if err != nil {
		log.Print(err)
		return 1
	}
	if command == "check" {
		return check(ctx, c, out)
	}
	log.Printf("%s, %d modules", version, len(c.connections))
	for _, m := range c.missing {
		log.Print("not connected: ", m)
	}
	if err := newServer(c, newHTTP()).Run(ctx, &mcp.StdioTransport{}); err != nil && ctx.Err() == nil {
		log.Print(err)
		return 1
	}
	return 0
}

// check is for a person: one line per module.
func check(ctx context.Context, c config, out io.Writer) int {
	bad := 0
	s := &server{config: c, http: newHTTP()}
	for _, a := range s.health(ctx) {
		var h struct{ Status, Version string }
		switch {
		case a.Error != "":
			bad = 1
			fmt.Fprintf(out, "FAIL  %-11s %s\n", a.Module, a.Error)
		case json.Unmarshal(a.Answer, &h) != nil || h.Status == "":
			bad = 1
			fmt.Fprintf(out, "FAIL  %-11s answered without its health\n", a.Module)
		default:
			mark := "ok"
			if h.Status != "ok" { // it answers, and says itself that something is wrong
				mark = "warn"
			}
			fmt.Fprintf(out, "%-5s %-11s %s, version %s\n", mark, a.Module, h.Status, h.Version)
		}
	}
	for _, m := range c.missing {
		fmt.Fprintln(out, "-    ", m)
	}
	return bad
}
