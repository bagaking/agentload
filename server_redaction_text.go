package main

import (
	"net/url"
	"path/filepath"
	"strings"
)

func sanitizeTextListForClient(items []string) []string {
	if len(items) == 0 {
		return items
	}
	out := append([]string(nil), items...)
	for i, item := range out {
		out[i] = sanitizeTextForClient(item)
	}
	return out
}

func sanitizeCommandForClient(command string) string {
	fields := strings.Fields(strings.TrimSpace(command))
	if len(fields) == 0 {
		return ""
	}
	out := []string{sanitizeTokenForClient(fields[0])}
	for i := 1; i < len(fields); i++ {
		field := fields[i]
		if strings.HasPrefix(field, "-") {
			if key, _, ok := strings.Cut(field, "="); ok {
				out = append(out, sanitizeTokenForClient(key)+"=<value>")
				continue
			}
			out = append(out, sanitizeTokenForClient(field))
			if i+1 < len(fields) && !strings.HasPrefix(fields[i+1], "-") && !isCommandIdentityWord(fields[i+1]) {
				out = append(out, "<value>")
				i++
			}
			continue
		}
		if isCommandIdentityWord(field) {
			out = append(out, sanitizeTokenForClient(field))
			continue
		}
		out = append(out, "...")
		break
	}
	return strings.Join(out, " ")
}

func isCommandIdentityWord(field string) bool {
	key := strings.Trim(strings.ToLower(field), "\"'.,;:()[]{}<>")
	switch key {
	case "apply", "auth", "chat", "diff", "doctor", "exec", "help", "login", "logout", "mcp", "resume", "review", "run", "serve", "server", "status", "update", "version":
		return true
	default:
		return false
	}
}

func sanitizeTextForClient(text string) string {
	// Scan before splitting on whitespace so a local path such as a workspace
	// with spaces is redacted as one value instead of leaking its later segments.
	text = sanitizeEmbeddedAbsolutePaths(text)
	fields := strings.Fields(strings.TrimSpace(text))
	if len(fields) == 0 {
		return text
	}
	changed := false
	for i, field := range fields {
		next := sanitizeTokenForClient(field)
		if next != field {
			changed = true
		}
		fields[i] = next
	}
	if !changed {
		return text
	}
	return strings.Join(fields, " ")
}

func sanitizeTokenForClient(token string) string {
	prefix, core, suffix := splitTokenPunctuation(token)
	if core == "" {
		return token
	}
	if key, value, ok := strings.Cut(core, "="); ok {
		return sanitizeEmbeddedAbsolutePaths(prefix + key + "=" + sanitizePathLikeValue(value) + suffix)
	}
	if key, value, ok := strings.Cut(core, ":"); ok && key != "" && value != "" {
		return sanitizeEmbeddedAbsolutePaths(prefix + key + ":" + sanitizePathLikeValue(value) + suffix)
	}
	return sanitizeEmbeddedAbsolutePaths(prefix + sanitizePathLikeValue(core) + suffix)
}

func sanitizePathLikeValue(value string) string {
	if parsed, err := url.Parse(value); err == nil && strings.EqualFold(parsed.Scheme, "file") && parsed.Path != "" {
		return sanitizePathLikeValue(filepath.FromSlash(parsed.Path))
	}
	if !filepath.IsAbs(value) {
		return value
	}
	cleaned := filepath.Clean(value)
	base := filepath.Base(cleaned)
	if base == "." || base == string(filepath.Separator) || base == "" {
		return "local-path"
	}
	// A shallow absolute path is ambiguous: on macOS it can be a home directory,
	// and the final component may be a username rather than a
	// useful filename. Keep basenames only when the path has enough structure
	// to make that distinction reasonably safe.
	if strings.Count(strings.TrimPrefix(cleaned, string(filepath.Separator)), string(filepath.Separator)) < 2 {
		return "local-path"
	}
	if strings.ContainsAny(base, " \t\r\n") {
		return "local-path"
	}
	return base
}

