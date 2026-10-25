package main

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

func init() {
	runningWait = 50 * time.Millisecond
	pollInterval = 5 * time.Millisecond
}

type fakeEngine struct {
	items       []item
	restarted   []string
	lastTimeout int
	failRestart map[string]error
	notRunning  map[string]bool
}

func newFake() *fakeEngine {
	return &fakeEngine{
		items: []item{
			{ID: "aaaa1111aaaa1111", Name: "web", Image: "nginx:alpine", State: "running", Status: "Up 2 hours"},
			{ID: "bbbb2222bbbb2222", Name: "web-old", Image: "nginx:1.20", State: "exited", Status: "Exited (0) 3 days ago"},
			{ID: "aaaa3333aaaa3333", Name: "db", Image: "postgres:16", State: "running", Status: "Up 2 hours", Ports: "5432/tcp"},
		},
		failRestart: map[string]error{},
		notRunning:  map[string]bool{},
	}
}

func (f *fakeEngine) Info(ctx context.Context) (string, error) { return "fake engine", nil }

func (f *fakeEngine) List(ctx context.Context, all bool) ([]item, error) {
	var out []item
	for _, it := range f.items {
		if all || it.State == "running" {
			out = append(out, it)
		}
	}
	return out, nil
}

func (f *fakeEngine) Restart(ctx context.Context, id string, timeoutSec int) error {
	f.restarted = append(f.restarted, id)
	f.lastTimeout = timeoutSec
	return f.failRestart[id]
}

func (f *fakeEngine) Running(ctx context.Context, id string) (bool, error) {
	return !f.notRunning[id], nil
}

func runCmd(f *fakeEngine, stdin string, args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := run(context.Background(), args, strings.NewReader(stdin), &out, &errOut, f)
	return code, out.String(), errOut.String()
}

func TestListDefaultRunningOnly(t *testing.T) {
	code, out, _ := runCmd(newFake(), "")
	if code != 0 || !strings.Contains(out, "web") || !strings.Contains(out, "db") || strings.Contains(out, "web-old") {
		t.Fatalf("code=%d out=%q", code, out)
	}
}

func TestListAll(t *testing.T) {
	code, out, _ := runCmd(newFake(), "", "list", "-a")
	if code != 0 || !strings.Contains(out, "web-old") || !strings.Contains(out, "3 container(s)") {
		t.Fatalf("code=%d out=%q", code, out)
	}
}

func TestListStateFilter(t *testing.T) {
	code, out, _ := runCmd(newFake(), "", "list", "-s", "exited")
	if code != 0 || !strings.Contains(out, "web-old") || strings.Contains(out, "postgres") {
		t.Fatalf("code=%d out=%q", code, out)
	}
}

func TestRestartByName(t *testing.T) {
	f := newFake()
	code, out, errOut := runCmd(f, "", "restart", "web")
	if code != 0 || !reflect.DeepEqual(f.restarted, []string{"aaaa1111aaaa1111"}) {
		t.Fatalf("code=%d restarted=%v out=%q err=%q", code, f.restarted, out, errOut)
	}
	if f.lastTimeout != 10 {
		t.Fatalf("default timeout = %d", f.lastTimeout)
	}
}

func TestRestartStoppedContainerByName(t *testing.T) {
	f := newFake()
	code, _, _ := runCmd(f, "", "restart", "web-old")
	if code != 0 || !reflect.DeepEqual(f.restarted, []string{"bbbb2222bbbb2222"}) {
		t.Fatalf("code=%d restarted=%v", code, f.restarted)
	}
}

func TestRestartAmbiguousPrefixAborts(t *testing.T) {
	f := newFake()
	code, _, errOut := runCmd(f, "", "restart", "db", "aaaa")
	if code != 1 || len(f.restarted) != 0 || !strings.Contains(errOut, "ambiguous") {
		t.Fatalf("code=%d restarted=%v err=%q", code, f.restarted, errOut)
	}
}

func TestRestartUnknownAborts(t *testing.T) {
	f := newFake()
	code, _, errOut := runCmd(f, "", "restart", "web", "nope")
	if code != 1 || len(f.restarted) != 0 || !strings.Contains(errOut, "no such container") {
		t.Fatalf("code=%d restarted=%v err=%q", code, f.restarted, errOut)
	}
}

func TestRestartMatchRunningOnly(t *testing.T) {
	f := newFake()
	code, _, _ := runCmd(f, "", "restart", "-m", "web", "-y")
	if code != 0 || !reflect.DeepEqual(f.restarted, []string{"aaaa1111aaaa1111"}) {
		t.Fatalf("code=%d restarted=%v", code, f.restarted)
	}
}

func TestRestartMatchAll(t *testing.T) {
	f := newFake()
	code, _, _ := runCmd(f, "", "restart", "-m", "web", "-a", "-y")
	if code != 0 || len(f.restarted) != 2 {
		t.Fatalf("code=%d restarted=%v", code, f.restarted)
	}
}

func TestRestartConfirmNo(t *testing.T) {
	f := newFake()
	code, out, _ := runCmd(f, "n\n", "restart", "-m", "web", "-a")
	if code != 1 || len(f.restarted) != 0 || !strings.Contains(out, "Aborted") {
		t.Fatalf("code=%d restarted=%v out=%q", code, f.restarted, out)
	}
}

