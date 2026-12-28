package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	maxRead   = 4 << 20 // of a module's answer
	maxAnswer = 60_000  // bytes given to the agent; more is cut
	perPage   = 20      // when the agent does not say
)

// newHTTP has no cookies and follows no redirect: an API answers, and a sign-in page is an error.
func newHTTP() *http.Client {
	return &http.Client{
		Timeout:       20 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// address builds the path and the query of a question from the agent's arguments. Every argument
// must be one the question takes, with a value it allows.
func (q question) address(args map[string]any) (string, error) {
	path, query := q.path, url.Values{}
	for name := range args {
		if !slices.ContainsFunc(q.params, func(p param) bool { return p.name == name }) {
			return "", fmt.Errorf("%q takes %s, not %q", q.what, q.takes(), name)
		}
	}
	for _, p := range q.params {
		v, given := args[p.name]
		if !given || v == nil || v == "" {
			if p.path {
				return "", fmt.Errorf("%q needs %q: %s", q.what, p.name, p.desc)
			}
			if p.name == "limit" {
				query.Set("limit", strconv.Itoa(perPage))
			}
			continue
		}
		s, err := p.value(v)
		if err != nil {
			return "", err
		}
		switch {
		case p.path:
			path = strings.Replace(path, "{"+p.name+"}", url.PathEscape(s), 1)
		case s != "":
			name := p.name
			if p.query != "" {
				name = p.query
			}
			query.Set(name, s)
		}
	}
	if len(query) > 0 {
		path += "?" + query.Encode()
	}
	return "/api/v1" + path, nil
}

func (q question) takes() string {
	if len(q.params) == 0 {
		return "no argument"
	}
	names := make([]string, len(q.params))
	for i, p := range q.params {
		names[i] = p.name
	}
	return strings.Join(names, ", ")
}

func (p param) value(v any) (string, error) {
	switch p.kind {
	case "flag":
		b, ok := v.(bool)
		if !ok {
			return "", fmt.Errorf("%q is true or false", p.name)
		}
		if !b {
			return "", nil
		}
		if p.on != "" {
			return p.on, nil
		}
		return "1", nil
	case "integer":
		n, ok := v.(float64)
		lo, hi := 0.0, 1_000_000.0
		switch p.name {
		case "limit":
			lo, hi = 1, 200
		case "days":
			lo, hi = 1, 365
		}
		if !ok || n != float64(int(n)) || n < lo || n > hi {
			return "", fmt.Errorf("%q is a whole number from %.0f to %.0f", p.name, lo, hi)
		}
		return strconv.Itoa(int(n)), nil
	}
	s, ok := v.(string)
	if !ok || len(s) > 200 || strings.ContainsFunc(s, func(r rune) bool { return r < ' ' || r == 0x7f }) {
		return "", fmt.Errorf("%q is a text of up to 200 characters", p.name)
	}
	if p.enum != nil && !slices.Contains(p.enum, s) {
		return "", fmt.Errorf("%q is one of: %s", p.name, strings.Join(p.enum, ", "))
	}
	if p.path && (s == "." || s == "..") {
		return "", fmt.Errorf("%q is not a name", p.name)
	}
	return s, nil
}

// ask asks a module one question. The errors are ours: they never carry the token or what the
// module answered.
func (k connection) ask(ctx context.Context, c *http.Client, q question, args map[string]any, max int) (json.RawMessage, error) {
	address, err := q.address(args)
	if err != nil {
		return nil, err
	}
	body, err := k.get(ctx, c, address)
	if err != nil {
		return nil, err
	}
	return cut(body, q, args, max)
}

func (k connection) get(ctx context.Context, c *http.Client, address string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, k.base+address, nil)
	if err != nil {
		return nil, errors.New("the address is not valid")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "vigia-mcp/"+version)
	if k.token != "" {
		req.Header.Set("Authorization", "Bearer "+k.token)
	}
	res, err := c.Do(req)
	if err != nil {
		var u *url.Error
		if errors.As(err, &u) && u.Timeout() {
			return nil, fmt.Errorf("%s did not answer in time", k.name)
		}
		return nil, fmt.Errorf("could not reach %s: is the address right, and does this machine trust its certificate?", k.name)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, maxRead+1))
	switch {
	case err != nil:
		return nil, fmt.Errorf("%s stopped in the middle of the answer", k.name)
	case len(body) > maxRead:
		return nil, fmt.Errorf("%s answered too much: ask for less", k.name)
	}
	// an unhealthy module says so with 503 and the same JSON
	sick := res.StatusCode == http.StatusServiceUnavailable && strings.HasPrefix(address, "/api/v1/health")
	if res.StatusCode != http.StatusOK && !sick {
		return nil, fmt.Errorf("%s: %s", k.name, meaning(res.StatusCode, k.name))
	}
	var out bytes.Buffer
	if json.Compact(&out, body) != nil {
		return nil, fmt.Errorf("%s answered something that is not its API: is the address right?", k.name)
	}
	return out.Bytes(), nil
}

func meaning(status int, module string) string {
	switch {
	case status == http.StatusUnauthorized:
		return "the token was refused: it may have expired or been revoked. A person makes another on the server"
	case status == http.StatusForbidden:
		return "the token may not read this: it lacks the scope or the organization"
	case status == http.StatusNotFound:
		return "not found"
	case status == http.StatusBadRequest || status == http.StatusUnprocessableEntity:
		return "it did not accept one of the values"
	case status == http.StatusTooManyRequests:
		return "too many questions: wait a minute"
	case status >= 300 && status < 400:
		return "it sent us to another address, which is not followed: is the address right?"
	}
	return fmt.Sprintf("it answered with error %d", status)
}

// cut shortens the list of an answer that is too long, and says how to get the rest.
func cut(body []byte, q question, args map[string]any, max int) (json.RawMessage, error) {
	if len(body) <= max {
		return body, nil
	}
	tooLong := errors.New("the answer is too long: ask for less, with a filter")
	var all map[string]json.RawMessage
	var items []json.RawMessage
	if q.list == "" || json.Unmarshal(body, &all) != nil || json.Unmarshal(all[q.list], &items) != nil {
		return nil, tooLong
	}
	size, n := len(body)-len(all[q.list])+300, 0 // 300: the note
	for ; n < len(items) && size+len(items[n])+1 <= max; n++ {
		size += len(items[n]) + 1
	}
	if n == 0 {
		return nil, tooLong
	}
	note := fmt.Sprintf("only the first %d of the %d brought are here", n, len(items))
	if slices.ContainsFunc(q.params, func(p param) bool { return p.name == "offset" }) {
		from, _ := args["offset"].(float64)
		note += fmt.Sprintf("; for the next ones ask with offset=%d", int(from)+n)
	} else {
		note += "; use a filter, or look at the panel, for the others"
	}
	all[q.list] = encode(items[:n])
	all["cut"] = encode(note)
	return encode(all), nil
}

// encode is json.Marshal without turning < and & into escapes.
func encode(v any) json.RawMessage {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		return json.RawMessage(`null`)
	}
	return bytes.TrimSpace(b.Bytes())
}
