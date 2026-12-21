package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const usageText = `Fistbump command line. Talks to the running desktop app; it never opens the database.

Usage:
  fistbump status
  fistbump search "<keywords>" [--location L] [--remote] [--source S] [--limit N] [--hide-saved]
  fistbump save <url> [--company C --title T] [--location L] [--work-mode M]
  fistbump save [<url>] --stdin
  fistbump jobs list [--stage STAGE] [--query Q] [--limit N]
  fistbump export [--kind jobs|applications|all] [--out PATH] [--force]

Flags for every command:
  --format json|table|csv   output format (default json)
  --data-dir PATH           Fistbump data folder (default: the app's own)
  --password-stdin          read the app password from the first line of standard input
                            (only used when the app lock is on and the app is locked)

Environment:
  FISTBUMP_AGENT_TOKEN      token of a connection made in Settings → Connected agents
  FISTBUMP_USER_DATA        data folder, as for the app
  FISTBUMP_APP_PASSWORD     app password for scripts (less safe than the prompt)

When the app lock is on and the app is locked, the CLI asks for the app password on the
terminal with echo off. It is never accepted as an argument.

Exit codes: 0 ok, 1 error, 2 usage, 3 app not running, 4 authentication failed.
`

// run executes one command line and returns the process exit code. Output goes to stdout; every
// message for a person goes to stderr, so stdout stays clean for a pipe.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer, getenv func(string) string) int {
	err := dispatch(context.Background(), args, stdin, stdout, stderr, getenv)
	if err == nil {
		return exitOK
	}
	var ce *cliError
	if errors.As(err, &ce) {
		fmt.Fprintln(stderr, "fistbump:", ce.msg)
		if ce.code == exitUsage {
			fmt.Fprintln(stderr, "Run `fistbump help` for usage.")
		}
		return ce.code
	}
	fmt.Fprintln(stderr, "fistbump:", err)
	return exitError
}

type env struct {
	ctx     context.Context
	stdin   io.Reader
	stdout  io.Writer
	stderr  io.Writer
	getenv  func(string) string
	format  string
	dataDir string

	passwordStdin bool
	cl            *client
}

func (e *env) client() (*client, error) {
	token, err := tokenFrom(e.getenv)
	if err != nil {
		return nil, usageErr("Set %s to a token from Settings → Connected agents. The CLI never accepts a token as an argument", tokenEnv)
	}
	if e.cl == nil {
		e.cl = newClient(e.dataDir, token)
		e.cl.unlock = func(ctx context.Context) (string, error) { return e.unlockApp(ctx, e.cl) }
	}
	return e.cl, nil
}

// finish ends the unlock session, if the run opened one, so no token outlives the command.
func (e *env) finish() {
	if e.cl != nil && e.cl.session != "" {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(e.ctx), 2*time.Second)
		defer cancel()
		_, _ = e.cl.send(ctx, http.MethodPost, "lock/lock", nil, nil)
		e.cl.session = ""
	}
}

func dispatch(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, getenv func(string) string) error {
	if len(args) == 0 {
		fmt.Fprint(stderr, usageText)
		return usageErr("a command is required")
	}
	e := &env{ctx: ctx, stdin: stdin, stdout: stdout, stderr: stderr, getenv: getenv}
	defer e.finish()
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usageText)
		return nil
	case "version", "--version":
		fmt.Fprintln(stdout, "fistbump", version)
		return nil
	case "status":
		return e.status(rest)
	case "search":
		return e.search(rest)
	case "save":
		return e.save(rest)
	case "jobs":
		return e.jobs(rest)
	case "export":
		return e.export(rest)
	}
	return usageErr("unknown command %q", cmd)
}

// flags builds a flag set with the options every command shares.
func (e *env) flags(name string) (*flag.FlagSet, *string, *string) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	format := fs.String("format", "json", "")
	dir := fs.String("data-dir", "", "")
	fs.BoolVar(&e.passwordStdin, "password-stdin", false, "")
	return fs, format, dir
}

// parse reads flags that may come before or after the positional arguments.
func (e *env) parse(fs *flag.FlagSet, args []string, format, dir *string) ([]string, error) {
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil, usageErr("see `fistbump help`")
			}
			return nil, usageErr("%v", err)
		}
		args = fs.Args()
		if len(args) == 0 {
			break
		}
		positional = append(positional, args[0])
		args = args[1:]
	}
	if !formats[*format] {
		return nil, usageErr("--format must be json, table or csv")
	}
	e.format = *format
	e.dataDir = *dir
	if e.dataDir == "" {
		e.dataDir = defaultDataDir(e.getenv)
	}
	return positional, nil
}

