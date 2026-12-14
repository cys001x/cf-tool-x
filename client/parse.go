package client

import (
	"errors"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

func findSample(body []byte) (input [][]byte, output [][]byte, err error) {
	irg := regexp.MustCompile(`class="input"[\s\S]*?<pre([^>]*)>([\s\S]*?)</pre>`)
	org := regexp.MustCompile(`class="output"[\s\S]*?<pre([^>]*)>([\s\S]*?)</pre>`)
	a := irg.FindAllSubmatch(body, -1)
	b := org.FindAllSubmatch(body, -1)
	if a == nil || b == nil || len(a) != len(b) {
		return nil, nil, fmt.Errorf("Cannot parse sample with input %v and output %v", len(a), len(b))
	}
	anyTag := regexp.MustCompile(`<[^>]*>`)
	multiNL := regexp.MustCompile(`\n+`)
	dataContent := regexp.MustCompile(`data-content="([\s\S]*?)"`)
	filter := func(attrs, src []byte) []byte {
		// Codeforces wraps every sample line in <div class="test-example-line">
		// and keeps the exact sample text in the pre tag's data-content
		// attribute. Prefer it: stripping tags would collapse blank lines that
		// are part of the sample.
		var s string
		if m := dataContent.FindSubmatch(attrs); m != nil {
			s = html.UnescapeString(string(m[1]))
		} else {
			src = anyTag.ReplaceAll(src, []byte("\n"))
			s = html.UnescapeString(string(src))
			s = multiNL.ReplaceAllString(s, "\n")
		}
		return []byte(strings.TrimSpace(s) + "\n")
	}
	for i := 0; i < len(a); i++ {
		input = append(input, filter(a[i][1], a[i][2]))
		output = append(output, filter(b[i][1], b[i][2]))
	}
	return
}

// writeSamples writes the sample inputs and outputs found in body into path.
// Files are named "<prefix>_inK.txt" and "<prefix>_ansK.txt"; an empty prefix
// falls back to the old "inK.txt" / "ansK.txt" names. Every write is attempted
// so one broken file does not hide the others; failures keep the file path and
// the underlying error.
func writeSamples(body []byte, path, prefix string, mu *sync.Mutex) (samples int, standardIO bool, err error) {
	input, output, err := findSample(body)
	if err != nil {
		return
	}

	standardIO = true
	// The class attribute gained an extra modifier ("input-file input-standard"),
	// so match the prefix instead of the exact old attribute value.
	stdIO := regexp.MustCompile(`class="input-file[^"]*"[\s\S]*?standard input`)
	stdOut := regexp.MustCompile(`class="output-file[^"]*"[\s\S]*?standard output`)
	if !(stdIO.Match(body) && stdOut.Match(body)) {
		standardIO = false
	}

	var errs []error
	for i := 0; i < len(input); i++ {
		fileIn := filepath.Join(path, PrefixedName(prefix, fmt.Sprintf("in%v.txt", i+1)))
		fileOut := filepath.Join(path, PrefixedName(prefix, fmt.Sprintf("ans%v.txt", i+1)))
		if e := os.WriteFile(fileIn, input[i], 0644); e != nil {
			errs = append(errs, fmt.Errorf("write %v: %w", fileIn, e))
		}
		if e := os.WriteFile(fileOut, output[i], 0644); e != nil {
			errs = append(errs, fmt.Errorf("write %v: %w", fileOut, e))
		}
	}
	return len(input), standardIO, errors.Join(errs...)
}

// ParseProblem parses a single problem page into path. mu can be nil. prefix is
// used in the sample file names, see writeSamples.
func (c *Client) ParseProblem(URL, path, prefix string, mu *sync.Mutex) (samples int, standardIO bool, err error) {
	body, err := fetchBody(c.client, URL)
	if err != nil {
		return
	}

	if _, err = findHandle(body); err != nil {
		return
	}

	return writeSamples(body, path, prefix, mu)
}
