package cmd

import (
	"fmt"
	"io/ioutil"
	"os"
	"strings"

	"github.com/cys001x/cf-tool-x/client"
	"github.com/cys001x/cf-tool-x/config"
	"github.com/fatih/color"
)

// Submit command
func Submit() (err error) {
	cln := client.Instance
	cfg := config.Instance
	info := Args.Info
	lang := strings.TrimSpace(Args.Lang)
	langExplicit := lang != ""
	filename, index, err := getOneCodeOpt(Args.File, "", Args.Info.Path(), cfg.Template, langExplicit)
	if err != nil {
		return
	}

	bytes, err := ioutil.ReadFile(filename)
	if err != nil {
		return
	}
	fmt.Printf("submit file %s\n", filename)
	source := string(bytes)

	if !langExplicit {
		lang = cfg.Template[index].Lang
	}
	if err = cln.Submit(info, lang, langExplicit, source); err != nil {
		if err = loginAgain(cln, err); err == nil {
			err = cln.Submit(info, lang, langExplicit, source)
		}
	}
	if err != nil {
		return
	}
	if os.Getenv("CF_REPL_SUBMIT_VERDICT") == "1" {
		fmt.Println(replVerdictPrefix + cln.LastVerdict)
	}
	printFailedSubmissionTests(cln, info)
	recordSubmissionTimer(cln)
	return
}

// printFailedSubmissionTests pulls the judge details of the submission that
// just finished and prints the test cases it failed.
func printFailedSubmissionTests(cln *client.Client, info client.Info) {
	if cln.LastVerdict == "" || cln.LastVerdict == "OK" || cln.LastSubmission == nil {
		return
	}

	detail, err := cln.SubmissionDetail(*cln.LastSubmission)
	if err != nil {
		color.Yellow("Cannot fetch test details: %v", err)
		return
	}
	if detail.TestsError != nil {
		color.Yellow("Test details unavailable: %v", detail.TestsError)
		return
	}
	if detail.CompilationError {
		fmt.Printf("\n")
		printCompilationError(detail)
		return
	}
	printFailedTests(detail)

	dir, wdErr := os.Getwd()
	if wdErr != nil {
		return
	}
	prefix := ""
	if info.ProblemID != "" {
		prefix = info.FilePrefix(info.ProblemID)
	}
	saved, saveErr := saveFailedTestFiles(detail, dir, prefix)
	if saveErr != nil {
		color.Yellow("Cannot save test files: %v", saveErr)
		return
	}
	if len(saved) > 0 {
		color.Green("Saved failed tests: %v", strings.Join(saved, ", "))
	}
}
