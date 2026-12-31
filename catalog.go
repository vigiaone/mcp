package main

// The catalog: every question the server can ask, and nothing else. Each one is a GET of a module's
// API, with the path and the query names written here; there is no free-form path. catalog_test.go
// compares it with the modules' OpenAPI contracts (testdata/contracts).

type param struct {
	name  string   // what the agent sends
	query string   // the query name, when it is another one
	kind  string   // "string", "integer" or "flag" (a boolean: true sends `on`, false sends nothing)
	on    string   // what a flag sends; "1" when empty
	enum  []string // the values a string may have
	path  bool     // it goes in the path, and is required
	desc  string
}

type question struct {
	what   string
	path   string // under /api/v1
	desc   string
	list   string // the array of the answer, which may be cut when the answer is too long
	params []param
}

type module struct {
	name      string
	about     string
	public    bool // no token is needed, so none is sent
	questions []question
	attention []ask // what vigia_attention asks of it
}

// ask is a question with its arguments already chosen.
type ask struct {
	what string
	args map[string]any
	desc string
}

func text(name, desc string) param { return param{name: name, kind: "string", desc: desc} }
func one(name, desc string, values ...string) param {
	return param{name: name, kind: "string", enum: values, desc: desc}
}
func flag(name, desc string) param { return param{name: name, kind: "flag", desc: desc} }
func in(name, desc string) param   { return param{name: name, kind: "string", path: true, desc: desc} }

var (
	limit  = param{name: "limit", kind: "integer", desc: "how many to bring, from 1 to 200 (20 when left out)"}
	offset = param{name: "offset", kind: "integer", desc: "how many to skip, to read the next page"}
	days   = param{name: "days", kind: "integer", desc: "how many days back, up to 365 (30 when left out)"}
)

func paged(p ...param) []param { return append(p, limit, offset) }

