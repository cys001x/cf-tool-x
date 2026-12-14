package client

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const emptySubmissionsPage = `<html><head><script>handle = "tester"</script>
<meta name="utc_offset" content="+03:00"></head><body></body></html>`

func TestDownloadRegressionSyncPartialFailure(t *testing.T) {
	counter := newRequestCounter()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		counter.inc(r.URL.Path)
		switch r.URL.Path {
		case "/contest/1136":
			w.Write(downloadContestPage("A", "B"))
		case "/contest/1136/problem/A":
			w.Write(downloadProblemPage())
		case "/contest/1136/problem/B":
			http.Error(w, "exploded", http.StatusInternalServerError)
		case "/contest/1136/my":
			w.Write([]byte(emptySubmissionsPage))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	dir := t.TempDir()
	cln := newDownloadTestClient(server)
	problems, latest, err := cln.Sync(Info{ProblemType: "contest", ContestID: "1136", Dir: dir})
	if err == nil || !strings.Contains(err.Error(), "problem B") {
		t.Fatalf("Sync error = %v, want the failed problem B", err)
	}
	if errors.Is(err, ErrNotLogged) {
		t.Fatalf("HTTP errors must not look like a session failure: %v", err)
	}
	if len(problems) != 2 || problems[0].ID != "A" || problems[1].ID != "B" {
		t.Fatalf("problems = %+v", problems)
	}
	if problems[0].Samples != 1 || !problems[0].StandardIO {
		t.Fatalf("A samples = %v, standard = %v", problems[0].Samples, problems[0].StandardIO)
	}
	if problems[1].Samples != 0 {
		t.Fatalf("B samples = %v, want 0", problems[1].Samples)
	}
	if len(latest) != 0 {
		t.Fatalf("empty submission list should produce no latest entries: %v", latest)
	}
	for _, name := range []string{"1136a_in1.txt", "1136a_statement.md"} {
		if _, statErr := os.Stat(filepath.Join(dir, name)); statErr != nil {
			t.Errorf("%v: %v", name, statErr)
		}
	}
	if _, statErr := os.Stat(filepath.Join(dir, "1136b_in1.txt")); !os.IsNotExist(statErr) {
		t.Fatalf("failed problem must not leave samples: %v", statErr)
	}
	for path, want := range map[string]int{
		"/contest/1136":           1,
		"/contest/1136/problem/A": 1,
		"/contest/1136/problem/B": 1,
		"/contest/1136/my":        1,
	} {
		if got := counter.get(path); got != want {
			t.Errorf("requests to %v = %v, want %v", path, got, want)
		}
	}
}

func TestDownloadRegressionSyncNoSubmissionsIsNotAnError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/contest/1136":
			w.Write(downloadContestPage("A"))
		case "/contest/1136/problem/A":
			w.Write(downloadProblemPage())
		case "/contest/1136/my":
			w.Write([]byte(emptySubmissionsPage))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	cln := newDownloadTestClient(server)
	problems, latest, err := cln.Sync(Info{ProblemType: "contest", ContestID: "1136", Dir: t.TempDir()})
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if len(problems) != 1 || problems[0].ID != "A" {
		t.Fatalf("problems = %+v", problems)
	}
	if len(latest) != 0 {
		t.Fatalf("latest = %v, want empty", latest)
	}
}

func TestDownloadRegressionSyncSubmissionQueryErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/contest/1136":
			w.Write(downloadContestPage("A"))
		case "/contest/1136/problem/A":
			w.Write(downloadProblemPage())
		case "/contest/1136/my":
			http.Error(w, "rejected", http.StatusInternalServerError)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	cln := newDownloadTestClient(server)
	problems, latest, err := cln.Sync(Info{ProblemType: "contest", ContestID: "1136", Dir: t.TempDir()})
	if err == nil {
		t.Fatal("a rejected submission query must be reported")
	}
	var statusErr *HTTPStatusError
	if !errors.As(err, &statusErr) || statusErr.URL != server.URL+"/contest/1136/my" {
		t.Fatalf("submission query error = %v", err)
	}
	if problems != nil || latest != nil {
		t.Fatalf("failed query should not return partial state: %+v, %v", problems, latest)
	}
}

func TestDownloadRegressionSyncUnparsableSubmissionList(t *testing.T) {
	page := `<html><head><script>handle = "tester"</script>
<meta name="utc_offset" content="+03:00"></head><body><table>
<tr data-submission-id="123"><td class="renamed-cell">A</td></tr>
</table></body></html>`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/contest/1136":
			w.Write(downloadContestPage("A"))
		case "/contest/1136/problem/A":
			w.Write(downloadProblemPage())
		case "/contest/1136/my":
			w.Write([]byte(page))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	cln := newDownloadTestClient(server)
	problems, latest, err := cln.Sync(Info{ProblemType: "contest", ContestID: "1136", Dir: t.TempDir()})
	if err == nil || !strings.Contains(err.Error(), "Cannot parse") {
		t.Fatalf("unparsable submission rows must be reported, got %v", err)
	}
	if problems != nil || latest != nil {
		t.Fatalf("failed query should not return partial state: %+v, %v", problems, latest)
	}
}
