package speech

import (
	"cmp"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

//go:embed pronunciation.tr.txt
var turkishPronunciation []byte

// pronunciation returns the user's list for a language. The Turkish one is
// created from the list in the program, so that the user can change it.
func pronunciation(dir, language string) (string, error) {
	path := filepath.Join(dir, "pronunciation."+language+".txt")
	list, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		if language != "tr" {
			return "", nil
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
		list, err = turkishPronunciation, os.WriteFile(path, turkishPronunciation, 0o644)
	}
	return string(list), err
}

// respell replaces whole words, in upper or lower case, by their spelling in
// the list. Longer terms go first.
func respell(text, list string) (string, error) {
	spelling := map[string]string{}
	var terms []string
	for i, line := range strings.Split(strings.TrimPrefix(list, "\ufeff"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}
		term, spoken, ok := strings.Cut(line, "=")
		term, spoken = strings.TrimSpace(term), strings.TrimSpace(spoken)
		if !ok || term == "" || spoken == "" {
			return "", fmt.Errorf("pronunciation list, line %d: write it as term = spelling", i+1)
		}
		spelling[strings.ToLower(term)] = spoken
		terms = append(terms, regexp.QuoteMeta(term))
	}
	if len(terms) == 0 {
		return text, nil
	}
	slices.SortFunc(terms, func(a, b string) int { return cmp.Compare(len(b), len(a)) })
	// \b only knows ASCII letters, so the borders are checked below.
	pattern, err := regexp.Compile("(?i)" + `[\pL\pN_]*?(?:` + strings.Join(terms, "|") + `)[\pL\pN_]*`)
	if err != nil {
		return "", err
	}
	return pattern.ReplaceAllStringFunc(text, func(word string) string {
		if spoken, ok := spelling[strings.ToLower(word)]; ok {
			return spoken
		}
		return word
	}), nil
}