var catalog = []module{
	{
		name:  "centraliza",
		about: "The central panel: the last thing each module reported, per organization. Start here for the overall state; for details ask the module itself.",
		questions: func() []question {
			org := in("org", "the organization's slug, as `orgs` lists it")
			return []question{
				{what: "orgs", path: "/orgs", list: "items", desc: "the organizations the token may read", params: paged()},
				{what: "org", path: "/orgs/{org}", desc: "one organization: its modules, when each last reported, and the numbers", params: []param{org}},
				{what: "monitora", path: "/orgs/{org}/monitora", desc: "the last state of the checks", params: []param{org}},
				{what: "rastreia", path: "/orgs/{org}/rastreia", list: "findings", desc: "the vulnerabilities found in what the organization runs", params: paged(org,
					text("q", "text in the id, the products or the summary"), flag("kev", "only what CISA lists as exploited"), flag("open", "only what has no fix, or only a partial one"))},
				{what: "atualiza", path: "/orgs/{org}/atualiza", desc: "the last round: images behind upstream", params: []param{org}},
				{what: "registra", path: "/orgs/{org}/registra", list: "rounds", desc: "the published update rounds", params: paged(org,
					param{name: "security", query: "filter", kind: "flag", on: "sec", desc: "only rounds with a security fix"})},
				{what: "fareja", path: "/orgs/{org}/fareja", desc: "the last round over each forge (counts only)", params: []param{org}},
				{what: "inspeciona", path: "/orgs/{org}/inspeciona", desc: "the last collection of each cluster (counts only)", params: []param{org}},
				{what: "valida", path: "/orgs/{org}/valida", desc: "the scans of each target (counts only)", params: []param{org}},
				{what: "atende", path: "/orgs/{org}/atende", desc: "the last round over the mirrors (counts only)", params: []param{org}},
			}
		}(),
	},
	{
		name:  "monitora",
		about: "Is everything up? Checks of machines and services: disk, memory, certificates, containers, backups and what was declared.",
		questions: []question{
			{what: "problems", path: "/problems", list: "problems", desc: "what is not OK now"},
			{what: "hosts", path: "/hosts", list: "hosts", desc: "the machines, each with its worst state"},
			{what: "states", path: "/states", list: "states", desc: "every check of every machine, with its state", params: paged(
				text("host", "one machine, by its exact label"), text("check", "one check, by its exact name"), one("state", "one state", "OK", "PENDING", "ALERTING"))},
			{what: "checks", path: "/checks", list: "checks", desc: "the checks there are"},
			{what: "acks", path: "/acks", list: "acks", desc: "the problems someone has acknowledged"},
			{what: "config", path: "/config", desc: "where the configuration comes from"},
		},
		attention: []ask{{what: "problems", desc: "what is not OK now"}},
	},
	{
		name:  "rastreia",
		about: "What is vulnerable? Critical CVEs and advisories in the products being watched.",
		questions: []question{
			{what: "findings", path: "/findings", list: "findings", desc: "the critical findings, newest first", params: paged(days,
				text("product", "one product, by its name in `products`"), text("q", "text in the id, the product or the summary"),
				flag("kev", "only what CISA lists as exploited"), flag("open", "only what has no fixed version yet"))},
			{what: "cve", path: "/cve/{id}", desc: "one CVE or GitHub advisory", params: []param{in("id", "CVE-YYYY-NNNN or GHSA-xxxx-xxxx-xxxx")}},
			{what: "pending", path: "/pending", list: "pending", desc: "the CVEs NVD has not analysed yet: they may be serious or not", params: paged(
				text("product", "one product, by its name in `products`"), text("q", "text in the id, the product or the summary"))},
			{what: "products", path: "/products", list: "products", desc: "the products being watched", params: []param{days}},
			{what: "product", path: "/products/{name}", desc: "how one product is searched", params: []param{in("name", "the product's name")}},
			{what: "runs", path: "/runs", list: "runs", desc: "the latest checks and the schedule", params: []param{limit}},
			{what: "config", path: "/config", desc: "the configuration file as last read"},
		},
		attention: []ask{{what: "findings", desc: "the critical findings of the last 30 days"}},
	},
	{
		name:  "atualiza",
		about: "What can be updated? Each image and program in use against the newest version upstream.",
		questions: []question{
			{what: "updates", path: "/updates", list: "updates", desc: "what can be updated, by project, as the report shows"},
			{what: "items", path: "/items", list: "items", desc: "every image, one per place it runs", params: paged(
				flag("actionable", "only what asks for something to be done"), flag("new", "only what appeared since the last daily report"),
				one("status", "one status", "OK", "BEHIND", "LATEST-ONLY", "FLOATING", "LATEST", "DIGEST", "CUSTOM", "CUSTOM-BEHIND", "LOCAL", "?"),
				one("level", "the size of the step", "patch", "minor", "major", "pin"),
				one("source", "where it was found: k8s (Git), kube (a cluster), ssh (a machine), watch (the file) or web (the page)", "k8s", "ssh", "watch", "web", "kube"),
				text("where", "part of the place: app, machine or both"), text("image", "part of the image's name"))},
			{what: "monitors", path: "/monitors", list: "monitors", desc: "the projects and rules added on the page"},
			{what: "monitor", path: "/monitors/{id}", desc: "one of them", params: []param{in("id", "its id in `monitors`")}},
			{what: "runs", path: "/runs", list: "runs", desc: "the latest rounds", params: []param{limit}},
			{what: "config", path: "/config", desc: "the configuration file as last read"},
		},
		attention: []ask{{what: "items", args: map[string]any{"actionable": true}, desc: "the images that ask for something to be done"}},
	},
	{
		name:   "registra",
		about:  "What was updated? The published history: old version, new version and why.",
		public: true,
		questions: []question{
			{what: "rounds", path: "/rounds", list: "rounds", desc: "the published rounds, newest first", params: paged(
				param{name: "security", query: "filter", kind: "flag", on: "sec", desc: "only security fixes"})},
			{what: "round", path: "/rounds/{id}", desc: "one round", params: []param{in("id", "YYYY-MM-DD-NN")}},
			{what: "apps", path: "/apps", list: "apps", desc: "every app with its latest version"},
			{what: "app", path: "/apps/{app}", list: "versions", desc: "every version one app has had", params: []param{in("app", "the app's slug, as `apps` lists it")}},
			{what: "search", path: "/search", list: "results", desc: "search what was published", params: paged(
				text("q", "up to 6 words"), text("app", "the app's slug"),
				param{name: "security", kind: "flag", on: "true", desc: "only security fixes"},
				text("from", "from this day on, YYYY-MM-DD"), text("to", "up to this day, YYYY-MM-DD"))},
			{what: "config", path: "/config", desc: "the settings in force"},
		},
	},
	{
		name:  "fareja",
		about: "Is anyone abusing the forge? What looks wrong in the repositories, accounts and runners of a GitLab or Forgejo.",
		questions: func() []question {
			forge := text("forge", "one forge, by its name in `summary`")
			return []question{
				{what: "summary", path: "/summary", desc: "each forge, its last round and what is open"},
				{what: "findings", path: "/findings", list: "findings", desc: "the findings, newest first (the open ones when `state` is left out)", params: paged(forge,
					one("state", "one state", "open", "ignored", "excepted", "gone", "all"),
					one("kind", "one kind: PE and BIN (programs), PAT (a pattern in the code), WF (workflow), SCHED (schedule), REL (release), PKG (package), PAGES (site), HEAVY (runner use)", "PE", "BIN", "PAT", "WF", "SCHED", "REL", "PKG", "PAGES", "HEAVY"),
					param{name: "new", kind: "flag", on: "true", desc: "only what is new"})},
				{what: "rounds", path: "/rounds", list: "rounds", desc: "the rounds, newest first", params: paged(forge)},
				{what: "accounts", path: "/accounts", list: "accounts", desc: "the forges' accounts", params: paged(forge)},
				{what: "repos", path: "/repos", list: "repos", desc: "the new repositories, or the ones not read in full", params: paged(forge, one("list", "which ones (new when left out)", "new", "unread"))},
				{what: "runner", path: "/runner", list: "usage", desc: "who uses the shared runner, heaviest first", params: paged(forge)},
				{what: "exceptions", path: "/exceptions", list: "exceptions", desc: "what was marked as expected", params: paged(forge)},
			}
		}(),
		attention: []ask{{what: "findings", desc: "the open findings"}},
	},
	{
		name:  "inspeciona",
		about: "Is the Kubernetes cluster safe? Vulnerable images, exposed secrets, risky settings and permissions, and compliance.",
		questions: func() []question {
			cluster := text("cluster", "one cluster, by its name in `summary`")
			return []question{
				{what: "summary", path: "/summary", desc: "each cluster as of its last collection, and what changed"},
				{what: "groups", path: "/groups", list: "groups", desc: "what to solve, worst first: one group per image or rule; start here", params: paged(cluster,
					one("kind", "one kind", "VULN", "SECRET", "CONFIG", "RBAC", "NODE", "COMPL"),
					one("list", "what to solve, or the same vulnerabilities by the system that images share (never add the two)", "solve", "systems"))},
				{what: "problems", path: "/problems", list: "problems", desc: "the open findings by CVE or rule, whatever the number of packages and images", params: paged(cluster,
					one("kind", "one kind", "VULN", "SECRET", "CONFIG", "RBAC", "NODE", "COMPL"),
					one("severity", "one severity", "critical", "high", "medium", "low", "unknown"),
					text("resource", "exactly this image or resource (a group's `name`)"), text("ident", "exactly this CVE, check, rule or control"),
					text("system", "the packages of the images on this system, such as `debian 13`"), flag("fixable", "only what a newer version fixes"))},
				{what: "findings", path: "/findings", list: "findings", desc: "the findings, worst first (the open ones when `state` is left out)", params: paged(cluster,
					one("state", "one state", "open", "ignored", "excepted", "gone", "all"),
					one("kind", "one kind", "VULN", "SECRET", "CONFIG", "RBAC", "NODE", "COMPL"),
					one("severity", "one severity", "critical", "high", "medium", "low", "unknown"),
					text("q", "part of the image or resource, the CVE or check, or the package"),
					flag("fixable", "only what a newer version fixes"), flag("new", "only what appeared after the first collection"))},
				{what: "images", path: "/images", list: "images", desc: "the images in use, with their vulnerabilities counted", params: paged(cluster, one("list", "all, or only our own images whose system packages have a fix", "all", "rebuild"))},
				{what: "benchmarks", path: "/benchmarks", list: "benchmarks", desc: "the compliance reports and each node's CIS run", params: paged(cluster)},
				{what: "collections", path: "/collections", list: "collections", desc: "the collections, newest first", params: paged(cluster)},
				{what: "exceptions", path: "/exceptions", list: "exceptions", desc: "what was marked as expected", params: paged()},
			}
		}(),
		attention: []ask{{what: "findings", desc: "the open findings, worst first"}},
	},
	{
		name:  "valida",
		about: "What would a stranger find? The results of testing one's own web addresses.",
		questions: func() []question {
			target := text("target", "one target, by its name in `targets`")
			return []question{
				{what: "summary", path: "/summary", desc: "the numbers"},
				{what: "targets", path: "/targets", list: "targets", desc: "the targets, their last test and what is open", params: paged()},
				{what: "findings", path: "/findings", list: "findings", desc: "the findings, worst first (the open ones when `state` is left out)", params: paged(target,
					one("state", "one state", "open", "accepted", "gone", "all"), one("severity", "one severity", "critical", "high", "medium", "low"))},
				{what: "rounds", path: "/rounds", list: "rounds", desc: "the tests, newest first", params: paged(target)},
			}
		}(),
		attention: []ask{{what: "findings", desc: "the open findings, worst first"}},
	},
	{
		name:  "atende",
		about: "Is anyone waiting for an answer? Issues, pull requests and security alerts on the mirrors of the repositories.",
		questions: []question{
			{what: "repos", path: "/repos", list: "repos", desc: "the repositories, those with something open first"},
			{what: "items", path: "/items", list: "items", desc: "the issues, pull requests and alerts, open first", params: paged(
				text("repo", "one repository, by its name in `repos`"), text("source", "one forge, by its name in the configuration"),
				one("kind", "one kind", "issue", "pr", "alert"), one("state", "one state", "open", "closed"))},
			{what: "rounds", path: "/rounds", list: "rounds", desc: "the rounds over the mirrors, newest first", params: paged()},
		},
		attention: []ask{{what: "items", args: map[string]any{"state": "open"}, desc: "who is waiting for an answer"}},
	},
}

func (m module) question(what string) (question, bool) {
	for _, q := range m.questions {
		if q.what == what {
			return q, true
		}
	}
	return question{}, false
}
