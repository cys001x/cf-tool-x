package cmd

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cys001x/cf-tool-x/client"
	"github.com/cys001x/cf-tool-x/config"
)

func TestDownloadRegressionLoginRetry(t *testing.T) {
	t.Run("relogin retries the download once", func(t *testing.T) {
		workCalls, loginCalls := 0, 0
		work := func() ([]string, []string, error) {
			workCalls++
			return nil, nil, fmt.Errorf("page: %w", client.ErrNotLogged)
		}
		login := func() error {
			loginCalls++
			return nil
		}
		_, _, err := downloadWithRetry(login, work)
		if !errors.Is(err, client.ErrNotLogged) {
			t.Fatalf("final error = %v, want ErrNotLogged", err)
		}
		if loginCalls != 1 || workCalls != 2 {
			t.Fatalf("login calls = %v, work calls = %v; want 1 and 2", loginCalls, workCalls)
		}
	})

	t.Run("successful relogin returns the retried result", func(t *testing.T) {
		workCalls, loginCalls := 0, 0
		work := func() ([]string, []string, error) {
			workCalls++
			if workCalls == 1 {
				return nil, nil, client.ErrNotLogged
			}
			return []string{"a"}, []string{"/tmp/a"}, nil
		}
		login := func() error {
			loginCalls++
			return nil
		}
		problems, paths, err := downloadWithRetry(login, work)
		if err != nil || len(problems) != 1 || problems[0] != "a" || len(paths) != 1 {
			t.Fatalf("retried result = %v, %v, %v", problems, paths, err)
		}
		if loginCalls != 1 || workCalls != 2 {
			t.Fatalf("login calls = %v, work calls = %v; want 1 and 2", loginCalls, workCalls)
		}
	})

	t.Run("ordinary errors do not trigger a relogin", func(t *testing.T) {
		httpErr := &client.HTTPStatusError{URL: "https://codeforces.com/x", StatusCode: 500, Status: "500 Internal Server Error"}
		workCalls, loginCalls := 0, 0
		work := func() ([]string, []string, error) {
			workCalls++
			return nil, nil, httpErr
		}
		login := func() error {
			loginCalls++
			return nil
		}
		_, _, err := downloadWithRetry(login, work)
		if err != httpErr {
			t.Fatalf("error = %v, want the original HTTP error", err)
		}
		if loginCalls != 0 || workCalls != 1 {
			t.Fatalf("login calls = %v, work calls = %v; want 0 and 1", loginCalls, workCalls)
		}
	})

	t.Run("login failure is returned without retrying", func(t *testing.T) {
		loginErr := errors.New("bad credentials")
		workCalls, loginCalls := 0, 0
		work := func() ([]string, []string, error) {
			workCalls++
			return nil, nil, client.ErrNotLogged
		}
		login := func() error {
			loginCalls++
			return loginErr
		}
		_, _, err := downloadWithRetry(login, work)
		if err != loginErr {
			t.Fatalf("error = %v, want login error", err)
		}
		if loginCalls != 1 || workCalls != 1 {
			t.Fatalf("login calls = %v, work calls = %v; want 1 and 1", loginCalls, workCalls)
		}
	})
}

func cmdDownloadContestPage(ids ...string) []byte {
	var b strings.Builder
	b.WriteString(`<html><script>handle = "tester"</script><table class="problems">`)
	b.WriteString(`<thead><tr><th>#</th><th>Name</th><th>Solved</th><th>Time</th><th>Memory</th></tr></thead><tbody>`)
	for _, id := range ids {
		fmt.Fprintf(&b, `<tr><td class="id">%v</td><td class="title">Title %v</td><td class="state">solved</td><td class="limit">2 seconds</td><td class="limit">256 megabytes</td></tr>`, id, id)
	}
	b.WriteString(`</tbody></table></html>`)
	return []byte(b.String())
}

func cmdDownloadProblemPage(withStatement bool) []byte {
	statement := `<div class="problem-statement"><div class="header"><div class="title">A. Test</div></div><div><p>Given numbers.</p></div></div>`
	if !withStatement {
		statement = `<div class="ttypography"><p>not a problem statement</p></div>`
	}
	return []byte(`<html><script>handle = "tester"</script>` + statement +
		`<div class="input-file input-standard">standard input</div>
<div class="output-file">standard output</div>
<div class="input"><pre>1 2</pre></div>
<div class="output"><pre>3</pre></div></html>`)
}

