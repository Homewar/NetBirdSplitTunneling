package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const javaRuleName = "Java (java.exe / javaw.exe)"

// Драйверу нужны точные пути. Связываем только два штатных запускаемых
// файла из bin одного Java runtime, чей корень содержит файл release.
func javaCompanion(path string) string {
	var name string
	switch strings.ToLower(filepath.Base(path)) {
	case "java.exe":
		name = "javaw.exe"
	case "javaw.exe":
		name = "java.exe"
	default:
		return ""
	}
	bin := filepath.Dir(path)
	if !strings.EqualFold(filepath.Base(bin), "bin") {
		return ""
	}
	if info, err := os.Stat(filepath.Join(filepath.Dir(bin), "release")); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	return filepath.Join(bin, name)
}

func rulePaths(path string) ([]string, error) {
	result := []string{path}
	companion := javaCompanion(path)
	if companion == "" {
		return result, nil
	}
	resolved, err := Canonical(companion)
	if errors.Is(err, os.ErrNotExist) {
		return result, nil
	}
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(resolved, companion) {
		return nil, fmt.Errorf("второй EXE Java указывает за пределы своего пути: %s", companion)
	}
	return append(result, resolved), nil
}

func (p *Profile) mergeJavaRules() {
	byPath := make(map[string]int)
	rules := p.Applications[:0]
	for _, rule := range p.Applications {
		companion := javaCompanion(rule.Path)
		if companion != "" {
			rule.Name = javaRuleName
			if i, ok := byPath[strings.ToLower(companion)]; ok {
				rules[i].Enabled = rules[i].Enabled || rule.Enabled
				continue
			}
			byPath[strings.ToLower(rule.Path)] = len(rules)
		}
		rules = append(rules, rule)
	}
	p.Applications = rules
}
