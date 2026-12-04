package extract

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/muratcanozdemir/grease/internal/llm"
	"github.com/muratcanozdemir/grease/internal/types"
)

// llama.cpp ends a GBNF rule at a newline unless it is inside parentheses, so
// outside them every line must start a rule.
func TestGrammar_NoRuleSpansBareLines(t *testing.T) {
	depth := 0
	for line := range strings.SplitSeq(Grammar(), "\n") {
		if depth == 0 && strings.TrimSpace(line) != "" && !strings.Contains(line, "::=") {
			t.Errorf("line continues a rule outside parentheses: %q", line)
		}
		inString, inClass := false, false
		for i := 0; i < len(line); i++ {
			switch c := line[i]; {
			case c == '\\':
				i++
			case inString:
				inString = c != '"'
			case inClass:
				inClass = c != ']'
			case c == '"':
				inString = true
			case c == '[':
				inClass = true
			case c == '(':
				depth++
			case c == ')':
				depth--
			}
		}
	}
}

// Only a real server can say whether it accepts the grammar. Opt in with
// GREASE_LLAMA_URL=http://127.0.0.1:8080 go test ./internal/extract/
func TestExtract_RealServer(t *testing.T) {
	url := os.Getenv("GREASE_LLAMA_URL")
	if url == "" {
		t.Skip("GREASE_LLAMA_URL not set")
	}
	ext, err := New(llm.NewLlamaCpp(url)).Extract(context.Background(),
		"Acme is hiring a Senior Platform Engineer to run Kubernetes and write Go.")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%+v", ext)
}

func TestGrammar_DepartmentLiteralsIncludeJSONQuotes(t *testing.T) {
	for _, d := range types.AllDepartments {
		if want := `"\"` + string(d) + `\""`; !strings.Contains(Grammar(), want) {
			t.Errorf("grammar lacks %s", want)
		}
	}
}