// setupDownloadCmd replaces the global command state with a test server backend
// and restores it after the test.
func setupDownloadCmd(t *testing.T, serverURL string, genAfter bool) (dir string, cfg *config.Config) {
	t.Helper()
	oldCfg, oldCln, oldArgs := config.Instance, client.Instance, Args
	t.Cleanup(func() {
		config.Instance = oldCfg
		client.Instance = oldCln
		Args = oldArgs
	})

	client.Init(filepath.Join(t.TempDir(), "session"), serverURL, "")
	dir = t.TempDir()
	cfg = &config.Config{GenAfterParse: genAfter, Default: 0, Host: serverURL}
	if genAfter {
		tmpl := filepath.Join(t.TempDir(), "template.cpp")
		if err := os.WriteFile(tmpl, []byte("int main() {}"), 0644); err != nil {
			t.Fatal(err)
		}
		cfg.Template = []config.CodeTemplate{{Path: tmpl, Suffix: []string{"cpp"}}}
	}
	config.Instance = cfg
	Args = &ParsedArgs{}
	return dir, cfg
}

func TestDownloadRegressionTemplatesOnlyForSavedSamples(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/contest/1136":
			w.Write(cmdDownloadContestPage("A", "B"))
		case "/contest/1136/problem/A":
			w.Write(cmdDownloadProblemPage(true))
		case "/contest/1136/problem/B":
			http.Error(w, "exploded", http.StatusInternalServerError)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	dir, _ := setupDownloadCmd(t, server.URL, true)
	Args.Info = client.Info{ProblemType: "contest", ContestID: "1136", Dir: dir}

	err := Parse()
	if err == nil || !strings.Contains(err.Error(), "problem B") {
		t.Fatalf("Parse error = %v, want the failed problem B", err)
	}
	code, readErr := os.ReadFile(filepath.Join(dir, "1136a.cpp"))
	if readErr != nil {
		t.Fatalf("successful problem should get a template: %v", readErr)
	}
	if string(code) != "int main() {}" {
		t.Fatalf("template content = %q", code)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "1136a_1.cpp")); !os.IsNotExist(statErr) {
		t.Fatalf("template must be generated once per problem: %v", statErr)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "1136b.cpp")); !os.IsNotExist(statErr) {
		t.Fatalf("failed problem must not get a template: %v", statErr)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "1136a_analysis.md")); statErr != nil {
		t.Fatalf("analysis file: %v", statErr)
	}
}

func TestDownloadRegressionTemplatesDisabled(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/contest/1136/problem/a" {
			w.Write(cmdDownloadProblemPage(true))
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	dir, _ := setupDownloadCmd(t, server.URL, false)
	Args.Info = client.Info{ProblemType: "contest", ContestID: "1136", ProblemID: "a", Dir: dir}
	if err := Parse(); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "1136a_in1.txt")); err != nil {
		t.Fatalf("samples: %v", err)
	}
	matches, _ := filepath.Glob(filepath.Join(dir, "*.cpp"))
	if len(matches) != 0 {
		t.Fatalf("templates must not be generated when disabled: %v", matches)
	}
}

func TestDownloadRegressionStatementFailureKeepsTemplate(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/contest/1136/problem/a" {
			w.Write(cmdDownloadProblemPage(false))
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	dir, cfg := setupDownloadCmd(t, server.URL, true)
	Args.Info = client.Info{ProblemType: "contest", ContestID: "1136", ProblemID: "a", Dir: dir}

	// This is the download stage Race runs after the countdown and browser.
	err := downloadAndGen(cfg, client.Instance, Args.Info, true)
	if err == nil || !strings.Contains(err.Error(), "does not contain a problem statement") {
		t.Fatalf("statement error = %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "1136a.cpp")); statErr != nil {
		t.Fatalf("sample success should still generate a template: %v", statErr)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "1136a_statement.md")); !os.IsNotExist(statErr) {
		t.Fatalf("failed statement must not be written: %v", statErr)
	}
}