func (e *env) status(args []string) error {
	fs, format, dir := e.flags("status")
	pos, err := e.parse(fs, args, format, dir)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return usageErr("status takes no arguments")
	}
	c, err := e.client()
	if err != nil {
		return err
	}
	var conn map[string]any
	if err := c.getJSON(e.ctx, "status", nil, &conn); err != nil {
		return err
	}
	out := map[string]any{"app": "running", "cli_version": version, "connection": conn}
	row := map[string]any{"app": "running", "connection": conn["name"], "mode": conn["mode"], "permissions": conn["scopes"]}
	return emit(e.stdout, e.format, out, []string{"app", "connection", "mode", "permissions"}, []map[string]any{row})
}

func (e *env) search(args []string) error {
	fs, format, dir := e.flags("search")
	location := fs.String("location", "", "")
	remote := fs.Bool("remote", false, "")
	source := fs.String("source", "", "")
	limit := fs.Int("limit", 10, "")
	hideSaved := fs.Bool("hide-saved", false, "")
	pos, err := e.parse(fs, args, format, dir)
	if err != nil {
		return err
	}
	keywords := strings.Fields(strings.Join(pos, " "))
	if len(keywords) == 0 && strings.TrimSpace(*location) == "" && strings.TrimSpace(*source) == "" {
		return usageErr(`search needs keywords, for example: fistbump search "go engineer"`)
	}
	if *limit < 1 || *limit > 20 {
		return usageErr("--limit must be between 1 and 20")
	}
	c, err := e.client()
	if err != nil {
		return err
	}
	body := map[string]any{"keywords": keywords, "limit": *limit}
	if *location != "" {
		body["location"] = *location
	}
	if *source != "" {
		body["source"] = *source
	}
	if *remote {
		body["work_mode"] = "Remote"
	}
	var page map[string]any
	if err := c.postJSON(e.ctx, "search", body, &page); err != nil {
		return err
	}
	rows := rowsOf(page["postings"])
	if *hideSaved {
		saved, err := e.savedURLs(c)
		if err != nil {
			return err
		}
		kept := rows[:0:0]
		for _, row := range rows {
			if !saved[normalizeURL(cell(row["listing_url"]))] {
				kept = append(kept, row)
			}
		}
		page["hidden_saved"] = len(rows) - len(kept)
		rows = kept
		list := make([]any, len(kept))
		for i, row := range kept {
			list[i] = row
		}
		page["postings"] = list
	}
	return emit(e.stdout, e.format, page,
		[]string{"company_name", "position_title", "location", "work_mode", "source", "listing_url"}, rows)
}

// savedURLs collects the listing URLs of every saved job, so --hide-saved can drop them.
func (e *env) savedURLs(c *client) (map[string]bool, error) {
	jobs, err := e.allPages(c, "jobs", nil)
	if err != nil {
		return nil, err
	}
	saved := map[string]bool{}
	for _, job := range jobs {
		if u := normalizeURL(cell(job["listing_url"])); u != "" {
			saved[u] = true
		}
	}
	return saved, nil
}

// normalizeURL makes two spellings of one posting link compare equal: no scheme case, query,
// fragment or trailing slash.
func normalizeURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return ""
	}
	return strings.ToLower(u.Host) + strings.TrimRight(u.Path, "/")
}

const pageSize = 200

// allPages reads a paged list endpoint (limit/offset) to its end, archived records included.
func (e *env) allPages(c *client, path string, extra url.Values) ([]map[string]any, error) {
	var all []map[string]any
	for offset := 0; ; offset += pageSize {
		q := url.Values{"archived": {"include"}, "limit": {strconv.Itoa(pageSize)}, "offset": {strconv.Itoa(offset)}}
		for k, v := range extra {
			q[k] = v
		}
		var page any
		raw, err := c.do(e.ctx, "GET", path, q, nil)
		if err != nil {
			return nil, err
		}
		if err := decode(raw, &page); err != nil {
			return nil, err
		}
		rows := rowsOf(page)
		all = append(all, rows...)
		if len(rows) < pageSize {
			return all, nil
		}
		if offset > 1_000_000 {
			return nil, failErr("Too many records to export")
		}
	}
}

