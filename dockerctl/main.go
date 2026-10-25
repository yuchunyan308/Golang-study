// dockerctl: list and restart Docker containers using the Docker SDK for Go.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

const usageText = `dockerctl - list and restart Docker containers (Docker SDK for Go)

Usage:
  dockerctl [list] [-a] [-f text] [-s state]
  dockerctl restart [flags] [container ...]
  dockerctl info
  dockerctl help

list flags:
  -a, --all           include stopped containers (default: running only)
  -f, --filter text   keep containers whose name or image contains text
  -s, --state state   keep containers in this state (running, exited, paused, ...)

restart flags:
  container ...       one or more names, IDs or unique ID prefixes
  -m, --match text    restart every container whose name or image contains text
  -i, --interactive   list containers and pick by number (e.g. 1,3-4 or all)
  -a, --all           also consider stopped containers for -m / -i
  -t, --timeout N     seconds to wait for a graceful stop before kill (default 10)
  -n, --dry-run       show what would be restarted, do nothing
  -y, --yes           do not ask for confirmation when restarting several containers

Environment:
  DOCKER_HOST, DOCKER_TLS_VERIFY, DOCKER_CERT_PATH are honoured (standard Docker settings).

Exit codes: 0 success, 1 failure, 2 usage error.

Examples:
  dockerctl                         # running containers
  dockerctl list -a -f nginx        # all containers matching "nginx"
  dockerctl restart web db          # restart two containers by name
  dockerctl restart -m api -y       # restart every running container matching "api"
  dockerctl restart -i              # pick from a numbered list
`

var (
	// How long to wait, after a restart, for the container to report "running".
	runningWait  = 10 * time.Second
	pollInterval = 500 * time.Millisecond
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)

	eng, err := newDockerEngine()
	if err != nil {
		stop()
		fmt.Fprintln(os.Stderr, "error: cannot create Docker client:", err)
		os.Exit(1)
	}

	code := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr, eng)

	eng.Close()
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, eng engine) int {
	cmd := "list"
	if len(args) > 0 {
		switch args[0] {
		case "help", "-h", "--help", "-help":
			fmt.Fprint(stdout, usageText)
			return 0
		}
		if !strings.HasPrefix(args[0], "-") {
			cmd, args = args[0], args[1:]
		}
	}

	switch cmd {
	case "list", "ls", "ps":
		return cmdList(ctx, args, stdout, stderr, eng)
	case "restart":
		return cmdRestart(ctx, args, stdin, stdout, stderr, eng)
	case "info":
		s, err := eng.Info(ctx)
		if err != nil {
			return reportDaemonErr(stderr, err)
		}
		fmt.Fprintln(stdout, s)
		return 0
	default:
		fmt.Fprintf(stderr, "unknown command %q\n\n%s", cmd, usageText)
		return 2
	}
}

func flagExit(err error) int {
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	return 2
}

func reportDaemonErr(stderr io.Writer, err error) int {
	fmt.Fprintln(stderr, "error:", err)
	fmt.Fprintln(stderr, "hint: is the Docker daemon running, and do you have permission to use it? (check DOCKER_HOST / docker group)")
	return 1
}

func cmdList(ctx context.Context, args []string, stdout, stderr io.Writer, eng engine) int {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var all bool
	var filter, state string
	fs.BoolVar(&all, "a", false, "include stopped containers")
	fs.BoolVar(&all, "all", false, "include stopped containers")
	fs.StringVar(&filter, "f", "", "name/image contains text")
	fs.StringVar(&filter, "filter", "", "name/image contains text")
	fs.StringVar(&state, "s", "", "state to match")
	fs.StringVar(&state, "state", "", "state to match")
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "list: unexpected argument %q\n", fs.Arg(0))
		return 2
	}

	items, err := eng.List(ctx, true)
	if err != nil {
		return reportDaemonErr(stderr, err)
	}
	onlyRunning := !all && state == ""
	items = filterItems(items, filter, state, onlyRunning)
	sortItems(items)

	if len(items) == 0 {
		fmt.Fprintln(stdout, "No containers found.")
		if onlyRunning {
			fmt.Fprintln(stdout, "(only running containers are shown; use -a to include stopped ones)")
		}
		return 0
	}
	printTable(stdout, items, false)
	fmt.Fprintf(stdout, "\n%d container(s)\n", len(items))
	return 0
}

// parseInterspersed lets flags appear before, between and after positional
// arguments (the standard flag package stops at the first positional).
func parseInterspersed(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return pos, nil
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
}

func dedupe(in []item) []item {
	seen := make(map[string]bool, len(in))
	var out []item
	for _, it := range in {
		if seen[it.ID] {
			continue
		}
		seen[it.ID] = true
		out = append(out, it)
	}
	return out
}

func confirm(in *bufio.Reader, out io.Writer, prompt string) bool {
	fmt.Fprint(out, prompt)
	line, _ := in.ReadString('\n')
	ans := strings.ToLower(strings.TrimSpace(line))
	return ans == "y" || ans == "yes"
}

func waitRunning(ctx context.Context, eng engine, id string, d time.Duration) (bool, error) {
	deadline := time.Now().Add(d)
	for {
		ok, err := eng.Running(ctx, id)
		if err != nil {
			return false, err
		}
		if ok {
			return true, nil
		}
		if time.Now().After(deadline) {
			return false, nil
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(pollInterval):
		}
	}
}