func TestRestartConfirmYes(t *testing.T) {
	f := newFake()
	code, _, _ := runCmd(f, "y\n", "restart", "-m", "web", "-a")
	if code != 0 || len(f.restarted) != 2 {
		t.Fatalf("code=%d restarted=%v", code, f.restarted)
	}
}

func TestRestartDryRun(t *testing.T) {
	f := newFake()
	code, out, _ := runCmd(f, "", "restart", "web", "db", "-n")
	if code != 0 || len(f.restarted) != 0 || !strings.Contains(out, "Dry run") {
		t.Fatalf("code=%d restarted=%v out=%q", code, f.restarted, out)
	}
}

func TestRestartInteractive(t *testing.T) {
	f := newFake()
	// candidates (running, sorted by name): 1=db, 2=web
	code, _, _ := runCmd(f, "1\n", "restart", "-i")
	if code != 0 || !reflect.DeepEqual(f.restarted, []string{"aaaa3333aaaa3333"}) {
		t.Fatalf("code=%d restarted=%v", code, f.restarted)
	}
}

func TestRestartInteractiveCancel(t *testing.T) {
	f := newFake()
	code, _, _ := runCmd(f, "\n", "restart", "-i")
	if code != 0 || len(f.restarted) != 0 {
		t.Fatalf("code=%d restarted=%v", code, f.restarted)
	}
}

func TestRestartPartialFailureExitCode(t *testing.T) {
	f := newFake()
	f.failRestart["aaaa3333aaaa3333"] = errors.New("boom")
	code, out, errOut := runCmd(f, "", "restart", "web", "db", "-y")
	if code != 1 || len(f.restarted) != 2 || !strings.Contains(out, "FAIL") || !strings.Contains(errOut, "boom") {
		t.Fatalf("code=%d restarted=%v out=%q err=%q", code, f.restarted, out, errOut)
	}
}

func TestRestartNotRunningAfterwards(t *testing.T) {
	f := newFake()
	f.notRunning["aaaa1111aaaa1111"] = true
	code, _, errOut := runCmd(f, "", "restart", "web")
	if code != 1 || !strings.Contains(errOut, "not running") {
		t.Fatalf("code=%d err=%q", code, errOut)
	}
}

func TestFlagsAfterPositionals(t *testing.T) {
	f := newFake()
	code, _, _ := runCmd(f, "", "restart", "web", "-t", "3")
	if code != 0 || f.lastTimeout != 3 {
		t.Fatalf("code=%d timeout=%d", code, f.lastTimeout)
	}
}

func TestUsageErrors(t *testing.T) {
	if code, _, _ := runCmd(newFake(), "", "restart"); code != 2 {
		t.Fatalf("restart without targets: code=%d", code)
	}
	if code, _, _ := runCmd(newFake(), "", "bogus"); code != 2 {
		t.Fatalf("unknown command: code=%d", code)
	}
	if code, _, _ := runCmd(newFake(), "", "restart", "web", "-t", "-1"); code != 2 {
		t.Fatalf("negative timeout: code=%d", code)
	}
}

func TestInfoAndHelp(t *testing.T) {
	if code, out, _ := runCmd(newFake(), "", "info"); code != 0 || !strings.Contains(out, "fake engine") {
		t.Fatalf("info: code=%d out=%q", code, out)
	}
	if code, out, _ := runCmd(newFake(), "", "help"); code != 0 || !strings.Contains(out, "Usage:") {
		t.Fatalf("help: code=%d", code)
	}
}

func TestParseSelection(t *testing.T) {
	cases := []struct {
		in      string
		n       int
		want    []int
		wantErr bool
	}{
		{"1", 3, []int{0}, false},
		{"1,3", 3, []int{0, 2}, false},
		{"2-3", 3, []int{1, 2}, false},
		{"3 1 1", 3, []int{0, 2}, false},
		{"all", 3, []int{0, 1, 2}, false},
		{"", 3, nil, true},
		{"0", 3, nil, true},
		{"4", 3, nil, true},
		{"3-1", 3, nil, true},
		{"x", 3, nil, true},
	}
	for _, c := range cases {
		got, err := parseSelection(c.in, c.n)
		if (err != nil) != c.wantErr {
			t.Errorf("%q: err=%v wantErr=%v", c.in, err, c.wantErr)
			continue
		}
		if !c.wantErr && !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: got %v want %v", c.in, got, c.want)
		}
	}
}

func TestResolveRef(t *testing.T) {
	items := newFake().items
	if it, err := resolveRef(items, "/web"); err != nil || it.Name != "web" {
		t.Errorf("leading slash: %v %v", it, err)
	}
	if it, err := resolveRef(items, "bbbb"); err != nil || it.Name != "web-old" {
		t.Errorf("prefix: %v %v", it, err)
	}
	if _, err := resolveRef(items, "aaaa"); err == nil {
		t.Error("expected ambiguity error")
	}
	if _, err := resolveRef(items, ""); err == nil {
		t.Error("expected empty-ref error")
	}
}

func TestHelpers(t *testing.T) {
	if got := truncate("abcdefghij", 6); got != "abc..." {
		t.Errorf("truncate = %q", got)
	}
	if got := joinPorts([]string{"80/tcp", "80/tcp", "443/tcp"}); got != "80/tcp, 443/tcp" {
		t.Errorf("joinPorts = %q", got)
	}
	if got := shortID("0123456789abcdef"); got != "0123456789ab" {
		t.Errorf("shortID = %q", got)
	}
}
