package client

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// downloadProblemPage is a logged-in problem page with one standard sample and
// a renderable statement.
func downloadProblemPage() []byte {
	return []byte(`<html>
<head><script>handle = "tester"</script></head>
<body>
<div class="problem-statement">
  <div class="header">
    <div class="title">A. Test Problem</div>
    <div class="time-limit"><div class="property-title">time limit per test</div> 2 seconds</div>
    <div class="memory-limit"><div class="property-title">memory limit per test</div> 256 megabytes</div>
  </div>
  <div><p>Given numbers, print their sum.</p></div>
  <div class="sample-tests">
    <div class="sample-test">
      <div class="input-file input-standard">standard input</div>
      <div class="output-file">standard output</div>
      <div class="input"><pre>1 2</pre></div>
      <div class="output"><pre>3</pre></div>
    </div>
  </div>
</div>
</body></html>`)
}

func downloadContestPage(ids ...string) []byte {
	var b strings.Builder
	b.WriteString(`<html><script>handle = "tester"</script><table class="problems">`)
	b.WriteString(`<thead><tr><th>#</th><th>Name</th><th>Solved</th><th>Time</th><th>Memory</th></tr></thead><tbody>`)
	for _, id := range ids {
		fmt.Fprintf(&b, `<tr><td class="id">%v</td><td class="title">Title %v</td><td class="state">solved</td><td class="limit">2 seconds</td><td class="limit">256 megabytes</td></tr>`, id, id)
	}
	b.WriteString(`</tbody></table></html>`)
	return []byte(b.String())
}

type requestCounter struct {
	mu     sync.Mutex
	counts map[string]int
}

func newRequestCounter() *requestCounter {
	return &requestCounter{counts: map[string]int{}}
}

func (c *requestCounter) inc(path string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.counts[path]++
}

func (c *requestCounter) get(path string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.counts[path]
}

func (c *requestCounter) total() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	total := 0
	for _, n := range c.counts {
		total += n
	}
	return total
}

func newDownloadTestClient(server *httptest.Server) *Client {
	return &Client{host: server.URL, client: server.Client()}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %v: %v", path, err)
	}
	return string(data)
}

