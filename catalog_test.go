package main

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

type obj = map[string]any

func contract(t *testing.T, name string) obj {
	t.Helper()
	b, err := os.ReadFile("testdata/contracts/" + name + ".yaml")
	if err != nil {
		t.Fatal(err)
	}
	var d obj
	if err := yaml.Unmarshal(b, &d); err != nil {
		t.Fatal(err)
	}
	return d
}

func resolve(d obj, v any) obj {
	o, _ := v.(obj)
	for o != nil && o["$ref"] != nil {
		var at any = d
		for _, k := range strings.Split(strings.TrimPrefix(o["$ref"].(string), "#/"), "/") {
			at = at.(obj)[k]
		}
		o, _ = at.(obj)
	}
	return o
}

// property looks for a property in a schema, also inside allOf.
func property(d obj, schema obj, name string) obj {
	if ps, ok := schema["properties"].(obj); ok && ps[name] != nil {
		return resolve(d, ps[name])
	}
	for _, k := range []string{"allOf", "oneOf"} {
		all, _ := schema[k].([]any)
		for _, s := range all {
			if p := property(d, resolve(d, s), name); p != nil {
				return p
			}
		}
	}
	return nil
}

// What the server leaves out on purpose. A new GET in a contract fails the test until it is in the
// catalog or here.
var left = map[string][]string{
	"*":        {"/health", "/openapi.json"}, // vigia_status asks for the health
	"registra": {"/drafts", "/drafts/{id}"},  // they need a token that writes
}

func TestCatalogMatchesTheContracts(t *testing.T) {
	for _, m := range catalog {
		d := contract(t, m.name)
		paths := d["paths"].(obj)
		asked := map[string]bool{}
		for _, q := range m.questions {
			at := m.name + " " + q.what
			asked[q.path] = true
			item, _ := paths["/api/v1"+q.path].(obj)
			get := resolve(d, item["get"])
			if get == nil {
				t.Errorf("%s: no GET %s in the contract", at, q.path)
				continue
			}
			theirs := map[string]obj{}
			for _, k := range []any{item["parameters"], get["parameters"]} {
				l, _ := k.([]any)
				for _, p := range l {
					r := resolve(d, p)
					theirs[r["name"].(string)] = r
				}
			}
			for _, p := range q.params {
				name := p.name
				if p.query != "" {
					name = p.query
				}
				r := theirs[name]
				if r == nil {
					t.Errorf("%s: the contract has no %q", at, name)
					continue
				}
				if (r["in"] == "path") != p.path {
					t.Errorf("%s: %q is in %v", at, name, r["in"])
				}
				schema := resolve(d, r["schema"])
				var values []string
				l, _ := schema["enum"].([]any)
				for _, v := range l {
					values = append(values, v.(string))
				}
				sends := p.enum
				if p.kind == "flag" {
					sends = []string{"1"}
					if p.on != "" {
						sends = []string{p.on}
					}
				}
				if schema["type"] == "boolean" {
					values = []string{"true", "false"}
				}
				for _, v := range sends {
					if !slices.Contains(values, v) {
						t.Errorf("%s: %q does not take %q", at, name, v)
					}
				}
				if p.kind == "string" && p.enum == nil && values != nil {
					t.Errorf("%s: %q takes only %v", at, name, values)
				}
				if (p.kind == "integer") != (schema["type"] == "integer") {
					t.Errorf("%s: %q is %v", at, name, schema["type"])
				}
				delete(theirs, name)
			}
			for name, r := range theirs {
				if r["required"] == true {
					t.Errorf("%s: %q is required and missing", at, name)
				}
			}
			if q.list != "" {
				ok := resolve(d, resolve(d, get["responses"])["200"])
				content, _ := ok["content"].(obj)
				js, _ := content["application/json"].(obj)
				if p := property(d, resolve(d, js["schema"]), q.list); p["type"] != "array" {
					t.Errorf("%s: the answer has no list %q", at, q.list)
				}
			}
		}
		for p, item := range paths {
			p = strings.TrimPrefix(p, "/api/v1")
			if item.(obj)["get"] != nil && !asked[p] && !slices.Contains(left["*"], p) && !slices.Contains(left[m.name], p) {
				t.Errorf("%s: GET %s is in the contract and not in the catalog", m.name, p)
			}
		}
		for _, a := range m.attention {
			q, ok := m.question(a.what)
			if !ok {
				t.Errorf("%s: attention asks %q", m.name, a.what)
			} else if _, err := q.address(a.args); err != nil {
				t.Errorf("%s: attention: %v", m.name, err)
			}
		}
	}
}

// Two questions of a module may share an argument's name only with the same type.
func TestArgumentsKeepOneType(t *testing.T) {
	for _, m := range catalog {
		kinds := map[string]string{}
		for _, q := range m.questions {
			for _, p := range q.params {
				if k, seen := kinds[p.name]; seen && k != p.kind {
					t.Errorf("%s: %q is %s and %s", m.name, p.name, k, p.kind)
				}
				kinds[p.name] = p.kind
				if p.name == "what" {
					t.Errorf("%s: an argument is called what", m.name)
				}
			}
		}
	}
}

// The catalog is for anyone who installs Vigia: no name of ours.
func TestNeutral(t *testing.T) {
	b, _ := os.ReadFile("catalog.go")
	if s := regexp.MustCompile(`(?i)bolha|gcn|guto`).Find(b); s != nil {
		t.Errorf("catalog.go says %q", s)
	}
}
