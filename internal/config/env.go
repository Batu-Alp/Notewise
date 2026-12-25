package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
)

// APIKeyName is the variable in .env that holds the Anthropic API key.
const APIKeyName = "ANTHROPIC_API_KEY"

// LoadAPIKey reads the Anthropic API key from an .env file. The key is not
// placed in the environment, so child processes never see it.
func LoadAPIKey(path string) (string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("%s not found: copy .env.example to %s and add your API key", path, path)
	}
	if err != nil {
		return "", err
	}
	for line := range strings.Lines(strings.TrimPrefix(string(data), "\ufeff")) {
		name, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if ok && strings.TrimSpace(name) == APIKeyName {
			if key := strings.Trim(strings.TrimSpace(value), `"'`); key != "" {
				return key, nil
			}
		}
	}
	return "", fmt.Errorf("%s is empty in %s", APIKeyName, path)
}
