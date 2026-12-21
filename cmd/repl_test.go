package cmd

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/cys001x/cf-tool-x/config"
)

func newTestReplModel(t *testing.T) *replModel {
	t.Helper()
	setupTimerTest(t)
	t.Setenv("CF_HISTORY", filepath.Join(t.TempDir(), "history"))
	return newReplModel()
}

func TestReplHistorySearch(t *testing.T) {
	m := newTestReplModel(t)
	m.history = []string{"status", "db path", "git status"}
	m.histPos = len(m.history)

	m.startSearch()
	if got := m.searchMatch(); got != "git status" {
		t.Fatalf("initial search match = %q, want git status", got)
	}
	m.searchOlder()
	if got := m.searchMatch(); got != "db path" {
		t.Fatalf("older match = %q, want db path", got)
	}
	m.searchOlder()
	if got := m.searchMatch(); got != "status" {
		t.Fatalf("oldest match = %q, want status", got)
	}
	m.searchNewer()
	if got := m.searchMatch(); got != "db path" {
		t.Fatalf("newer match = %q, want db path", got)
	}

	m.searchQuery = "st"
	m.searchChanged()
	if got := m.searchMatch(); got != "git status" {
		t.Fatalf("query match = %q, want git status", got)
	}
	m.searchOlder()
	if got := m.searchMatch(); got != "status" {
		t.Fatalf("older query match = %q, want status", got)
	}
}

func TestReplHistorySearchKeys(t *testing.T) {
	m := newTestReplModel(t)
	m.history = []string{"status", "db path", "git status"}
	m.histPos = len(m.history)
	m.setInput("draft")

	m.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	if !m.searching {
		t.Fatal("ctrl+r must start the reverse search")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("db")})
	if got := m.searchMatch(); got != "db path" {
		t.Fatalf("search match for db = %q, want db path", got)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.searching || m.input.Value() != "draft" {
		t.Fatalf("escape must restore draft: searching=%v value=%q", m.searching, m.input.Value())
	}

	m.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("git")})
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.searching {
		t.Fatal("enter must close the search")
	}
	if got := m.input.Value(); got != "" {
		t.Fatalf("enter must submit the match and clear input, got %q", got)
	}
	if len(m.history) != 3 {
		t.Fatalf("duplicate history entry appended: %#v", m.history)
	}
}

func TestReplHistorySearchAcceptEdit(t *testing.T) {
	m := newTestReplModel(t)
	m.history = []string{"submit 1136a"}
	m.histPos = 1
	m.startSearch()
	m.Update(tea.KeyMsg{Type: tea.KeyTab})
	if m.searching || m.input.Value() != "submit 1136a" {
		t.Fatalf("tab accept = searching=%v value=%q", m.searching, m.input.Value())
	}
}

func TestReplTypedRuneBatch(t *testing.T) {
	m := newTestReplModel(t)
	// Terminals may batch several characters into one key message. "end" must
	// be inserted as text, not treated as the End cursor key.
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("end")})
	if got := m.input.Value(); got != "end" {
		t.Fatalf("value after batched runes = %q, want end", got)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(" 1136a done")})
	if got := m.input.Value(); got != "end 1136a done" {
		t.Fatalf("value after batched runes = %q", got)
	}
}

func TestReplCommandCompletion(t *testing.T) {
	m := newTestReplModel(t)
	m.input.SetValue("su")
	m.input.CursorEnd()

	items := m.completionCandidates()
	found := false
	for _, item := range items {
		if item == "submit" {
			found = true
		}
		if item == "config" {
			t.Fatalf("completions for %q must not contain config: %v", "su", items)
		}
	}
	if !found {
		t.Fatalf("completions for %q must contain submit: %v", "su", items)
	}

	m.openCompletions()
	m.applyCompletion()
	if got := m.input.Value(); got != "submit " {
		t.Fatalf("applied completion = %q, want %q", got, "submit ")
	}
}