// sanitizeEmbeddedAbsolutePaths closes the gap between token-level redaction
// and structured/error text where an absolute path is surrounded by non-path
// characters. The surrounding syntax is retained, while every recognized local
// path is reduced to its base.
func sanitizeEmbeddedAbsolutePaths(token string) string {
	last := 0
	searchFrom := 0
	changed := false
	var out strings.Builder
	for searchFrom < len(token) {
		offset := strings.IndexByte(token[searchFrom:], '/')
		if offset < 0 {
			break
		}
		start := searchFrom + offset
		// A slash glued to the previous word is prose ("cwd/project evidence",
		// "and/or"), not an embedded absolute path. Only a slash that starts a
		// token can begin one, so requiring a boundary here stops the scan from
		// eating the separator and the word after it.
		if start > 0 && !strings.ContainsRune(" \t\r\n\"'([{:=,", rune(token[start-1])) {
			searchFrom = start + 1
			continue
		}
		end := embeddedAbsolutePathEnd(token, start)
		candidate := token[start:end]
		if !filepath.IsAbs(candidate) {
			searchFrom = start + 1
			continue
		}
		if !changed {
			out.Grow(len(token))
		}
		prefixEnd := start
		if strings.HasSuffix(token[last:start], "file:") {
			filePrefixStart := start - len("file:")
			if filePrefixStart == 0 || strings.ContainsRune(" \t\r\n\"'([{:=", rune(token[filePrefixStart-1])) {
				// The token-level sanitizer treats file URIs as paths, so do not
				// expose the URI scheme when the whole-text pass handles a path
				// that contains spaces.
				prefixEnd = filePrefixStart
			}
		}
		out.WriteString(token[last:prefixEnd])
		out.WriteString(sanitizePathLikeValue(candidate))
		last = end
		searchFrom = end
		changed = true
	}
	if !changed {
		return token
	}
	out.WriteString(token[last:])
	return out.String()
}

func embeddedAbsolutePathEnd(text string, start int) int {
	end := start + 1
	for end < len(text) {
		if strings.ContainsRune("\"'[]{}()<>,;:!?&|", rune(text[end])) {
			return end
		}
		if !strings.ContainsRune(" \t\r\n", rune(text[end])) {
			end++
			continue
		}
		next := end
		for next < len(text) && strings.ContainsRune(" \t\r\n", rune(text[next])) {
			next++
		}
		if next == len(text) {
			return next
		}
		wordEnd := next
		for wordEnd < len(text) && !strings.ContainsRune(" \t\r\n", rune(text[wordEnd])) {
			wordEnd++
		}
		word := text[next:wordEnd]
		slash := strings.IndexByte(word, '/')
		colon := strings.IndexByte(word, ':')
		if strings.HasPrefix(word, "/") || strings.HasPrefix(word, "-") || strings.ContainsRune(word, '=') ||
			(colon >= 0 && (slash < 0 || colon < slash)) {
			return end
		}
		if slash < 0 && isClientPathBoundaryWord(word) && !nextWordContinuesPath(text, wordEnd) {
			return end
		}
		end = next
	}
	return end
}

func nextWordContinuesPath(text string, start int) bool {
	for start < len(text) && strings.ContainsRune(" \t\r\n", rune(text[start])) {
		start++
	}
	end := start
	for end < len(text) && !strings.ContainsRune(" \t\r\n", rune(text[end])) {
		end++
	}
	word := text[start:end]
	return word != "" && !strings.HasPrefix(word, "/") && strings.ContainsRune(word, '/')
}

func isClientPathBoundaryWord(word string) bool {
	word = strings.Trim(word, "\"'([{<,;:!?&|])}>")
	switch strings.ToLower(word) {
	case "after", "and", "at", "before", "because", "both", "context", "deadline", "denied", "during", "error", "exceeded", "failed", "failure", "for", "from", "in", "is", "not", "now", "open", "opened", "or", "parse", "parsing", "permission", "readable", "scan", "scanning", "then", "to", "while", "with":
		return true
	default:
		return false
	}
}

func splitTokenPunctuation(token string) (string, string, string) {
	start := 0
	end := len(token)
	for start < end && strings.ContainsRune("\"'([{<", rune(token[start])) {
		start++
	}
	for end > start && strings.ContainsRune("\"')]}>,;:", rune(token[end-1])) {
		end--
	}
	return token[:start], token[start:end], token[end:]
}
