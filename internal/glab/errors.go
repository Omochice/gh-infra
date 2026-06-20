package glab

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ExitError is returned when the glab command exits with a non-zero status.
type ExitError struct {
	Cmd      string
	ExitCode int
	Stderr   string
	APIError *APIError
}

func (e *ExitError) Error() string {
	if e.APIError != nil {
		return fmt.Sprintf("%s (HTTP %d)", e.APIError.Message, e.APIError.Status)
	}
	// Non-API errors: show stderr without the full command
	stderr := strings.TrimPrefix(e.Stderr, "glab: ")
	if stderr != "" {
		return stderr
	}
	return fmt.Sprintf("glab exited with code %d", e.ExitCode)
}

// APIError represents a parsed GitLab API error response.
type APIError struct {
	Status  int
	Message string
	Errors  []string
}

var (
	ErrNotFound     = errors.New("glab: not found (404)")
	ErrUnauthorized = errors.New("glab: unauthorized (401)")
	ErrForbidden    = errors.New("glab: forbidden (403)")
	ErrValidation   = errors.New("glab: validation failed (400/422)")
	ErrNotInstalled = errors.New("glab: command not found")
	ErrNotAuthed    = errors.New("glab: not authenticated, run 'glab auth login'")
)

// tryParseAPIError attempts to parse a stream as a GitLab API JSON error.
//
// GitLab returns errors in two shapes:
//   - {"message": "404 Project Not Found"} or {"message": {"name": ["is taken"]}}
//   - {"error": "invalid_token", "error_description": "..."} (OAuth-style)
//
// glab may also append a human-readable line after the JSON, so the JSON
// prefix is extracted before parsing.
func tryParseAPIError(stream string) *APIError {
	jsonStr := extractJSON(stream)
	if jsonStr == "" {
		return tryParsePlainMessage(stream)
	}

	var raw struct {
		Message json.RawMessage `json:"message"`
		Error   string          `json:"error"`
		Status  any             `json:"status"` // may be int or string
	}
	if err := json.Unmarshal([]byte(jsonStr), &raw); err != nil {
		return nil
	}

	message, fieldErrors := decodeMessage(raw.Message)
	if message == "" && raw.Error != "" {
		message = raw.Error
	}
	if message == "" {
		return nil
	}

	return &APIError{
		Message: message,
		Errors:  fieldErrors,
		Status:  inferHTTPStatus(raw.Status, message),
	}
}

// decodeMessage interprets GitLab's polymorphic "message" field. It may be a
// plain string ("404 Project Not Found") or an object mapping field names to
// validation messages ({"name": ["is taken"], "path": ["is invalid"]}).
func decodeMessage(raw json.RawMessage) (message string, fieldErrors []string) {
	if len(raw) == 0 {
		return "", nil
	}

	var asString string
	if json.Unmarshal(raw, &asString) == nil && asString != "" {
		return asString, nil
	}

	var asObject map[string]json.RawMessage
	if json.Unmarshal(raw, &asObject) == nil {
		for field, v := range asObject {
			var msgs []string
			if json.Unmarshal(v, &msgs) == nil {
				for _, m := range msgs {
					fieldErrors = append(fieldErrors, field+" "+m)
				}
				continue
			}
			var single string
			if json.Unmarshal(v, &single) == nil {
				fieldErrors = append(fieldErrors, field+" "+single)
			}
		}
		if len(fieldErrors) > 0 {
			return "validation failed", fieldErrors
		}
	}

	return "", nil
}

// extractJSON returns the leading JSON object from s, or "" if none found.
// This handles the case where glab appends a human-readable line after the JSON.
// It correctly skips braces inside JSON string literals.
func extractJSON(s string) string {
	start := strings.IndexByte(s, '{')
	if start < 0 {
		return ""
	}
	depth := 0
	inString := false
	escaped := false
	for i := start; i < len(s); i++ {
		ch := s[i]
		if escaped {
			escaped = false
			continue
		}
		if ch == '\\' && inString {
			escaped = true
			continue
		}
		if ch == '"' {
			inString = !inString
			continue
		}
		if inString {
			continue
		}
		switch ch {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return s[start : i+1]
			}
		}
	}
	return ""
}

// inferHTTPStatus determines the HTTP status code from the API response.
// It first checks the status field (which may be an int or string like "422"),
// then falls back to inferring from the message text. GitLab commonly prefixes
// its message with the numeric status (e.g. "404 Project Not Found").
func inferHTTPStatus(status any, message string) int {
	switch v := status.(type) {
	case float64:
		if v > 0 {
			return int(v)
		}
	case string:
		if n := parseStatusString(v); n > 0 {
			return n
		}
	}

	switch {
	case strings.HasPrefix(message, "404"), strings.Contains(message, "Not Found"):
		return 404
	case strings.HasPrefix(message, "401"), strings.Contains(message, "Unauthorized"), strings.Contains(message, "invalid_token"):
		return 401
	case strings.HasPrefix(message, "403"), strings.Contains(message, "Forbidden"), strings.Contains(message, "insufficient_scope"):
		return 403
	case strings.HasPrefix(message, "400"), strings.Contains(message, "Bad Request"):
		return 400
	case strings.HasPrefix(message, "422"), strings.Contains(message, "Unprocessable"), strings.Contains(message, "validation failed"):
		return 422
	}
	return 0
}

func parseStatusString(s string) int {
	var n int
	if _, err := fmt.Sscanf(s, "%d", &n); err == nil {
		return n
	}
	return 0
}

// tryParsePlainMessage parses a glab human-readable error line that contains a
// leading numeric HTTP status, such as "404 Not Found" emitted on stderr by
// some glab subcommands when no JSON body is available.
func tryParsePlainMessage(stderr string) *APIError {
	stderr = strings.TrimSpace(stderr)
	if stderr == "" {
		return nil
	}
	status := inferHTTPStatus(nil, stderr)
	if status == 0 {
		return nil
	}
	return &APIError{
		Message: stderr,
		Status:  status,
	}
}
