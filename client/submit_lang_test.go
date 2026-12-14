package client

import (
	"strings"
	"testing"
)

const submitPageWithKotlin = `<html><body>
<select name="submittedProblemIndex"><option value="">Choose problem</option>
<option value="A">A - 1-3-5</option></select>
<select style="width: 300px;" name="programTypeId">
	<option value="83">Kotlin 1.7.20</option>
	<option value="88">Kotlin 1.9.21</option>
</select>
</body></html>`

func TestFindLanguageOptions(t *testing.T) {
	options := findLanguageOptions([]byte(submitPageWithKotlin))
	if len(options) != 2 || options[0].ID != "83" || options[0].Name != "Kotlin 1.7.20" {
		t.Fatalf("options = %#v", options)
	}
	if got := findLanguageOptions([]byte(`<html>no select</html>`)); got != nil {
		t.Fatalf("options without a select = %#v", got)
	}
}

func TestResolveLanguage(t *testing.T) {
	body := []byte(submitPageWithKotlin)

	if got, err := resolveLanguage(body, "88", false); err != nil || got != "88" {
		t.Fatalf("offered language = %q, %v", got, err)
	}

	// stdin of a test process is not a terminal, so no picker runs.
	_, err := resolveLanguage(body, "89", false)
	if err == nil || !strings.Contains(err.Error(), "83 Kotlin 1.7.20") {
		t.Fatalf("missing language error = %v", err)
	}
	if !strings.Contains(err.Error(), "-l <id>") {
		t.Fatalf("error must point at -l: %v", err)
	}

	if _, err := resolveLanguage(body, "89", true); err == nil {
		t.Fatal("an explicit missing language must fail")
	}

	// Pages without a language select keep the template language.
	if got, err := resolveLanguage([]byte(`<html></html>`), "89", true); err != nil || got != "89" {
		t.Fatalf("page without select = %q, %v", got, err)
	}
}