func TestDownloadRegressionCombinedUsesOneRequestPerPage(t *testing.T) {
	counter := newRequestCounter()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		counter.inc(r.URL.Path)
		switch r.URL.Path {
		case "/contest/1136":
			w.Write(downloadContestPage("A", "B"))
		case "/contest/1136/problem/A", "/contest/1136/problem/B":
			w.Write(downloadProblemPage())
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	dir := t.TempDir()
	cln := newDownloadTestClient(server)
	problems, paths, err := cln.ParseWithStatement(Info{ProblemType: "contest", ContestID: "1136", Dir: dir})
	if err != nil {
		t.Fatalf("ParseWithStatement: %v", err)
	}
	if len(problems) != 2 || problems[0] != "A" || problems[1] != "B" {
		t.Fatalf("problems = %v", problems)
	}
	if len(paths) != 2 || paths[0] != dir || paths[1] != dir {
		t.Fatalf("paths = %v", paths)
	}
	for path, want := range map[string]int{
		"/contest/1136":           1,
		"/contest/1136/problem/A": 1,
		"/contest/1136/problem/B": 1,
	} {
		if got := counter.get(path); got != want {
			t.Errorf("requests to %v = %v, want %v", path, got, want)
		}
	}
	if got := counter.total(); got != 3 {
		t.Errorf("total requests = %v, want 3 (1 list + 2 pages)", got)
	}
	for _, prefix := range []string{"1136a", "1136b"} {
		if got := readFile(t, filepath.Join(dir, prefix+"_in1.txt")); got != "1 2\n" {
			t.Errorf("%v_in1.txt = %q", prefix, got)
		}
		if got := readFile(t, filepath.Join(dir, prefix+"_ans1.txt")); got != "3\n" {
			t.Errorf("%v_ans1.txt = %q", prefix, got)
		}
		statement := readFile(t, filepath.Join(dir, prefix+"_statement.md"))
		for _, want := range []string{"# A. Test Problem", "Given numbers"} {
			if !strings.Contains(statement, want) {
				t.Errorf("%v_statement.md missing %q:\n%s", prefix, want, statement)
			}
		}
	}
}

func TestDownloadRegressionSingleProblemSkipsProblemList(t *testing.T) {
	counter := newRequestCounter()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		counter.inc(r.URL.Path)
		switch r.URL.Path {
		case "/contest/1136/problem/a":
			w.Write(downloadProblemPage())
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	dir := t.TempDir()
	cln := newDownloadTestClient(server)
	problems, _, err := cln.ParseWithStatement(Info{ProblemType: "contest", ContestID: "1136", ProblemID: "a", Dir: dir})
	if err != nil {
		t.Fatalf("ParseWithStatement: %v", err)
	}
	if len(problems) != 1 || problems[0] != "a" {
		t.Fatalf("problems = %v", problems)
	}
	if got := counter.get("/contest/1136"); got != 0 {
		t.Errorf("problem list requested %v times for a single problem", got)
	}
	if got := counter.get("/contest/1136/problem/a"); got != 1 {
		t.Errorf("problem page requested %v times, want 1", got)
	}
	for _, name := range []string{"1136a_in1.txt", "1136a_ans1.txt", "1136a_statement.md"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("%v: %v", name, err)
		}
	}
}

func TestDownloadRegressionStandaloneModesStayIndependent(t *testing.T) {
	t.Run("parse writes only samples", func(t *testing.T) {
		counter := newRequestCounter()
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			counter.inc(r.URL.Path)
			switch r.URL.Path {
			case "/contest/1136":
				w.Write(downloadContestPage("A", "B"))
			case "/contest/1136/problem/A", "/contest/1136/problem/B":
				w.Write(downloadProblemPage())
			default:
				http.NotFound(w, r)
			}
		}))
		defer server.Close()

		dir := t.TempDir()
		cln := newDownloadTestClient(server)
		problems, _, err := cln.Parse(Info{ProblemType: "contest", ContestID: "1136", Dir: dir})
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		if len(problems) != 2 {
			t.Fatalf("problems = %v", problems)
		}
		for _, prefix := range []string{"1136a", "1136b"} {
			if _, err := os.Stat(filepath.Join(dir, prefix+"_in1.txt")); err != nil {
				t.Errorf("%v sample: %v", prefix, err)
			}
			if _, err := os.Stat(filepath.Join(dir, prefix+"_statement.md")); !os.IsNotExist(err) {
				t.Errorf("%v statement should not be written by parse: %v", prefix, err)
			}
		}
		if got := counter.total(); got != 3 {
			t.Errorf("parse requests = %v, want 3", got)
		}
	})

	t.Run("statement writes only markdown", func(t *testing.T) {
		counter := newRequestCounter()
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			counter.inc(r.URL.Path)
			switch r.URL.Path {
			case "/contest/1136":
				w.Write(downloadContestPage("A", "B"))
			case "/contest/1136/problem/A", "/contest/1136/problem/B":
				w.Write(downloadProblemPage())
			default:
				http.NotFound(w, r)
			}
		}))
		defer server.Close()

		dir := t.TempDir()
		cln := newDownloadTestClient(server)
		if err := cln.Statement(Info{ProblemType: "contest", ContestID: "1136", Dir: dir}); err != nil {
			t.Fatalf("Statement: %v", err)
		}
		for _, prefix := range []string{"1136a", "1136b"} {
			if _, err := os.Stat(filepath.Join(dir, prefix+"_statement.md")); err != nil {
				t.Errorf("%v statement: %v", prefix, err)
			}
			if _, err := os.Stat(filepath.Join(dir, prefix+"_in1.txt")); !os.IsNotExist(err) {
				t.Errorf("%v sample should not be written by statement: %v", prefix, err)
			}
		}
		if got := counter.total(); got != 3 {
			t.Errorf("statement requests = %v, want 3", got)
		}
	})
}

