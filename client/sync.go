package client

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/fatih/color"
)

// SyncedProblem describes one problem handled by Sync.
type SyncedProblem struct {
	ID         string
	Path       string
	Samples    int
	StandardIO bool
}

// LatestSubmission is the newest submission of one problem.
type LatestSubmission struct {
	ID   uint64
	Lang string
	Ext  string
	URL  string
}

// problemDir returns the folder that stores one problem's files. A Dir set by
// a practice specifier already names the problem folder; otherwise the folder
// is the contest path joined with the lower-case problem id.
func problemDir(dir, contestPath, problemID string) string {
	if dir != "" {
		return dir
	}
	return filepath.Join(contestPath, strings.ToLower(problemID))
}

// Sync downloads samples and statements for the problems described by info and
// returns the newest submission of every problem. Downloads reuse the same
// per-problem page as parse/statement/race; per-problem failures are returned
// as an aggregated error after every problem was attempted. The newest
// submission map is empty when the account has no submissions or the problem
// type does not expose them (acmsguru).
func (c *Client) Sync(info Info) (problems []SyncedProblem, latest map[string]LatestSubmission, err error) {
	color.Cyan("Sync " + info.Hint())

	results, downloadErr := c.downloadWithTitle(info, downloadBoth, "")
	if results == nil {
		return nil, nil, downloadErr
	}
	problems = make([]SyncedProblem, len(results))
	for i, r := range results {
		problems[i] = SyncedProblem{ID: r.ID, Path: r.Path, Samples: r.Samples, StandardIO: r.StandardIO}
	}

	if latest, err = c.latestSubmissions(info); err != nil {
		return nil, nil, err
	}
	return problems, latest, downloadErr
}

// latestSubmissions returns the newest submission of every problem of the
// contest described by info. The "my submissions" page lists newest first, so
// the first submission seen for a problem wins. An empty list is normal; real
// query and parse errors are returned.
func (c *Client) latestSubmissions(info Info) (map[string]LatestSubmission, error) {
	latest := map[string]LatestSubmission{}

	URL, err := info.MySubmissionURL(c.host)
	if err != nil {
		// Problem types without a submission list (acmsguru) are not an error.
		return latest, nil
	}

	submissions, err := c.getSubmissions(URL, -1)
	if err != nil {
		if errors.Is(err, ErrNoSubmission) {
			// No submissions yet is a normal state, not a failure.
			return latest, nil
		}
		return nil, err
	}

	for _, submission := range submissions {
		problemID := submission.ParseProblemIndex()
		if problemID == "" {
			continue
		}
		if _, ok := latest[problemID]; ok {
			continue
		}
		ref := LatestSubmission{ID: submission.id, Lang: submission.lang}
		ref.Ext, _ = LanguageExt(submission.lang)

		subInfo := info
		subInfo.ProblemID = problemID
		subInfo.SubmissionID = fmt.Sprintf("%v", submission.id)
		if submissionURL, e := subInfo.SubmissionURL(c.host); e == nil {
			ref.URL = submissionURL
		}
		latest[problemID] = ref
	}
	return latest, nil
}