func (e *env) save(args []string) error {
	fs, format, dir := e.flags("save")
	stdinFlag := fs.Bool("stdin", false, "")
	company := fs.String("company", "", "")
	title := fs.String("title", "", "")
	location := fs.String("location", "", "")
	workMode := fs.String("work-mode", "", "")
	pos, err := e.parse(fs, args, format, dir)
	if err != nil {
		return err
	}
	if len(pos) > 1 {
		return usageErr("save takes one posting URL")
	}
	if *stdinFlag && e.passwordStdin {
		return usageErr("--stdin and --password-stdin both read standard input; use FISTBUMP_APP_PASSWORD or the terminal prompt for the password")
	}
	link := ""
	if len(pos) == 1 {
		link = strings.TrimSpace(pos[0])
		u, err := url.Parse(link)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return usageErr("%q is not an http or https posting URL", link)
		}
	}
	if link == "" && !*stdinFlag {
		return usageErr("save needs a posting URL, or --stdin with the posting text")
	}
	body := map[string]any{}
	if link != "" {
		body["listing_url"] = link
	}
	for key, v := range map[string]string{"company_name": *company, "position_title": *title, "location": *location, "work_mode": *workMode} {
		if v != "" {
			body[key] = v
		}
	}
	if *stdinFlag {
		raw, err := io.ReadAll(io.LimitReader(e.stdin, 2<<20))
		if err != nil {
			return failErr("Reading standard input failed: %v", err)
		}
		if strings.TrimSpace(string(raw)) == "" {
			return usageErr("--stdin received no text")
		}
		body["source"], body["raw_text"] = "pasted", string(raw)
	} else {
		// A bare URL is never fetched: the CLI makes no request to the posting's site, so nothing
		// leaves the computer by surprise. The facts come from the flags.
		if *company == "" || *title == "" {
			return usageErr("a URL alone is not fetched. Add --company and --title, or pipe the posting text with --stdin")
		}
		body["source"] = "manual"
	}
	c, err := e.client()
	if err != nil {
		return err
	}
	var job map[string]any
	if err := c.postJSON(e.ctx, "jobs", body, &job); err != nil {
		return err
	}
	saved := without([]map[string]any{job}, "raw_text")
	return emit(e.stdout, e.format, saved[0],
		[]string{"id", "company_name", "position_title", "location", "work_mode", "listing_url"}, saved)
}

func (e *env) jobs(args []string) error {
	if len(args) == 0 || args[0] != "list" {
		return usageErr("usage: fistbump jobs list [--stage STAGE] [--query Q]")
	}
	fs, format, dir := e.flags("jobs list")
	stage := fs.String("stage", "", "")
	query := fs.String("query", "", "")
	limit := fs.Int("limit", 50, "")
	pos, err := e.parse(fs, args[1:], format, dir)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return usageErr("jobs list takes flags only")
	}
	if *limit < 1 || *limit > pageSize {
		return usageErr("--limit must be between 1 and %d", pageSize)
	}
	c, err := e.client()
	if err != nil {
		return err
	}
	q := url.Values{}
	path := "jobs"
	if *query != "" {
		q.Set("q", *query)
	}
	cols := []string{"id", "company_name", "position_title", "location", "work_mode", "listing_url"}
	if *stage != "" {
		// A stage lives on the Tracker record, not the job.
		path = "applications"
		q.Set("status", *stage)
		cols = []string{"id", "job_id", "company_name", "position_title", "status", "date_applied", "next_step_date"}
	} else {
		q.Set("limit", strconv.Itoa(*limit))
	}
	var page any
	raw, err := c.do(e.ctx, "GET", path, q, nil)
	if err != nil {
		return err
	}
	if err := decode(raw, &page); err != nil {
		return err
	}
	rows := rowsOf(page)
	if len(rows) > *limit {
		rows = rows[:*limit]
	}
	rows = without(rows, "raw_text", "description")
	return emit(e.stdout, e.format, rows, cols, rows)
}

