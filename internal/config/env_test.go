package config

import "testing"

func TestLoadAPIKey(t *testing.T) {
	for name, content := range map[string]string{
		"plain":          "ANTHROPIC_API_KEY=test-key\n",
		"quoted":         "# comment\r\nOTHER=1\r\nANTHROPIC_API_KEY = \"test-key\"\r\n",
		"with UTF-8 BOM": "\ufeffANTHROPIC_API_KEY=test-key",
	} {
		t.Run(name, func(t *testing.T) {
			got, err := LoadAPIKey(write(t, ".env", content))
			if err != nil || got != "test-key" {
				t.Errorf("got %q, %v", got, err)
			}
		})
	}
	for name, content := range map[string]string{
		"empty value": "ANTHROPIC_API_KEY=\n",
		"commented":   "#ANTHROPIC_API_KEY=test-key\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := LoadAPIKey(write(t, ".env", content)); err == nil {
				t.Error("expected an error")
			}
		})
	}
}