func cmdRestart(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, eng engine) int {
	fs := flag.NewFlagSet("restart", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var (
		timeout                  int
		match                    string
		interactive, yes, dryRun bool
		all                      bool
	)
	fs.IntVar(&timeout, "t", 10, "stop timeout in seconds")
	fs.IntVar(&timeout, "timeout", 10, "stop timeout in seconds")
	fs.StringVar(&match, "m", "", "restart containers whose name/image contains text")
	fs.StringVar(&match, "match", "", "restart containers whose name/image contains text")
	fs.BoolVar(&interactive, "i", false, "pick containers from a numbered list")
	fs.BoolVar(&interactive, "interactive", false, "pick containers from a numbered list")
	fs.BoolVar(&all, "a", false, "also consider stopped containers for -m / -i")
	fs.BoolVar(&all, "all", false, "also consider stopped containers for -m / -i")
	fs.BoolVar(&dryRun, "n", false, "dry run")
	fs.BoolVar(&dryRun, "dry-run", false, "dry run")
	fs.BoolVar(&yes, "y", false, "skip confirmation")
	fs.BoolVar(&yes, "yes", false, "skip confirmation")

	refs, err := parseInterspersed(fs, args)
	if err != nil {
		return flagExit(err)
	}
	if timeout < 0 {
		fmt.Fprintln(stderr, "restart: -t must be >= 0")
		return 2
	}
	if len(refs) == 0 && match == "" && !interactive {
		fmt.Fprint(stderr, "restart: specify containers, or use -m <text> or -i\n\n"+usageText)
		return 2
	}

	in := bufio.NewReader(stdin)

	items, err := eng.List(ctx, true)
	if err != nil {
		return reportDaemonErr(stderr, err)
	}
	sortItems(items)

	// 1) explicit references: all must resolve, otherwise nothing is restarted.
	var targets []item
	bad := false
	for _, ref := range refs {
		it, err := resolveRef(items, ref)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			bad = true
			continue
		}
		targets = append(targets, it)
	}
	if bad {
		fmt.Fprintln(stderr, "aborting: nothing was restarted")
		return 1
	}

	// 2) interactive pick or substring match.
	if interactive {
		cands := filterItems(items, match, "", !all)
		if len(cands) == 0 {
			fmt.Fprintln(stdout, "No containers to choose from.")
			return 1
		}
		printTable(stdout, cands, true)
		fmt.Fprint(stdout, "\nSelect containers to restart (e.g. 1,3-4 or 'all'; empty to cancel): ")
		line, _ := in.ReadString('\n')
		if strings.TrimSpace(line) == "" {
			fmt.Fprintln(stdout, "\nCancelled.")
			return 0
		}
		idx, err := parseSelection(line, len(cands))
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 2
		}
		for _, i := range idx {
			targets = append(targets, cands[i])
		}
	} else if match != "" {
		targets = append(targets, filterItems(items, match, "", !all)...)
	}

	targets = dedupe(targets)
	if len(targets) == 0 {
		fmt.Fprintln(stdout, "No containers matched.")
		if match != "" && !all {
			fmt.Fprintln(stdout, "(only running containers are considered; use -a to include stopped ones)")
		}
		return 1
	}

	fmt.Fprintf(stdout, "Will restart %d container(s) (stop timeout %ds):\n", len(targets), timeout)
	for _, t := range targets {
		fmt.Fprintf(stdout, "  - %s (%s) [%s]\n", displayName(t), shortID(t.ID), t.State)
	}
	if dryRun {
		fmt.Fprintln(stdout, "Dry run: nothing was restarted.")
		return 0
	}
	if !yes && len(targets) > 1 {
		if !confirm(in, stdout, "Proceed? [y/N]: ") {
			fmt.Fprintln(stdout, "Aborted.")
			return 1
		}
	}

	okCount, failCount := 0, 0
	interrupted := false
	for _, t := range targets {
		if ctx.Err() != nil {
			interrupted = true
			break
		}
		name := displayName(t)
		fmt.Fprintf(stdout, "Restarting %s ... ", name)
		start := time.Now()
		if err := eng.Restart(ctx, t.ID, timeout); err != nil {
			fmt.Fprintln(stdout, "FAIL")
			fmt.Fprintf(stderr, "  error restarting %s: %v\n", name, err)
			failCount++
			continue
		}
		running, err := waitRunning(ctx, eng, t.ID, runningWait)
		switch {
		case err != nil:
			fmt.Fprintln(stdout, "FAIL")
			fmt.Fprintf(stderr, "  error verifying %s: %v\n", name, err)
			failCount++
		case !running:
			fmt.Fprintln(stdout, "FAIL")
			fmt.Fprintf(stderr, "  %s is not running after restart (check: docker logs %s)\n", name, name)
			failCount++
		default:
			fmt.Fprintf(stdout, "OK (%.1fs)\n", time.Since(start).Seconds())
			okCount++
		}
	}

	fmt.Fprintf(stdout, "\nDone: %d restarted, %d failed\n", okCount, failCount)
	if interrupted {
		fmt.Fprintln(stderr, "interrupted: remaining containers were not restarted")
		return 1
	}
	if failCount > 0 {
		return 1
	}
	return 0
}
