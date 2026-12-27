package httpapi

import (
	"regexp"
	"sort"
	"strings"
)

// maskSecrets replaces known env/secret values (length >= 6) with [REDACTED]
// so credentials never leak through deploy logs, app logs, or live streams.
func maskSecrets(text string, values []string) string {
	if text == "" || len(values) == 0 {
		return text
	}
	// Replace longest values first so substrings do not leave partial leaks.
	filtered := make([]string, 0, len(values))
	for _, v := range values {
		if len(v) >= 6 {
			filtered = append(filtered, v)
		}
	}
	sort.Slice(filtered, func(i, j int) bool { return len(filtered[i]) > len(filtered[j]) })
	out := text
	for _, v := range filtered {
		if strings.Contains(out, v) {
			out = strings.ReplaceAll(out, v, "[REDACTED]")
		}
	}
	return out
}

func (s *Server) projectSecretValues(projectID string) []string {
	var vals []string
	p, err := s.st.GetProject(projectID)
	if err == nil {
		if env, err := s.decryptEnv(p); err == nil {
			for _, v := range env {
				vals = append(vals, v)
			}
		}
		if p.ParentID != "" {
			if parent, err := s.st.GetProject(p.ParentID); err == nil {
				if env, err := s.decryptEnv(parent); err == nil {
					for _, v := range env {
						vals = append(vals, v)
					}
				}
			}
		}
	}
	if sec, err := s.projectSecrets(projectID); err == nil {
		for _, v := range sec {
			vals = append(vals, v)
		}
	}
	return vals
}

func filterLogLines(text, query string, useRegex bool) string {
	query = strings.TrimSpace(query)
	if query == "" || text == "" {
		return text
	}
	var re *regexp.Regexp
	if useRegex {
		var err error
		re, err = regexp.Compile(query)
		if err != nil {
			return text
		}
	}
	lq := strings.ToLower(query)
	lines := strings.Split(text, "\n")
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		if useRegex {
			if re.MatchString(line) {
				kept = append(kept, line)
			}
		} else if strings.Contains(strings.ToLower(line), lq) {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n")
}