func TestDownloadRegressionSampleWriteFailureStillRendersStatement(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/contest/1136/problem/a" {
			w.Write(downloadProblemPage())
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	dir := t.TempDir()
	// A directory in place of the input file makes the write fail
	// deterministically on every platform.
	if err := os.MkdirAll(filepath.Join(dir, "1136a_in1.txt"), 0755); err != nil {
		t.Fatal(err)
	}
	cln := newDownloadTestClient(server)
	problems, _, err := cln.ParseWithStatement(Info{ProblemType: "contest", ContestID: "1136", ProblemID: "a", Dir: dir})
	if err == nil {
		t.Fatal("expected a sample write error")
	}
	if !strings.Contains(err.Error(), "1136a_in1.txt") {
		t.Fatalf("error does not name the failing file: %v", err)
	}
	if !strings.Contains(err.Error(), "samples") {
		t.Fatalf("error does not name the failing stage: %v", err)
	}
	if len(problems) != 0 {
		t.Fatalf("broken sample must not be reported as saved: %v", problems)
	}
	if _, err := os.Stat(filepath.Join(dir, "1136a_ans1.txt")); err != nil {
		t.Errorf("other sample writes should still be attempted: %v", err)
	}
	statement := readFile(t, filepath.Join(dir, "1136a_statement.md"))
	if !strings.Contains(statement, "Given numbers") {
		t.Errorf("statement should be rendered after a sample failure:\n%s", statement)
	}
}

func TestDownloadRegressionStatementWriteFailureStillSavesSamples(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/contest/1136/problem/a" {
			w.Write(downloadProblemPage())
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "1136a_statement.md"), 0755); err != nil {
		t.Fatal(err)
	}
	cln := newDownloadTestClient(server)
	problems, _, err := cln.ParseWithStatement(Info{ProblemType: "contest", ContestID: "1136", ProblemID: "a", Dir: dir})
	if err == nil {
		t.Fatal("expected a statement write error")
	}
	if !strings.Contains(err.Error(), "1136a_statement.md") || !strings.Contains(err.Error(), "statement") {
		t.Fatalf("error does not locate the statement failure: %v", err)
	}
	if len(problems) != 1 || problems[0] != "a" {
		t.Fatalf("successful samples should still be reported: %v", problems)
	}
	for _, name := range []string{"1136a_in1.txt", "1136a_ans1.txt"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("%v: %v", name, err)
		}
	}
}

func TestDownloadRegressionMissingStatementStructure(t *testing.T) {
	blogPage := []byte(`<html><script>handle = "tester"</script><div class="ttypography"><p>Blog body</p></div></html>`)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/contest/1136/problem/a", "/blog/entry/1":
			w.Write(blogPage)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	dir := t.TempDir()
	cln := newDownloadTestClient(server)
	err := cln.Statement(Info{ProblemType: "contest", ContestID: "1136", ProblemID: "a", Dir: dir})
	if err == nil {
		t.Fatal("a page without .problem-statement must fail")
	}
	if !strings.Contains(err.Error(), "does not contain a problem statement") {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "1136a_statement.md")); !os.IsNotExist(statErr) {
		t.Fatalf("an empty statement must not be written: %v", statErr)
	}

	// Generic pages keep the old URL-to-markdown behavior for cf material.
	if err := cln.FetchUrlContentToMdFile(server.URL+"/blog/entry/1", dir, "blog.md", nil); err != nil {
		t.Fatalf("FetchUrlContentToMdFile: %v", err)
	}
	if got := readFile(t, filepath.Join(dir, "blog.md")); !strings.Contains(got, "Blog body") {
		t.Fatalf("blog markdown missing body:\n%s", got)
	}
}

func TestDownloadRegressionHTTPStatusErrors(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusNotFound, http.StatusInternalServerError} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "rejected", status)
			}))
			defer server.Close()

			dir := t.TempDir()
			cln := newDownloadTestClient(server)
			err := cln.Statement(Info{ProblemType: "contest", ContestID: "1136", ProblemID: "a", Dir: dir})
			if err == nil {
				t.Fatal("expected an HTTP error")
			}
			var statusErr *HTTPStatusError
			if !errors.As(err, &statusErr) {
				t.Fatalf("error is not HTTPStatusError: %T %v", err, err)
			}
			wantURL := server.URL + "/contest/1136/problem/a"
			if statusErr.URL != wantURL || statusErr.StatusCode != status {
				t.Fatalf("status error = %+v, want URL %v status %v", statusErr, wantURL, status)
			}
			if !strings.Contains(err.Error(), wantURL) || !strings.Contains(err.Error(), fmt.Sprintf("%v", status)) {
				t.Fatalf("error text lacks URL/status: %v", err)
			}
			if _, statErr := os.Stat(filepath.Join(dir, "1136a_statement.md")); !os.IsNotExist(statErr) {
				t.Fatalf("no statement should be written: %v", statErr)
			}
		})
	}

	t.Run("problem list", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "rejected", http.StatusInternalServerError)
		}))
		defer server.Close()

		cln := newDownloadTestClient(server)
		_, _, err := cln.Parse(Info{ProblemType: "contest", ContestID: "1136", Dir: t.TempDir()})
		if err == nil {
			t.Fatal("expected a problem list HTTP error")
		}
		var statusErr *HTTPStatusError
		if !errors.As(err, &statusErr) || statusErr.URL != server.URL+"/contest/1136" {
			t.Fatalf("list error = %v", err)
		}
	})
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type brokenBody struct{}