func TestDownloadRegressionTemplateConfigStillValidated(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.Write(cmdDownloadProblemPage(true))
	}))
	defer server.Close()

	dir, cfg := setupDownloadCmd(t, server.URL, true)
	cfg.Template = nil
	Args.Info = client.Info{ProblemType: "contest", ContestID: "1136", ProblemID: "a", Dir: dir}
	err := Parse()
	if err == nil || !strings.Contains(err.Error(), "add at least one code template") {
		t.Fatalf("template validation error = %v", err)
	}
	if requests != 0 {
		t.Fatalf("template validation must run before downloading, got %v requests", requests)
	}
}

func TestDownloadRegressionSubmitLanguageSkipsPicker(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.cpp")
	if err := os.WriteFile(file, []byte("int main() {}"), 0644); err != nil {
		t.Fatal(err)
	}
	templates := []config.CodeTemplate{
		{Suffix: []string{"cpp"}, Lang: "89"},
		{Suffix: []string{"cpp"}, Lang: "91"},
	}
	name, index, err := getOneCodeOpt(file, "", "", templates, true)
	if err != nil {
		t.Fatalf("getOneCodeOpt with an explicit language: %v", err)
	}
	if name != file || index < 0 || index >= len(templates) {
		t.Fatalf("getOneCodeOpt = %q, %v", name, index)
	}
}

func TestDownloadRegressionLoginRetryPredicates(t *testing.T) {
	if !isSessionError(fmt.Errorf("page: %w", client.ErrNotLogged)) {
		t.Fatal("wrapped ErrNotLogged must be a session error")
	}
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		err := fmt.Errorf("page: %w", &client.HTTPStatusError{StatusCode: status})
		if !isAuthStatusError(err) {
			t.Fatalf("HTTP %v must allow a relogin", status)
		}
	}
	for _, status := range []int{http.StatusNotFound, http.StatusInternalServerError} {
		err := &client.HTTPStatusError{StatusCode: status}
		if isAuthStatusError(err) {
			t.Fatalf("HTTP %v must not trigger a relogin", status)
		}
	}
	if isAuthStatusError(nil) || isSessionError(errors.New("disk full")) {
		t.Fatal("unrelated errors must not trigger a relogin")
	}
}

func TestDownloadRegressionSubmitUsesExplicitLanguage(t *testing.T) {
	postedLang := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/contest/1136/submit" {
			http.NotFound(w, r)
			return
		}
		if r.Method == http.MethodPost {
			if err := r.ParseForm(); err != nil {
				t.Errorf("ParseForm: %v", err)
			}
			postedLang = r.FormValue("programTypeId")
			w.Write([]byte(`<html><span class="error">Submission rejected</span></html>`))
			return
		}
		w.Write([]byte(`<html><script>handle = "tester"</script>
<script>csrf='token'</script>
<select name="programTypeId">
<option value="88">Kotlin 1.9.21</option>
<option value="89">GNU G++17</option>
</select></html>`))
	}))
	defer server.Close()

	oldCfg, oldCln, oldArgs := config.Instance, client.Instance, Args
	t.Cleanup(func() {
		config.Instance = oldCfg
		client.Instance = oldCln
		Args = oldArgs
	})
	client.Init(filepath.Join(t.TempDir(), "session"), server.URL, "")
	dir := t.TempDir()
	file := filepath.Join(dir, "a.cpp")
	if err := os.WriteFile(file, []byte("int main() {}"), 0644); err != nil {
		t.Fatal(err)
	}
	config.Instance = &config.Config{
		Default: 0,
		Host:    server.URL,
		Template: []config.CodeTemplate{
			{Suffix: []string{"cpp"}, Lang: "89"},
			{Suffix: []string{"cpp"}, Lang: "91"},
		},
	}
	Args = &ParsedArgs{
		File: file,
		Lang: "88",
		Info: client.Info{ProblemType: "contest", ContestID: "1136", ProblemID: "a", Dir: dir},
	}

	err := Submit()
	if err == nil || !strings.Contains(err.Error(), "Submission rejected") {
		t.Fatalf("Submit error = %v, want the server rejection", err)
	}
	if postedLang != "88" {
		t.Fatalf("submitted language = %q, want the explicit 88", postedLang)
	}
}
