package client

import (
	"errors"
	"fmt"
	"html"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/cys001x/cf-tool-x/util"

	"github.com/fatih/color"
	"golang.org/x/term"
)

// LangOption is one language offered by the submit page of a contest.
type LangOption struct {
	ID   string
	Name string
}

var langSelectReg = regexp.MustCompile(`<select[^>]*name="programTypeId"[\s\S]*?</select>`)
var langOptionReg = regexp.MustCompile(`<option value="(\d+)"[\s\S]*?>([\s\S]*?)</option>`)

// findLanguageOptions returns the languages the contest accepts. A contest
// that restricts languages (Kotlin Heroes, for example) offers only those, so
// the template language may be missing.
func findLanguageOptions(body []byte) (options []LangOption) {
	block := langSelectReg.Find(body)
	if block == nil {
		return nil
	}
	for _, m := range langOptionReg.FindAllSubmatch(block, -1) {
		name := strings.TrimSpace(html.UnescapeString(string(m[2])))
		if name == "" {
			continue
		}
		options = append(options, LangOption{ID: string(m[1]), Name: name})
	}
	return
}

func langName(id string) string {
	if name, ok := Langs[id]; ok {
		return name
	}
	return "unknown language"
}

func languageIDs(options []LangOption) (ids []string) {
	for _, option := range options {
		ids = append(ids, option.ID+" "+option.Name)
	}
	return
}

// resolveLanguage checks the template language against the contest's language
// list. With an explicit choice it fails when the id is not offered; otherwise
// an interactive terminal gets a picker and a background job gets an error
// that lists the available ids.
func resolveLanguage(body []byte, langID string, explicit bool) (string, error) {
	options := findLanguageOptions(body)
	if len(options) == 0 {
		return langID, nil
	}
	offered := false
	for _, option := range options {
		if option.ID == langID {
			offered = true
			break
		}
	}
	if offered {
		return langID, nil
	}

	if !explicit && term.IsTerminal(int(os.Stdin.Fd())) {
		color.Yellow("Language %v (%v) is not offered for this contest.", langID, langName(langID))
		for i, option := range options {
			fmt.Printf("%3v: %v %v\n", i, option.ID, option.Name)
		}
		return options[util.ChooseIndex(len(options))].ID, nil
	}

	return "", fmt.Errorf("Language %v (%v) is not offered for this contest. Available: %v. Choose one with -l <id>",
		langID, langName(langID), strings.Join(languageIDs(options), ", "))
}

func findErrorMessage(body []byte) (string, error) {
	reg := regexp.MustCompile(`error[a-zA-Z_\-\ ]*">(.*?)</span>`)
	tmp := reg.FindSubmatch(body)
	if tmp == nil {
		return "", errors.New("Cannot find error")
	}
	return string(tmp[1]), nil
}

// Submit submit (block while pending)
func (c *Client) Submit(info Info, langID string, langExplicit bool, source string) (err error) {
	color.Cyan("Submit " + info.Hint())

	URL, err := info.SubmitURL(c.host)
	if err != nil {
		return
	}

	body, err := util.GetBody(c.client, URL)
	if err != nil {
		return
	}

	handle, err := findHandle(body)
	if err != nil {
		return
	}

	fmt.Printf("Current user: %v\n", handle)

	if langID, err = resolveLanguage(body, langID, langExplicit); err != nil {
		return
	}

	csrf, err := findCsrf(body)
	if err != nil {
		return
	}

	body, err = util.PostBody(c.client, fmt.Sprintf("%v?csrf_token=%v", URL, csrf), url.Values{
		"csrf_token":            {csrf},
		"ftaa":                  {c.Ftaa},
		"bfaa":                  {c.Bfaa},
		"action":                {"submitSolutionFormSubmitted"},
		"submittedProblemIndex": {info.ProblemID},
		"programTypeId":         {langID},
		"contestId":             {info.ContestID},
		"source":                {source},
		"tabSize":               {"4"},
		"_tta":                  {"594"},
		"sourceCodeConfirmed":   {"true"},
	})
	if err != nil {
		return
	}

	errMsg, err := findErrorMessage(body)
	if err == nil {
		return errors.New(errMsg)
	}

	msg, err := findMessage(body)
	if err != nil {
		return errors.New("Submit failed")
	}
	if !strings.Contains(msg, "submitted successfully") {
		return errors.New(msg)
	}

	color.Green("Submitted")

	// Fetch the new submission id right away so the link can be printed before
	// the verdict finishes, instead of after the watch loop.
	if id, idErr := c.submissionIDAfterSubmit(info); idErr == nil {
		info.SubmissionID = id
		if link, linkErr := info.SubmissionURL(c.host); linkErr == nil {
			color.Green("Submission link: %v", link)
		}
	}

	submissions, err := c.WatchSubmission(info, 1, true)
	if err != nil {
		return
	}

	info.SubmissionID = submissions[0].ParseID()
	c.Handle = handle
	c.LastSubmission = &info
	c.LastVerdict = submissions[0].verdict
	return c.save()
}

// submissionIDAfterSubmit polls the "my submissions" page until it shows an id
// different from the previously stored one, so a submit prints the new link
// without waiting for the judge.
func (c *Client) submissionIDAfterSubmit(info Info) (string, error) {
	URL, err := info.MySubmissionURL(c.host)
	if err != nil {
		return "", err
	}

	previous := ""
	if c.LastSubmission != nil && c.LastSubmission.ContestID == info.ContestID {
		previous = c.LastSubmission.SubmissionID
	}

	for i := 0; i < 6; i++ {
		submissions, err := c.getSubmissions(URL, 1)
		if err == nil && len(submissions) > 0 {
			id := submissions[0].ParseID()
			if id != "" && id != previous {
				return id, nil
			}
		}
		time.Sleep(500 * time.Millisecond)
	}

	return "", errors.New("Cannot find the new submission")
}
