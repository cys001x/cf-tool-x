package client

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"github.com/fatih/color"
	ansi "github.com/k0kubun/go-ansi"
)

// downloadMode selects which artifacts one download run produces.
type downloadMode uint8

const (
	downloadSamples downloadMode = 1 << iota
	downloadStatement
	downloadBoth = downloadSamples | downloadStatement
)

// downloadConcurrency bounds simultaneous problem downloads so a large
// contest does not burst Codeforces with requests.
const downloadConcurrency = 8

// HTTPStatusError reports a non-2xx response while fetching a page. It keeps
// both the URL and the HTTP status so download failures stay diagnosable.
type HTTPStatusError struct {
	URL        string
	StatusCode int
	Status     string
}

func (e *HTTPStatusError) Error() string {
	status := e.Status
	if status == "" {
		status = fmt.Sprintf("%d", e.StatusCode)
	}
	return fmt.Sprintf("%v returned HTTP %v", e.URL, status)
}

// fetchBody GETs URL and rejects non-2xx responses. The body is always closed;
// transport and read errors keep their original cause through %w.
func fetchBody(client *http.Client, URL string) ([]byte, error) {
	resp, err := client.Get(URL)
	if err != nil {
		return nil, fmt.Errorf("GET %v: %w", URL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, &HTTPStatusError{URL: URL, StatusCode: resp.StatusCode, Status: resp.Status}
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read %v: %w", URL, err)
	}
	return body, nil
}

// ProblemDownload is the per-problem outcome of one download run. Every
// goroutine writes only its own slot, so the result order always matches the
// problem order even when some problems fail.
type ProblemDownload struct {
	ID           string
	Path         string
	Samples      int
	StandardIO   bool
	FetchErr     error
	SampleErr    error
	StatementErr error
}

// SamplesOK reports whether every sample file of the problem was saved.
func (p ProblemDownload) SamplesOK() bool { return p.FetchErr == nil && p.SampleErr == nil }

// StatementOK reports whether the statement markdown was written.
func (p ProblemDownload) StatementOK() bool {
	return p.FetchErr == nil && p.StatementErr == nil
}

// downloadStageError attaches the problem id and the failed stage to a
// download error.
type downloadStageError struct {
	ID    string
	Stage string
	Err   error
}

func (e *downloadStageError) Error() string {
	return fmt.Sprintf("problem %v %v: %v", e.ID, e.Stage, e.Err)
}

func (e *downloadStageError) Unwrap() error { return e.Err }

func aggregateDownloadErrors(results []ProblemDownload, mode downloadMode) error {
	var errs []error
	for _, r := range results {
		if r.FetchErr != nil {
			// A fetch failure covers every artifact of the problem.
			errs = append(errs, &downloadStageError{ID: r.ID, Stage: "download", Err: r.FetchErr})
			continue
		}
		if mode&downloadSamples != 0 && r.SampleErr != nil {
			errs = append(errs, &downloadStageError{ID: r.ID, Stage: "samples", Err: r.SampleErr})
		}
		if mode&downloadStatement != 0 && r.StatementErr != nil {
			errs = append(errs, &downloadStageError{ID: r.ID, Stage: "statement", Err: r.StatementErr})
		}
	}
	if len(errs) == 0 {
		return nil
	}
	return errors.Join(errs...)
}

func downloadTitle(mode downloadMode) string {
	switch mode {
	case downloadSamples:
		return "Parse "
	case downloadStatement:
		return "Fetch statement "
	default:
		return "Parse and fetch statement "
	}
}

// download fetches every problem page once per run and derives the requested
// artifacts from the same bytes. Problems run concurrently, bounded by
// downloadConcurrency; results keep the list order and failures are summarized
// after every problem finished.
func (c *Client) download(info Info, mode downloadMode) ([]ProblemDownload, error) {
	return c.downloadWithTitle(info, mode, downloadTitle(mode))
}

// downloadWithTitle is download with a caller-chosen announcement, or none.
func (c *Client) downloadWithTitle(info Info, mode downloadMode, title string) ([]ProblemDownload, error) {
	if title != "" {
		color.Cyan(title + info.Hint())
	}

	urlInfo := info
	urlInfo.ProblemID = "%v"
	urlFormatter, err := urlInfo.ProblemURL(c.host)
	if err != nil {
		return nil, err
	}

	listInfo := info
	listInfo.ProblemID = ""
	var problems []string
	if info.ProblemID == "" {
		statics, err := c.Statis(listInfo)
		if err != nil {
			return nil, err
		}
		problems = make([]string, len(statics))
		for i, problem := range statics {
			problems[i] = problem.ID
		}
	} else {
		problems = []string{info.ProblemID}
	}

	contestPath := listInfo.Path()
	if mode&downloadSamples != 0 {
		ansi.Printf(color.CyanString("The problem(s) will be saved to %v\n"), color.GreenString(contestPath))
	}

	// A custom file name is shared by every problem, so it can only name one
	// statement. Reject the collision before a single page is written.
	if mode&downloadStatement != 0 && info.Dir != "" && info.File != "" && len(problems) > 1 {
		return nil, fmt.Errorf("%d problems would all write the statement %v; run one problem at a time or drop --file", len(problems), filepath.Join(info.Dir, info.File))
	}
	statementFile := ""
	if info.Dir != "" && info.File != "" {
		statementFile = info.File
	}

	results := make([]ProblemDownload, len(problems))
	mu := sync.Mutex{}
	sem := make(chan struct{}, downloadConcurrency)
	wg := sync.WaitGroup{}
	wg.Add(len(problems))
	for i, problemID := range problems {
		results[i].ID = problemID
		results[i].Path = problemDir(info.Dir, contestPath, problemID)
		go func(r *ProblemDownload) {
			defer wg.Done()
			c.downloadProblem(r, info, urlFormatter, statementFile, mode, sem, &mu)
		}(&results[i])
	}
	wg.Wait()

	return results, aggregateDownloadErrors(results, mode)
}

func (c *Client) downloadProblem(r *ProblemDownload, info Info, urlFormatter, statementFile string, mode downloadMode, sem chan struct{}, mu *sync.Mutex) {
	mu.Lock()
	fmt.Printf("Downloading %v\n", r.ID)
	mu.Unlock()

	if err := os.MkdirAll(r.Path, os.ModePerm); err != nil {
		r.FetchErr = fmt.Errorf("create %v: %w", r.Path, err)
		mu.Lock()
		color.Red("Failed %v: %v", r.ID, r.FetchErr)
		mu.Unlock()
		return
	}

	URL := fmt.Sprintf(urlFormatter, r.ID)
	// Only page fetches count against the concurrency bound. Rendering can
	// still download images, and holding a slot for a slow image host would
	// block page fetches of the remaining problems.
	sem <- struct{}{}
	body, err := fetchBody(c.client, URL)
	<-sem
	if err != nil {
		r.FetchErr = err
		mu.Lock()
		color.Red("Failed %v: %v", r.ID, err)
		mu.Unlock()
		return
	}
	if _, err = findHandle(body); err != nil {
		r.FetchErr = fmt.Errorf("%v: %w", URL, err)
		mu.Lock()
		color.Red("Failed %v: %v", r.ID, r.FetchErr)
		mu.Unlock()
		return
	}

	prefix := info.FilePrefix(r.ID)
	if mode&downloadSamples != 0 {
		samples, standardIO, err := writeSamples(body, r.Path, prefix, mu)
		r.Samples, r.StandardIO = samples, standardIO
		mu.Lock()
		if err != nil {
			r.SampleErr = err
			color.Red("Failed %v samples: %v", r.ID, err)
		} else {
			warn := ""
			if !standardIO {
				warn = " " + color.YellowString("Non standard input output format.")
			}
			ansi.Printf("%v%v\n", color.GreenString("Parsed %v with %v samples.", r.ID, samples), warn)
		}
		mu.Unlock()
	}

	if mode&downloadStatement != 0 {
		fileName := statementFile
		if fileName == "" {
			fileName = PrefixedName(prefix, "statement.md")
		}
		err := c.writeProblemContentToMdFile(body, URL, r.Path, fileName)
		mu.Lock()
		if err != nil {
			r.StatementErr = err
			color.Red("Failed %v statement: %v", r.ID, err)
		} else {
			color.Green("Fetched statement for %v -> %v/%v", URL, r.Path, fileName)
		}
		mu.Unlock()
	}
}

// Parse downloads the samples of every problem described by info. The returned
// ids and paths are a one-to-one list of the problems whose samples were fully
// saved, in the original problem order, even when some problems failed.
func (c *Client) Parse(info Info) (problems []string, paths []string, err error) {
	results, err := c.download(info, downloadSamples)
	for _, r := range results {
		if r.SamplesOK() {
			problems = append(problems, r.ID)
			paths = append(paths, r.Path)
		}
	}
	return
}

// ParseWithStatement downloads samples and statement from a single page fetch
// per problem. The returned ids and paths list the problems whose samples were
// fully saved, which is what template generation must use.
func (c *Client) ParseWithStatement(info Info) (problems []string, paths []string, err error) {
	results, err := c.download(info, downloadBoth)
	for _, r := range results {
		if r.SamplesOK() {
			problems = append(problems, r.ID)
			paths = append(paths, r.Path)
		}
	}
	return
}
