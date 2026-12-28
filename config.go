package main

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// connection is a module this server may ask.
type connection struct {
	module
	base  string // https://rastreia.example.org, without the slash at the end
	token string
}

type config struct {
	connections []connection
	missing     []string // modules without an address, or with an address and no token
}

// loadConfig reads the addresses from the modules file (one "name=https://..." per line, the same
// file open/vigia/agente uses) and from <MODULE>_URL, which wins; the tokens come only from the
// environment, as <MODULE>_TOKEN. Errors never quote a token.
func loadConfig(getenv func(string) string) (config, error) {
	file := getenv("VIGIA_MCP_MODULES")
	asked := file != ""
	if !asked {
		file = filepath.Join(getenv("HOME"), ".config", "vigia-agent", "modules")
	}
	addresses, err := readModules(file)
	if err != nil && (asked || !errors.Is(err, fs.ErrNotExist)) {
		return config{}, fmt.Errorf("the modules file: %w", err)
	}
	var c config
	for _, m := range catalog {
		upper := strings.ToUpper(m.name)
		base := addresses[m.name]
		if v := getenv(upper + "_URL"); v != "" {
			base = v
		}
		if base == "" {
			c.missing = append(c.missing, m.name+": no address")
			continue
		}
		if err := checkAddress(base); err != nil {
			return config{}, fmt.Errorf("%s: %w", m.name, err)
		}
		k := connection{module: m, base: strings.TrimRight(base, "/")}
		if !m.public {
			k.token = strings.TrimSpace(getenv(upper + "_TOKEN"))
			if k.token == "" {
				c.missing = append(c.missing, m.name+": no "+upper+"_TOKEN")
				continue
			}
			if strings.ContainsFunc(k.token, func(r rune) bool { return r <= ' ' || r > '~' }) {
				return config{}, fmt.Errorf("%s_TOKEN is not a token", upper)
			}
		}
		c.connections = append(c.connections, k)
	}
	if len(c.connections) == 0 {
		return config{}, fmt.Errorf("no module to ask (%s)", strings.Join(c.missing, "; "))
	}
	return c, nil
}

func readModules(path string) (map[string]string, error) {
	f, err := os.Open(path) // #nosec G304 -- the path is the person's own setting
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := map[string]string{}
	for s := bufio.NewScanner(f); s.Scan(); {
		line := strings.TrimSpace(s.Text())
		if name, address, ok := strings.Cut(line, "="); ok && !strings.HasPrefix(line, "#") {
			out[strings.TrimSpace(name)] = strings.TrimSpace(address)
		}
	}
	return out, nil
}

// checkAddress keeps the token on https, or inside this machine.
func checkAddress(s string) error {
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("the address must be like https://name")
	}
	switch h := u.Hostname(); {
	case u.Scheme == "https":
		return nil
	case u.Scheme == "http" && (h == "localhost" || h == "127.0.0.1" || h == "::1"):
		return nil
	}
	return errors.New("the token only goes over https")
}