func (e *env) export(args []string) error {
	fs, format, dir := e.flags("export")
	kind := fs.String("kind", "all", "")
	out := fs.String("out", "", "")
	force := fs.Bool("force", false, "")
	pos, err := e.parse(fs, args, format, dir)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return usageErr("export takes flags only")
	}
	if *kind != "jobs" && *kind != "applications" && *kind != "all" {
		return usageErr("--kind must be jobs, applications or all")
	}
	if *kind == "all" && e.format != "json" {
		return usageErr("--kind all is JSON only; export jobs and applications separately for table or csv")
	}
	c, err := e.client()
	if err != nil {
		return err
	}
	var jobs, apps []map[string]any
	if *kind != "applications" {
		if jobs, err = e.allPages(c, "jobs", nil); err != nil {
			return err
		}
	}
	if *kind != "jobs" {
		if apps, err = e.allPages(c, "applications", nil); err != nil {
			return err
		}
	}
	var value any
	var rows []map[string]any
	var cols []string
	switch *kind {
	case "jobs":
		value, rows = nonNil(jobs), jobs
		cols = []string{"id", "company_name", "position_title", "location", "work_mode", "source", "listing_url", "created_at"}
	case "applications":
		value, rows = nonNil(apps), apps
		cols = []string{"id", "job_id", "company_name", "position_title", "status", "date_applied", "next_step_date", "notes", "updated_at"}
	default:
		value = map[string]any{
			"exported_at": time.Now().UTC().Format(time.RFC3339),
			"jobs":        nonNil(jobs), "applications": nonNil(apps),
		}
	}
	w := e.stdout
	if *out != "" {
		flags := os.O_WRONLY | os.O_CREATE | os.O_EXCL
		if *force {
			flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
		}
		// 0600: an export holds the person's private job search.
		file, err := os.OpenFile(*out, flags, 0o600)
		if err != nil {
			if errors.Is(err, os.ErrExist) {
				return failErr("%s already exists. Use --force to replace it", *out)
			}
			return failErr("Cannot write %s: %v", *out, err)
		}
		defer file.Close()
		w = file
	}
	if err := emit(w, e.format, value, cols, rows); err != nil {
		return failErr("Writing the export failed: %v", err)
	}
	if *out != "" {
		fmt.Fprintf(e.stderr, "Wrote %d jobs and %d applications to %s\n", len(jobs), len(apps), *out)
	}
	return nil
}

func nonNil(rows []map[string]any) []map[string]any {
	if rows == nil {
		return []map[string]any{}
	}
	return rows
}

const (
	passwordEnv     = "FISTBUMP_APP_PASSWORD"
	promptAttempts  = 3 // at a terminal; a script gets one try, so it cannot spend the app's free misses
	needPasswordMsg = "Fistbump is locked and needs the app password. Run this in a terminal, or use --password-stdin or " + passwordEnv
)

// promptPassword asks for the password at the terminal with echo off. Tests replace it.
var promptPassword = ttyPassword

// unlockApp opens a session for this run when the app lock is closed. It returns "" when the app is
// not locked after all. The password is read, sent once per attempt to the app's own unlock check
// (so its wrong-password wait and lockout apply), and never printed, stored or passed on.
func (e *env) unlockApp(ctx context.Context, c *client) (string, error) {
	raw, err := c.send(ctx, http.MethodGet, "lock", nil, nil)
	if err != nil {
		var ce *cliError
		if errors.As(err, &ce) && ce.code == exitNotRunning {
			return "", err
		}
		return "", notRunningErr(lockedMsg + " (this version of Fistbump cannot unlock from the command line)")
	}
	var state struct{ Enabled, Locked bool }
	if err := json.Unmarshal(raw, &state); err != nil {
		return "", failErr("Fistbump sent a lock state this version does not understand")
	}
	if !state.Enabled || !state.Locked {
		return "", nil
	}
	password, interactive, err := e.readPassword()
	if err != nil {
		return "", err
	}
	for attempt := 1; ; attempt++ {
		raw, err := c.send(ctx, http.MethodPost, "lock/unlock", nil, map[string]string{"password": password})
		if err == nil {
			var out struct{ Token string }
			if json.Unmarshal(raw, &out) != nil {
				return "", failErr("Fistbump sent an unlock reply this version does not understand")
			}
			return out.Token, nil
		}
		var ce *cliError
		if !interactive || attempt >= promptAttempts || !errors.As(err, &ce) || ce.msg != "That password is not right" {
			return "", err
		}
		fmt.Fprintln(e.stderr, "That password is not right. Try again.")
		if password, err = promptPassword("Fistbump password: "); err != nil {
			return "", authErr("%s", needPasswordMsg)
		}
	}
}

// readPassword takes the password from standard input, the environment, or the terminal, in that order.
func (e *env) readPassword() (password string, interactive bool, err error) {
	switch {
	case e.passwordStdin:
		line, err := bufio.NewReaderSize(io.LimitReader(e.stdin, 4096), 4096).ReadString('\n')
		if err != nil && line == "" {
			return "", false, authErr("--password-stdin received no password")
		}
		password = strings.TrimRight(line, "\r\n")
	case e.getenv(passwordEnv) != "":
		password = e.getenv(passwordEnv)
	default:
		if password, err = promptPassword("Fistbump password: "); err != nil {
			return "", false, authErr("%s", needPasswordMsg)
		}
		interactive = true
	}
	if password == "" {
		return "", false, authErr("No password was entered")
	}
	return password, interactive, nil
}
