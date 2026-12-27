// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package bundle

import (
	"fmt"
	"os"
	"path"
	"regexp"
	"strings"

	"github.com/Artexis10/endstate/go-engine/internal/config"
	"github.com/Artexis10/endstate/go-engine/internal/modules"
)

// secretPattern is one secrets.files pattern, ready to compare: with the values of its
// variables, in small letters and with slashes.
type secretPattern struct {
	text string
	// parts are the literal texts around "**".
	parts []string
	// names are the names of a pattern with a wildcard, with "**" for all that lies below.
	names []string
}

type secretPatterns []secretPattern

// expandSecretPatterns gives the secrets that name files, with the values of their variables. The
// values of instance are literal text: a variable in them stays as it is.
func expandSecretPatterns(patterns []string, instance modules.ConfigInstance) ([]string, error) {
	values := map[string]string{"${instance.root}": instance.Root, "${instance.version}": instance.Version.Raw, "${instance.id}": instance.ID}
	var expanded []string
	for _, pattern := range filesystemSecretPatterns(patterns) {
		if token := unknownVariable(pattern); token != "" {
			return nil, &secretVariableError{fmt.Sprintf("the secret %s has the unknown variable %s", pattern, token)}
		}
		text, rest := "", pattern
		for _, token := range instanceVariable.FindAllString(pattern, -1) {
			if values[token] == "" {
				return nil, &secretVariableError{fmt.Sprintf("the variable %s in the secret %s has no value here", token, pattern)}
			}
			before, after, _ := strings.Cut(rest, token)
			text, rest = text+config.ExpandPattern(before)+config.LiteralPattern(values[token]), after
		}
		expanded = append(expanded, text+config.ExpandPattern(rest))
	}
	return expanded, nil
}

// secretVariableError says that a pattern of a module has no meaning here.
type secretVariableError struct{ message string }

func (e *secretVariableError) Error() string { return e.message }

var (
	instanceVariable = regexp.MustCompile(`\$\{instance\.[^}]*\}`)
	bracedVariable   = regexp.MustCompile(`\$\{[^}]*\}`)
)

// unknownVariable gives the first ${name} in pattern that is no variable of an app instance, none
// of the engine at the start of the pattern, and none that the environment has. Without its value
// the pattern would name another place, and nobody would see it.
func unknownVariable(pattern string) string {
	for _, at := range bracedVariable.FindAllStringIndex(pattern, -1) {
		token := pattern[at[0]:at[1]]
		if instanceVariable.MatchString(token) || at[0] == 0 && config.IsEngineCoordinatePath(token) {
			continue
		}
		if os.Getenv(token[2:len(token)-1]) == "" {
			return token
		}
	}
	return ""
}

// literalText takes the classes of config.LiteralPattern out of pattern, and tells whether that has
// no wildcard.
func literalText(pattern string) (text string, literal bool) {
	literal = !strings.ContainsAny(strings.NewReplacer("[[]", "", "[*]", "", "[?]", "").Replace(pattern), "*?[")
	return strings.NewReplacer("[[]", "[", "[*]", "*", "[?]", "?").Replace(pattern), literal
}

// cleanPattern writes pattern as the path of a file is written. The value of a variable can end with
// a slash, and a second one would name nothing. Two at the start are a network share.
func cleanPattern(pattern string) string {
	pattern = catalogPath(pattern)
	switch {
	case pattern == "":
		return ""
	case strings.HasPrefix(pattern, "//"):
		return "/" + path.Clean(pattern)
	}
	return path.Clean(pattern)
}

// readSecretPatterns reads patterns that have their values.
func readSecretPatterns(patterns []string) secretPatterns {
	var read secretPatterns
	for _, expanded := range patterns {
		pattern := strings.ToLower(cleanPattern(expanded))
		if pattern == "" {
			continue
		}
		text, literal := literalText(pattern)
		one := secretPattern{text: strings.TrimRight(text, "/")}
		if !literal {
			if strings.Contains(pattern, "**") {
				for _, part := range strings.Split(pattern, "**") {
					part, _ = literalText(part)
					one.parts = append(one.parts, part)
				}
			}
			one.names = append(strings.Split(strings.TrimRight(pattern, "/"), "/"), "**")
			if len(one.names) == 2 {
				one.names = append([]string{"**"}, one.names...) // a name alone counts at any depth
			}
		}
		read = append(read, one)
	}
	return read
}

// match reports whether a pattern names filePath or a folder above it. Patterns may be absolute
// (env- or ~-rooted) paths, patterns for one name each (*, ?, []), or contain "**", which stands
// for any number of folders, also for none. Letter case does not count, because Windows ignores
// it.
func (patterns secretPatterns) match(filePath string) bool {
	if len(patterns) == 0 {
		return false
	}
	target := strings.ToLower(catalogPath(filePath))
	var names []string
	for _, one := range patterns {
		if one.names == nil {
			if target == one.text || strings.HasPrefix(target, one.text+"/") {
				return true
			}
			continue
		}
		// Ordered-substring match of the literal parts around "**".
		if one.parts != nil && containsOrdered(target, one.parts) {
			return true
		}
		if names == nil {
			names = strings.Split(target, "/")
		}
		if matchesSegments(one.names, names) {
			return true
		}
	}
	return false
}

// matchesSecrets reports whether path matches any of the module's secrets.files patterns.
func matchesSecrets(filePath string, patterns []string) bool {
	expanded, err := expandSecretPatterns(patterns, modules.ConfigInstance{})
	return err == nil && readSecretPatterns(expanded).match(filePath)
}
