package config

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func readDoc(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile("../../docs/" + path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(data), "\r\n", "\n")
}

func TestDefaultConfigInTheReference(t *testing.T) {
	if !strings.Contains(readDoc(t, "reference/configuration.md"), "```yaml\n"+DefaultYAML+"```\n") {
		t.Error("the default config in docs/reference/configuration.md differs from DefaultYAML")
	}
}

// Users copy these examples: they must load.
func TestExamplesInTheDocs(t *testing.T) {
	const providers = "providers: {anthropic: {type: anthropic}, work: {type: openai, base_url: https://example.com/v1}}\n"
	block := regexp.MustCompile("(?ms)^ *```yaml\n(.*?)^ *```$")
	for path, prefix := range map[string]string{
		"how-to/use-other-providers.md": "", // complete configs
		"how-to/write-good-actions.md":  providers,
	} {
		examples := block.FindAllStringSubmatch(readDoc(t, path), -1)
		if len(examples) == 0 {
			t.Errorf("%s: no examples", path)
		}
		for i, e := range examples {
			c, err := Parse([]byte(prefix + e[1]))
			if err != nil {
				t.Errorf("%s, example %d: %v", path, i+1, err)
			} else if len(c.Actions) == 0 {
				t.Errorf("%s, example %d: no actions", path, i+1)
			}
		}
	}
}