func TestReplSubcommandCompletion(t *testing.T) {
	m := newTestReplModel(t)
	m.input.SetValue("db ")
	m.input.CursorEnd()

	items := m.completionCandidates()
	if len(items) != len(replDBCommands) {
		t.Fatalf("db completions = %v, want %v", items, replDBCommands)
	}
	for i, want := range replDBCommands {
		if items[i] != want {
			t.Fatalf("db completions = %v, want %v", items, replDBCommands)
		}
	}

	m.input.SetValue("db st")
	m.input.CursorEnd()
	items = m.completionCandidates()
	if len(items) != 1 || items[0] != "stats" {
		t.Fatalf("db st completions = %v, want [stats]", items)
	}
}

func TestReplHistoryNavigation(t *testing.T) {
	m := newTestReplModel(t)
	m.history = []string{"first", "second"}
	m.histPos = len(m.history)

	m.historyPrev()
	if got := m.input.Value(); got != "second" {
		t.Fatalf("first history entry = %q, want second", got)
	}
	m.historyPrev()
	if got := m.input.Value(); got != "first" {
		t.Fatalf("second history entry = %q, want first", got)
	}
	m.historyNext()
	if got := m.input.Value(); got != "second" {
		t.Fatalf("history next = %q, want second", got)
	}
	m.historyNext()
	if got := m.input.Value(); got != "" {
		t.Fatalf("history draft = %q, want empty", got)
	}
}

func TestReplSubmitHistoryPositionIncludesNewCommand(t *testing.T) {
	m := newTestReplModel(t)
	m.history = []string{"first", "second"}
	m.histPos = len(m.history)
	m.input.SetValue("third")
	m.submit()

	if got := m.histPos; got != 3 {
		t.Fatalf("history position after submit = %d, want 3", got)
	}
	m.historyPrev()
	if got := m.input.Value(); got != "third" {
		t.Fatalf("previous command = %q, want third", got)
	}
}

func TestReplHistoryPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history")
	t.Setenv("CF_HISTORY", path)

	appendReplHistory("status")
	appendReplHistory("db path")
	appendReplHistory("   ")

	history := loadReplHistory()
	if len(history) != 2 || history[0] != "status" || history[1] != "db path" {
		t.Fatalf("history = %#v", history)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("history file = %v, %v", info, err)
	}
}