func (brokenBody) Read([]byte) (int, error) { return 0, errors.New("broken pipe") }
func (brokenBody) Close() error             { return nil }

func TestDownloadRegressionTransportAndReadErrors(t *testing.T) {
	info := Info{ProblemType: "contest", ContestID: "1136", ProblemID: "a", Dir: t.TempDir()}

	t.Run("transport", func(t *testing.T) {
		boom := errors.New("boom")
		cln := &Client{host: "http://codeforces.invalid", client: &http.Client{
			Transport: roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, boom }),
		}}
		err := cln.Statement(info)
		if err == nil || !errors.Is(err, boom) {
			t.Fatalf("transport error = %v", err)
		}
		if !strings.Contains(err.Error(), "codeforces.invalid") {
			t.Fatalf("transport error lacks URL: %v", err)
		}
	})

	t.Run("read", func(t *testing.T) {
		cln := &Client{host: "http://codeforces.invalid", client: &http.Client{
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusOK,
					Status:     "200 OK",
					Header:     http.Header{},
					Body:       brokenBody{},
					Request:    r,
				}, nil
			}),
		}}
		err := cln.Statement(info)
		if err == nil || !strings.Contains(err.Error(), "broken pipe") {
			t.Fatalf("read error = %v", err)
		}
		if !strings.Contains(err.Error(), "codeforces.invalid") {
			t.Fatalf("read error lacks URL: %v", err)
		}
	})
}

