// Package semantic is the jev-semantic outbound extension (docs/design/jev.md): it asks
// Jev whether a PR's diff weakens a duty the project performs on itself without its texts saying
// so, and whether the texts claim what the diff does not show. It is advisory: hits warn, it never
// blocks, and with no key (TYPESAFE_API_KEY or the key file) it answers pass.
package semantic

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/shuymn/stack/extensions/internal/jev"
	"github.com/shuymn/stack/extensions/internal/proc"
)

// budget runs from process start; a variable only for tests (jev.md#budgets).
var budget = 10 * time.Second

// ledgerWait bounds each usage ledger append; zero means jev.LedgerWait. A variable only for
// tests.
var ledgerWait time.Duration

// testLedgerWait, set only by test builds (`-ldflags -X`), is the ledger wait of a built binary
// when ledgerWait is zero: a duration such as "30s". It is never configuration.
var testLedgerWait = ""

// ledgerWaitFor returns the ledger wait: ledgerWait, else a test build's testLedgerWait, else zero
// (jev.LedgerWait).
func ledgerWaitFor() time.Duration {
	if ledgerWait != 0 {
		return ledgerWait
	}
	d, err := time.ParseDuration(testLedgerWait)
	if err != nil {
		return 0
	}
	return d
}

// reserve is kept after the work deadline to answer (jev.md#budgets).
const reserve = 500 * time.Millisecond

// Env is everything jev-semantic takes from the process.
type Env struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	// Home is the home directory, for the key file and the usage ledger; "" when unknown.
	Home string
	// Getenv reads TYPESAFE_API_KEY.
	Getenv func(string) string
	// Environ is git's base environment.
	Environ []string
	// Runner runs git; nil means proc.Exec with the pipe wait of jev.md#budgets.
	Runner proc.Runner
	// Git is the git executable; "" means git.
	Git string
	// Endpoint is the API URL; "" means the one this binary was built with.
	Endpoint string
	// Client supplies the live transport and timeout (jev.Live); nil means
	// http.DefaultTransport and the work deadline alone.
	Client *http.Client
	// Decisions replaces the shipped decisions when not nil.
	Decisions map[string]jev.Decision
}

// Main answers one protocol request on env.Stdin and returns the exit code.
func Main(ctx context.Context, env Env) int {
	ctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	work, cancelWork := context.WithTimeout(ctx, budget-reserve)
	defer cancelWork()
	resp := respond(work, env)
	if err := jev.Write(env.Stdout, resp); err != nil {
		_, _ = fmt.Fprintf(env.Stderr, "%s: %v\n", name, err)
		return 1
	}
	return 0
}

func pass() jev.Response {
	return jev.Response{Status: jev.StatusPass, Findings: []jev.Finding{}}
}

func warnLine(f jev.Finding, line string) jev.Response {
	r := &jev.Reply{}
	r.Warn(f, line)
	return r.Response()
}

func respond(ctx context.Context, env Env) jev.Response {
	data, err := io.ReadAll(env.Stdin)
	var req jev.Request
	if err == nil {
		req, err = jev.ParseRequest(data)
	}
	if err != nil {
		return warnLine(jev.Finding{Kind: jev.KindError, Detail: "invalid request"},
			name+": invalid request")
	}
	if req.Stage != "outbound" {
		return pass()
	}
	var transport jev.Transport
	if req.Jev != nil {
		replay, err := jev.ParseReplay(req.Jev)
		if err != nil {
			return warnLine(jev.Finding{Kind: jev.KindError, Detail: "invalid replay records"},
				name+": invalid jev replay records in the request")
		}
		transport = replay
	} else {
		key, err := jev.Key(env.Getenv, env.Home)
		if ke, ok := errors.AsType[*jev.KeyError](err); ok {
			return warnLine(jev.Finding{Kind: jev.KindError, Detail: ke.Detail()},
				name+": "+ke.Error())
		}
		if key == "" {
			return pass()
		}
		transport = env.live(key)
	}
	if req.Range == "" {
		return pass()
	}
	ds := env.Decisions
	if ds == nil {
		ds = Decisions()
	}
	if AllDisabled(ds) {
		return Disabled(ds)
	}
	runner := env.Runner
	if runner == nil {
		runner = proc.Exec{WaitDelay: jev.PipeWait}
	}
	g := Git{Runner: runner, Name: env.Git, Dir: req.Repo, Env: env.Environ}
	state, err := Prepare(ctx, g, req.Range)
	if fail, ok := errors.AsType[*gitError](err); ok {
		return warnLine(jev.Finding{Kind: jev.KindError, Where: "git", Detail: fail.Error()},
			fmt.Sprintf("%s: %s: check the range %q", name, fail.Error(), req.Range))
	}
	if err != nil {
		r := &jev.Reply{}
		detail := MetaDuty + ", " + Unsupported + ": " + errPrepDeadline.Error()
		r.Note(jev.Finding{Kind: jev.KindUnassessed, Where: "range", Detail: detail},
			name+": not assessed: "+detail)
		return r.Response()
	}
	if len(state.Units) == 0 {
		return pass()
	}
	plan, err := jev.Pack(Input(Texts{req.Title, req.Body, req.Branch}, state))
	if err != nil {
		return warnLine(jev.Finding{Kind: jev.KindError, Detail: "cannot encode the request"},
			name+": cannot encode the request")
	}
	return Evaluate(ctx, plan, state.Units, transport, ds, env.Stderr)
}

func (env Env) live(key string) jev.Live {
	endpoint := env.Endpoint
	if endpoint == "" {
		endpoint = jev.Endpoint()
	}
	l := jev.Live{Endpoint: endpoint, Key: key, Client: env.Client}
	if env.Home != "" {
		l.Ledger = &jev.Ledger{
			Path: jev.LedgerPath(env.Home), Run: jev.RunID(), Extension: name, Stderr: env.Stderr,
			Wait: ledgerWaitFor(),
		}
	} else {
		_, _ = fmt.Fprintf(env.Stderr, "jev: usage ledger: home directory unknown\n")
	}
	return l
}