func TestReplSubmitAppendsHistory(t *testing.T) {
	m := newTestReplModel(t)
	m.input.SetValue("status")
	m.input.CursorEnd()
	m.submit()

	if len(m.history) != 1 || m.history[0] != "status" {
		t.Fatalf("history after submit = %#v", m.history)
	}
	if !strings.Contains(string(mustRead(t, replHistoryPath())), "status") {
		t.Fatal("submitted line must be persisted")
	}
	if m.input.Value() != "" {
		t.Fatalf("input after submit = %q, want empty", m.input.Value())
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestReplRetimerAsksBeforeEnding(t *testing.T) {
	m := newTestReplModel(t)
	if err := timerStart("", "1136a", "read"); err != nil {
		t.Fatal(err)
	}

	m.setInput("reTimer")
	m.submit()
	if !m.resetPending || m.resetCount != 1 {
		t.Fatalf("expected reset confirmation, pending=%v count=%d", m.resetPending, m.resetCount)
	}
	if st, _ := loadTimeState(); len(st.Open) != 1 {
		t.Fatalf("problems ended before confirmation: %+v", st.Open)
	}

	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	if m.resetPending {
		t.Fatal("cancelling should clear the confirmation")
	}
	if st, _ := loadTimeState(); len(st.Open) != 1 {
		t.Fatalf("cancel must keep open problems: %+v", st.Open)
	}

	m.setInput("reTimer")
	m.submit()
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	st, err := loadTimeState()
	if err != nil {
		t.Fatal(err)
	}
	if m.resetPending || len(st.Open) != 0 || st.ElapsedMS != 0 {
		t.Fatalf("reset not applied: pending=%v state=%+v", m.resetPending, st)
	}
}

func TestJobLineWriter(t *testing.T) {
	var lines []string
	w := &jobLineWriter{send: func(line string) { lines = append(lines, line) }}
	w.Write([]byte("Submitted\nverdict "))
	w.Write([]byte("OK\r\npartial"))
	w.Flush()

	want := []string{"Submitted", "verdict OK", "partial"}
	if len(lines) != len(want) {
		t.Fatalf("lines = %#v, want %#v", lines, want)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Fatalf("lines = %#v, want %#v", lines, want)
		}
	}
}

func TestStripBackgroundFlag(t *testing.T) {
	args, forced := stripBackgroundFlag([]string{"submit", "1136a", "&"})
	if !forced || len(args) != 2 || args[1] != "1136a" {
		t.Fatalf("stripBackgroundFlag = %v, %v", args, forced)
	}
	if _, forced := stripBackgroundFlag([]string{"submit", "1136a"}); forced {
		t.Fatal("a command without & must not be forced")
	}
}

func TestReplCommandClassification(t *testing.T) {
	if !replRunsInBackground([]string{"submit", "1136a"}) {
		t.Fatal("submit must run in the background by default")
	}
	if replRunsInBackground([]string{"config"}) {
		t.Fatal("config must keep the terminal")
	}
	if replRunsInBackground([]string{"upgrade"}) {
		t.Fatal("upgrade must keep the terminal")
	}
	if !replRunsInBackground([]string{"race", "2297"}) {
		t.Fatal("race must allow input while counting down")
	}
}

func TestReplRaceCountdownStaysInStatusView(t *testing.T) {
	m := newTestReplModel(t)
	m.jobs[3] = &replJob{id: 3, argv: []string{"race", "2297"}, label: "race 2297"}
	m.jobs[4] = &replJob{id: 4, argv: []string{"race", "2298"}, label: "race 2298"}
	m.input.SetValue("jobs")

	m.Update(replJobLineMsg{id: 3, line: "Countdown: 00:00:02"})
	m.Update(replJobLineMsg{id: 4, line: "Countdown: 01:00:00"})
	m.Update(replJobLineMsg{id: 3, line: "Countdown: 00:00:01"})
	view := m.View()
	for _, want := range []string{"00:00:01 · [3] race 2297", "01:00:00 · [4] race 2298", "jobs"} {
		if !strings.Contains(view, want) {
			t.Errorf("view missing %q: %q", want, view)
		}
	}
	if strings.Contains(view, "00:00:02") || len(m.pendingOutput) != 0 {
		t.Fatalf("old countdown escaped the status view: output=%q view=%q", m.pendingOutput, view)
	}

	m.Update(replJobLineMsg{id: 3, line: "Countdown: 00:00:00"})
	m.Update(replJobLineMsg{id: 3, line: "Downloading A"})
	if view := m.View(); strings.Contains(view, "00:00:00 · [3]") || !strings.Contains(view, "01:00:00 · [4]") {
		t.Errorf("download should clear only its own countdown: %q", view)
	}
	if len(m.pendingOutput) != 1 || !strings.Contains(m.pendingOutput[0], "Downloading A") {
		t.Errorf("download output = %q", m.pendingOutput)
	}
	m.Update(replJobDoneMsg{id: 4})
	if strings.Contains(m.View(), "01:00:00 · [4]") {
		t.Error("finished job left a countdown in the view")
	}
}

func TestReplJobQueueLimit(t *testing.T) {
	m := newTestReplModel(t)
	// Fill the running slots with jobs that never started a process.
	for i := 0; i < maxReplJobs; i++ {
		m.jobs[i] = &replJob{id: i, label: "watch"}
	}
	m.enqueueJob([]string{"submit", "1136a"})

	if len(m.jobs) != maxReplJobs {
		t.Fatalf("running jobs = %d, want %d", len(m.jobs), maxReplJobs)
	}
	if len(m.jobQueue) != 1 || m.jobQueue[0].label != "submit 1136a" {
		t.Fatalf("queue = %#v", m.jobQueue)
	}
	if !strings.Contains(m.jobsView(), "Jobs 5/5 +1 queued") {
		t.Fatalf("jobs view = %q", m.jobsView())
	}

	m.killJobs()
	if len(m.jobs) != 0 || len(m.jobQueue) != 0 {
		t.Fatalf("killJobs left jobs=%d queue=%d", len(m.jobs), len(m.jobQueue))
	}
}

func TestReplJobTracksSubmitVerdict(t *testing.T) {
	for _, tc := range []struct{ status, verdict, mark string }{
		{"\x1b[32mAccepted\x1b[0m", "OK", "✓"},
		{"\x1b[32mHappy New Year!\x1b[0m", "OK", "✓"},
		{"Pretests passed", "OK", "✓"},
		{"Wrong answer on test 2", "WRONG_ANSWER", "✗"},
		{"Not accepted", "TIME_LIMIT_EXCEEDED", "✗"},
	} {
		status := jobANSIReg.ReplaceAllString(tc.status, "")
		t.Run(tc.verdict+"/"+status, func(t *testing.T) {
			m := newTestReplModel(t)
			job := &replJob{label: "submit 1866i", argv: []string{"submit", "1866i"}, started: time.Now()}
			m.jobs[1] = job
			m.Update(replJobLineMsg{id: 1, line: " status: Running on test 36"})
			m.Update(replJobLineMsg{id: 1, line: " status: " + tc.status})
			m.Update(replJobLineMsg{id: 1, line: replVerdictPrefix + tc.verdict})
			m.Update(replJobLineMsg{id: 1, line: "      status: some test output"})
			if len(m.pendingOutput) != 3 {
				t.Fatalf("unexpected visible output: %q", m.pendingOutput)
			}
			got := jobANSIReg.ReplaceAllString(jobDoneText(job, nil), "")
			want := tc.mark + " submit 1866i: " + status
			if !strings.HasPrefix(got, want+" (") {
				t.Fatalf("summary = %q, want prefix %q", got, want)
			}
		})
	}
}

func TestReplSubmitWithoutVerdict(t *testing.T) {
	job := &replJob{label: "submit 1866i", argv: []string{"submit", "1866i"}, started: time.Now()}
	job.trackLine(" status: \x1b[32mAccepted\x1b[0m")
	if got := jobDoneText(job, nil); !strings.Contains(got, "verdict unavailable") {
		t.Fatalf("summary without judge code = %q", got)
	}
}

func TestReplStopJob(t *testing.T) {
	if os.Getenv("CF_REPL_STOP_JOB_TEST") == "1" {
		time.Sleep(time.Minute)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	child := exec.CommandContext(ctx, exe, "-test.run=^TestReplStopJob$")
	child.Env = append(os.Environ(), "CF_REPL_STOP_JOB_TEST=1")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	waited := false
	defer func() {
		if !waited {
			child.Process.Kill()
			child.Wait()
		}
	}()

	m := newTestReplModel(t)
	active := &replJob{id: 3, label: "watch 2297a", cmd: child, started: time.Now()}
	m.jobs[3] = active
	m.jobQueue = []*replJob{{id: 4, label: "race 2297"}, {id: 5, label: "test 2297a"}}
	for _, want := range []string{"[3] watch 2297a", "[4] race 2297 (queued)"} {
		if !strings.Contains(m.listJobs(), want) {
			t.Errorf("jobs list missing %q: %q", want, m.listJobs())
		}
	}
	m.input.SetValue("kill 4")
	m.submit()
	if len(m.jobQueue) != 1 || m.jobQueue[0].id != 5 || m.jobs[3] != active {
		t.Fatalf("kill 4 affected the wrong jobs: running=%v, queued=%v", m.jobs, m.jobQueue)
	}
	m.input.SetValue("kill 3")
	m.submit()
	if !active.stopping {
		t.Fatal("running job was not marked as stopping")
	}
	err = child.Wait()
	waited = true
	if err == nil || ctx.Err() != nil {
		t.Fatalf("job did not stop immediately: wait=%v, context=%v", err, ctx.Err())
	}
	if got := jobDoneText(active, err); !strings.Contains(got, "stopped") {
		t.Errorf("stopped job summary = %q", got)
	}
}

func TestReplJobTracksTestSamples(t *testing.T) {
	job := &replJob{label: "test 1136a", argv: []string{"test", "1136a"}, started: time.Now()}
	job.trackLine("\x1b[32mPassed #1 0.123s 1.2MB\x1b[0m")
	job.trackLine("\x1b[31mFailed #2 0.234s 2.1MB\x1b[0m")
	if job.passed != 1 || job.failed != 1 {
		t.Fatalf("passed=%d failed=%d", job.passed, job.failed)
	}
	text := jobDoneText(job, nil)
	if !strings.Contains(text, "1 passed, 1 failed") {
		t.Fatalf("summary = %q", text)
	}

	all := &replJob{label: "test 1136a", argv: []string{"test", "1136a"}, started: time.Now()}
	all.trackLine("Passed #1 0.1s 1MB")
	all.trackLine("Passed #2 0.1s 1MB")
	if got := jobDoneText(all, nil); !strings.Contains(got, "all 2 samples passed") {
		t.Fatalf("summary = %q", got)
	}
}

func TestReplJobSummaryKeepsCommandName(t *testing.T) {
	text := jobDoneText(&replJob{label: "getTag 1136a", argv: []string{"getTag", "1136a"}, started: time.Now()}, nil)
	if !strings.Contains(text, "getTag 1136a") {
		t.Fatalf("summary = %q", text)
	}
	if strings.Contains(text, "[") || strings.Contains(text, "0 ") {
		t.Fatalf("summary must not carry the job id: %q", text)
	}
}

func TestReplJobOutputIsBufferedInOrder(t *testing.T) {
	m := newTestReplModel(t)
	m.jobs[0] = &replJob{id: 0, label: "test 1136a"}
	m.Update(replJobLineMsg{id: 0, line: "-----Output-----"})
	m.Update(replJobLineMsg{id: 0, line: "1 2"})
	m.Update(replJobLineMsg{id: 0, line: "2 1 3"})

	if len(m.pendingOutput) != 3 {
		t.Fatalf("pending = %#v", m.pendingOutput)
	}
	if m.pendingOutput[1] != "1 2" || m.pendingOutput[2] != "2 1 3" {
		t.Fatalf("pending order = %#v", m.pendingOutput)
	}
	if m.flushJobOutput() == nil {
		t.Fatal("flushJobOutput must return a print command")
	}
	if len(m.pendingOutput) != 0 {
		t.Fatalf("pending after flush = %#v", m.pendingOutput)
	}
	if m.flushJobOutput() != nil {
		t.Fatal("flushJobOutput must return nil for an empty buffer")
	}
}

func TestReplCodeArgs(t *testing.T) {
	initTestConfig(t)

	file, dir, lang, specs := replCodeArgs([]string{"submit", "-f", "a.cpp", "-d", "/samples", "-l", "88", "1136a", "gym", "100001"})
	if file != "a.cpp" || dir != "/samples" || lang != "88" || len(specs) != 3 {
		t.Fatalf("replCodeArgs = %q, %q, %q, %v", file, dir, lang, specs)
	}

	// A bare filename is a specifier: the CLI only reads -f/--file.
	file, _, lang, specs = replCodeArgs([]string{"submit", "a.cpp", "1136a"})
	if file != "" || lang != "" || len(specs) != 2 || specs[0] != "a.cpp" {
		t.Fatalf("bare file = %q, %q, %v", file, lang, specs)
	}

	file, dir, lang, specs = replCodeArgs([]string{"test", "--file=sub/a.cpp", "--dir=/samples", "--lang=91", "1136a"})
	if file != "sub/a.cpp" || dir != "/samples" || lang != "91" || len(specs) != 1 {
		t.Fatalf("equals options = %q, %q, %q, %v", file, dir, lang, specs)
	}

	file, dir, lang, specs = replCodeArgs([]string{"submit", "-fsub/a.cpp", "-d/samples", "-l91", "1136a"})
	if file != "sub/a.cpp" || dir != "/samples" || lang != "91" || len(specs) != 1 {
		t.Fatalf("attached options = %q, %q, %q, %v", file, dir, lang, specs)
	}

	file, _, _, specs = replCodeArgs([]string{"submit", "1136a"})
	if file != "" || len(specs) != 1 {
		t.Fatalf("specifier only = %q, %v", file, specs)
	}
}

func saveTestConfig(t *testing.T) {
	t.Helper()
	if err := config.Instance.Save(); err != nil {
		t.Fatal(err)
	}
}

func TestReplCommandNeedsInput(t *testing.T) {
	work := t.TempDir()
	t.Chdir(work)
	initTestConfig(t)
	config.Instance.Template = []config.CodeTemplate{{Suffix: []string{"cpp"}, Lang: "89"}, {Suffix: []string{"cpp"}, Lang: "91"}}
	saveTestConfig(t)

	dir := filepath.Join(work, "cf", "contest", "1136", "a")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "1136a.cpp"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}

	// One file but two templates with the cpp suffix: the language prompt is
	// unavoidable, so submit/test must keep the terminal.
	if !replCommandNeedsInput([]string{"submit", "1136a"}) {
		t.Fatal("ambiguous language must keep the terminal")
	}
	if !replCommandNeedsInput([]string{"test", "1136a"}) {
		t.Fatal("test with ambiguous language must keep the terminal")
	}

	// An explicit language removes the language choice.
	if replCommandNeedsInput([]string{"submit", "-l", "88", "1136a"}) {
		t.Fatal("explicit language must run in the background")
	}

	// A second code file adds the file prompt.
	if err := os.WriteFile(filepath.Join(dir, "b.cpp"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	if !replCommandNeedsInput([]string{"submit", "1136a"}) {
		t.Fatal("multiple files must keep the terminal")
	}

	// An explicit file removes both choices.
	config.Instance.Template = []config.CodeTemplate{{Suffix: []string{"cpp"}, Lang: "89"}}
	saveTestConfig(t)
	if replCommandNeedsInput([]string{"submit", "-f", filepath.Join(dir, "1136a.cpp"), "1136a"}) {
		t.Fatal("explicit file with one template must run in the background")
	}
	if replCommandNeedsInput([]string{"getTag", "1136a"}) {
		t.Fatal("other commands must not be affected")
	}

	// sync asks before overwriting local code.
	if !replCommandNeedsInput([]string{"sync", "1136"}) {
		t.Fatal("sync with local code must keep the terminal")
	}
	if replCommandNeedsInput([]string{"sync", "2276"}) {
		t.Fatal("sync without local code must run in the background")
	}
}

func TestReplCommandNeedsInputReloadsConfig(t *testing.T) {
	work := t.TempDir()
	t.Chdir(work)
	initTestConfig(t)

	dir := filepath.Join(work, "cf", "contest", "1136", "a")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "1136a.cpp"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}

	// The child process will read two templates from disk.
	config.Instance.Template = []config.CodeTemplate{
		{Suffix: []string{"cpp"}, Lang: "89"},
		{Suffix: []string{"cpp"}, Lang: "91"},
	}
	saveTestConfig(t)
	// The shell still holds the startup snapshot with one template.
	config.Instance.Template = []config.CodeTemplate{{Suffix: []string{"cpp"}, Lang: "89"}}

	if !replCommandNeedsInput([]string{"submit", "1136a"}) {
		t.Fatal("a stale template snapshot must be reloaded before deciding")
	}
}