func TestDownloadRegressionPartialFailures(t *testing.T) {
	counter := newRequestCounter()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		counter.inc(r.URL.Path)
		switch r.URL.Path {
		case "/contest/1136":
			w.Write(downloadContestPage("A", "B", "C"))
		case "/contest/1136/problem/A":
			w.Write(downloadProblemPage())
		case "/contest/1136/problem/B":
			http.Error(w, "server exploded", http.StatusInternalServerError)
		case "/contest/1136/problem/C":
			// Logged-out page: valid HTTP but no handle.
			w.Write([]byte(`<html><body>please log in</body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	dir := t.TempDir()
	info := Info{ProblemType: "contest", ContestID: "1136", Dir: dir}
	cln := newDownloadTestClient(server)
	problems, _, err := cln.ParseWithStatement(info)
	if err == nil {
		t.Fatal("expected partial failures")
	}
	for _, want := range []string{"problem B", "problem C"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("aggregated error missing %q: %v", want, err)
		}
	}
	if !errors.Is(err, ErrNotLogged) {
		t.Errorf("aggregated error must still match ErrNotLogged: %v", err)
	}
	if len(problems) != 1 || problems[0] != "A" {
		t.Fatalf("only the successful problem may be reported: %v", problems)
	}
	for _, name := range []string{"1136a_in1.txt", "1136a_statement.md"} {
		if _, statErr := os.Stat(filepath.Join(dir, name)); statErr != nil {
			t.Errorf("%v: %v", name, statErr)
		}
	}
	for _, name := range []string{"1136b_in1.txt", "1136b_statement.md", "1136c_in1.txt", "1136c_statement.md"} {
		if _, statErr := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(statErr) {
			t.Errorf("%v should not exist: %v", name, statErr)
		}
	}
	if got := counter.get("/contest/1136"); got != 1 {
		t.Errorf("problem list requested %v times, want 1", got)
	}
}

func TestDownloadRegressionCustomStatementPath(t *testing.T) {
	t.Run("multiple problems collide", func(t *testing.T) {
		counter := newRequestCounter()
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			counter.inc(r.URL.Path)
			switch r.URL.Path {
			case "/contest/1136":
				w.Write(downloadContestPage("A", "B"))
			default:
				w.Write(downloadProblemPage())
			}
		}))
		defer server.Close()

		dir := t.TempDir()
		cln := newDownloadTestClient(server)
		_, _, err := cln.ParseWithStatement(Info{
			ProblemType: "contest", ContestID: "1136", Dir: dir, File: "custom.md",
		})
		if err == nil || !strings.Contains(err.Error(), "would all write the statement") {
			t.Fatalf("collision error = %v", err)
		}
		if got := counter.get("/contest/1136"); got != 1 {
			t.Errorf("list requests = %v, want 1", got)
		}
		if got := counter.get("/contest/1136/problem/A"); got != 0 {
			t.Errorf("problem pages must not be fetched after a collision: %v", got)
		}
		if _, statErr := os.Stat(filepath.Join(dir, "custom.md")); !os.IsNotExist(statErr) {
			t.Fatalf("no custom statement should be written: %v", statErr)
		}
	})

	t.Run("single problem keeps custom name", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/contest/1136/problem/a":
				w.Write(downloadProblemPage())
			default:
				http.NotFound(w, r)
			}
		}))
		defer server.Close()

		dir := t.TempDir()
		cln := newDownloadTestClient(server)
		_, _, err := cln.ParseWithStatement(Info{
			ProblemType: "contest", ContestID: "1136", ProblemID: "a", Dir: dir, File: "custom.md",
		})
		if err != nil {
			t.Fatalf("ParseWithStatement: %v", err)
		}
		if _, err := os.Stat(filepath.Join(dir, "custom.md")); err != nil {
			t.Fatalf("custom statement: %v", err)
		}
		if _, err := os.Stat(filepath.Join(dir, "1136a_statement.md")); !os.IsNotExist(err) {
			t.Fatalf("default statement name should not be used: %v", err)
		}
	})
}

func TestDownloadRegressionNotLoggedSentinel(t *testing.T) {
	_, err := findHandle([]byte(`<html>no handle</html>`))
	if !errors.Is(err, ErrNotLogged) {
		t.Fatalf("findHandle error = %v, want ErrNotLogged", err)
	}
	if err.Error() != ErrorNotLogged {
		t.Fatalf("error text changed: %q, want %q", err.Error(), ErrorNotLogged)
	}

	wrapped := fmt.Errorf("page: %w", err)
	joined := errors.Join(errors.New("other failure"), wrapped)
	if !errors.Is(joined, ErrNotLogged) {
		t.Fatalf("joined error must match ErrNotLogged: %v", joined)
	}
}

func TestDownloadRegressionSampleParseErrors(t *testing.T) {
	t.Run("unpaired samples", func(t *testing.T) {
		page := []byte(`<html><script>handle = "tester"</script>
<div class="input"><pre>1 2</pre></div></html>`)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Write(page)
		}))
		defer server.Close()

		dir := t.TempDir()
		cln := newDownloadTestClient(server)
		problems, _, err := cln.Parse(Info{ProblemType: "contest", ContestID: "1136", ProblemID: "a", Dir: dir})
		if err == nil || !strings.Contains(err.Error(), "Cannot parse sample") {
			t.Fatalf("sample parse error = %v", err)
		}
		if errors.Is(err, ErrNotLogged) {
			t.Fatalf("invalid samples must not look like a session failure: %v", err)
		}
		if len(problems) != 0 {
			t.Fatalf("failed samples must not be reported: %v", problems)
		}
	})

	t.Run("missing samples", func(t *testing.T) {
		page := []byte(`<html><script>handle = "tester"</script><div class="problem-statement"></div></html>`)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Write(page)
		}))
		defer server.Close()

		cln := newDownloadTestClient(server)
		_, _, err := cln.Parse(Info{ProblemType: "contest", ContestID: "1136", ProblemID: "a", Dir: t.TempDir()})
		if err == nil || !strings.Contains(err.Error(), "Cannot parse sample with input 0 and output 0") {
			t.Fatalf("missing sample error = %v", err)
		}
	})
}

func TestDownloadRegressionCombinedReportsBothStages(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/contest/1136/problem/a" {
			w.Write(downloadProblemPage())
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "1136a_in1.txt"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "1136a_statement.md"), 0755); err != nil {
		t.Fatal(err)
	}
	cln := newDownloadTestClient(server)
	_, _, err := cln.ParseWithStatement(Info{ProblemType: "contest", ContestID: "1136", ProblemID: "a", Dir: dir})
	if err == nil {
		t.Fatal("expected both stage errors")
	}
	for _, want := range []string{
		"problem a samples", "1136a_in1.txt",
		"problem a statement", "1136a_statement.md",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("aggregated error missing %q: %v", want, err)
		}
	}
	if errors.Is(err, ErrNotLogged) {
		t.Fatalf("disk errors must not look like a session failure: %v", err)
	}
}

func TestDownloadRegressionConcurrencyIsBounded(t *testing.T) {
	ids := make([]string, 20)
	for i := range ids {
		ids[i] = string(rune('A' + i))
	}
	var active, peak int32
	track := func(delta int32) {
		current := atomic.AddInt32(&active, delta)
		for {
			old := atomic.LoadInt32(&peak)
			if current <= old || atomic.CompareAndSwapInt32(&peak, old, current) {
				return
			}
		}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/contest/1136" {
			w.Write(downloadContestPage(ids...))
			return
		}
		track(1)
		time.Sleep(20 * time.Millisecond)
		track(-1)
		w.Write(downloadProblemPage())
	}))
	defer server.Close()

	cln := newDownloadTestClient(server)
	problems, _, err := cln.ParseWithStatement(Info{ProblemType: "contest", ContestID: "1136", Dir: t.TempDir()})
	if err != nil {
		t.Fatalf("ParseWithStatement: %v", err)
	}
	if len(problems) != len(ids) {
		t.Fatalf("problems = %v, want %v", len(problems), len(ids))
	}
	for i, id := range ids {
		if problems[i] != id {
			t.Fatalf("problem order[%v] = %v, want %v", i, problems[i], id)
		}
	}
	if got := atomic.LoadInt32(&peak); got > int32(downloadConcurrency) {
		t.Fatalf("peak concurrent downloads = %v, want <= %v", got, downloadConcurrency)
	}
	if got := atomic.LoadInt32(&peak); got < 2 {
		t.Fatalf("downloads did not overlap: peak = %v", got)
	}
}

func TestDownloadRegressionAtomicWritesLeaveNoTempFiles(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/contest/1136/problem/a" {
			w.Write(downloadProblemPage())
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	dir := t.TempDir()
	cln := newDownloadTestClient(server)
	if _, _, err := cln.ParseWithStatement(Info{ProblemType: "contest", ContestID: "1136", ProblemID: "a", Dir: dir}); err != nil {
		t.Fatalf("ParseWithStatement: %v", err)
	}
	matches, err := filepath.Glob(filepath.Join(dir, ".*.tmp-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 0 {
		t.Fatalf("temporary files left behind: %v", matches)
	}
}

func TestDownloadRegressionAtomicWriteKeepsExistingFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("read-only directory permissions differ on Windows")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/contest/1136/problem/a" {
			w.Write(downloadProblemPage())
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	dir := t.TempDir()
	target := filepath.Join(dir, "1136a_statement.md")
	if err := os.WriteFile(target, []byte("previous statement\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0755)

	cln := newDownloadTestClient(server)
	err := cln.Statement(Info{ProblemType: "contest", ContestID: "1136", ProblemID: "a", Dir: dir})
	if err == nil || !strings.Contains(err.Error(), "1136a_statement.md") {
		t.Fatalf("write error = %v", err)
	}
	data, readErr := os.ReadFile(target)
	if readErr != nil {
		t.Fatalf("previous statement was removed: %v", readErr)
	}
	if string(data) != "previous statement\n" {
		t.Fatalf("previous statement changed: %q", data)
	}
}

func TestDownloadRegressionImageFallbackKeepsMarkdown(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\nfake-image")
	page := []byte(`<html><script>handle = "tester"</script>
<div class="problem-statement">
  <div class="header"><div class="title">A. Image</div></div>
  <div><p>See <img src="/img/a.png" alt="Figure"></p></div>
</div></html>`)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/contest/1136/problem/a":
			w.Write(page)
		case "/img/a.png":
			w.Header().Set("Content-Type", "image/png")
			w.Write(png)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	dir := t.TempDir()
	// A regular file where the assets folder should go makes every image save
	// fail; the statement must still be written with the remote URL.
	if err := os.WriteFile(filepath.Join(dir, "assets"), []byte("blocked"), 0644); err != nil {
		t.Fatal(err)
	}
	cln := newDownloadTestClient(server)
	if err := cln.Statement(Info{ProblemType: "contest", ContestID: "1136", ProblemID: "a", Dir: dir}); err != nil {
		t.Fatalf("Statement: %v", err)
	}
	statement := readFile(t, filepath.Join(dir, "1136a_statement.md"))
	if !strings.Contains(statement, "]("+server.URL+"/img/a.png)") {
		t.Fatalf("failed image should keep its absolute URL:\n%s", statement)
	}
	if strings.Contains(statement, "assets/") {
		t.Fatalf("no local image should be referenced:\n%s", statement)
	}
}

func TestDownloadRegressionDirectoryFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(downloadProblemPage())
	}))
	defer server.Close()

	root := t.TempDir()
	blocked := filepath.Join(root, "blocked")
	if err := os.WriteFile(blocked, []byte("file"), 0644); err != nil {
		t.Fatal(err)
	}
	cln := newDownloadTestClient(server)
	_, _, err := cln.Parse(Info{ProblemType: "contest", ContestID: "1136", ProblemID: "a", Dir: blocked})
	if err == nil || !strings.Contains(err.Error(), blocked) {
		t.Fatalf("directory error should name %v: %v", blocked, err)
	}
	if errors.Is(err, ErrNotLogged) {
		t.Fatalf("disk errors must not look like a session failure: %v", err)
	}
}

func TestDownloadRegressionAtomicWriteFollowsSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation needs extra privileges on Windows")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/contest/1136/problem/a" {
			w.Write(downloadProblemPage())
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	dir := t.TempDir()
	pool := t.TempDir()
	target := filepath.Join(pool, "pool.txt")
	if err := os.WriteFile(target, []byte("old\n"), 0644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "1136a_in1.txt")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("cannot create symlink: %v", err)
	}

	cln := newDownloadTestClient(server)
	if _, _, err := cln.Parse(Info{ProblemType: "contest", ContestID: "1136", ProblemID: "a", Dir: dir}); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	info, err := os.Lstat(link)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("the sample symlink was replaced: mode %v", info.Mode())
	}
	if got := readFile(t, target); got != "1 2\n" {
		t.Fatalf("link target = %q, want the sample written through it", got)
	}
}

func TestDownloadRegressionAtomicWriteRefusesReadOnlyTarget(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("read-only permissions differ on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root can write a read-only file")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/contest/1136/problem/a" {
			w.Write(downloadProblemPage())
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	dir := t.TempDir()
	target := filepath.Join(dir, "1136a_statement.md")
	if err := os.WriteFile(target, []byte("old statement\n"), 0444); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(target, 0644)

	cln := newDownloadTestClient(server)
	err := cln.Statement(Info{ProblemType: "contest", ContestID: "1136", ProblemID: "a", Dir: dir})
	if err == nil || !strings.Contains(err.Error(), "1136a_statement.md") {
		t.Fatalf("write error = %v", err)
	}
	if got := readFile(t, target); got != "old statement\n" {
		t.Fatalf("read-only statement was replaced: %q", got)
	}
}

func TestDownloadRegressionAtomicWriteKeepsTargetMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes are limited on Windows")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/contest/1136/problem/a" {
			w.Write(downloadProblemPage())
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	dir := t.TempDir()
	target := filepath.Join(dir, "1136a_statement.md")
	if err := os.WriteFile(target, []byte("old\n"), 0600); err != nil {
		t.Fatal(err)
	}

	cln := newDownloadTestClient(server)
	if err := cln.Statement(Info{ProblemType: "contest", ContestID: "1136", ProblemID: "a", Dir: dir}); err != nil {
		t.Fatalf("Statement: %v", err)
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0600 {
		t.Fatalf("statement mode = %o, want 600", got)
	}
}
