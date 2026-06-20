package glab

import (
	"testing"
)

func TestTryParseAPIError(t *testing.T) {
	tests := []struct {
		name       string
		stream     string
		wantNil    bool
		wantStatus int
		wantMsg    string
	}{
		{
			name:       "Not Found returns status 404",
			stream:     `{"message":"404 Project Not Found"}`,
			wantStatus: 404,
			wantMsg:    "404 Project Not Found",
		},
		{
			name:       "Forbidden returns status 403",
			stream:     `{"message":"403 Forbidden"}`,
			wantStatus: 403,
			wantMsg:    "403 Forbidden",
		},
		{
			name:       "Unauthorized returns status 401",
			stream:     `{"message":"401 Unauthorized"}`,
			wantStatus: 401,
			wantMsg:    "401 Unauthorized",
		},
		{
			name:       "OAuth-style error returns status 401",
			stream:     `{"error":"invalid_token","error_description":"Token is expired"}`,
			wantStatus: 401,
			wantMsg:    "invalid_token",
		},
		{
			name:    "invalid JSON returns nil",
			stream:  "this is not json at all",
			wantNil: true,
		},
		{
			name:    "empty message returns nil",
			stream:  `{"message":""}`,
			wantNil: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tryParseAPIError(tt.stream)
			if tt.wantNil {
				if got != nil {
					t.Fatalf("expected nil, got %+v", got)
				}
				return
			}
			if got == nil {
				t.Fatal("expected non-nil APIError, got nil")
			}
			if got.Status != tt.wantStatus {
				t.Errorf("status: got %d, want %d", got.Status, tt.wantStatus)
			}
			if got.Message != tt.wantMsg {
				t.Errorf("message: got %q, want %q", got.Message, tt.wantMsg)
			}
		})
	}
}

// GitLab reports validation failures as an object mapping field names to a list
// of messages, e.g. {"message":{"name":["has already been taken"]}}.
func TestTryParseAPIError_ValidationErrors(t *testing.T) {
	stream := `{"message":{"name":["has already been taken"],"path":["can contain only letters"]}}`
	got := tryParseAPIError(stream)
	if got == nil {
		t.Fatal("expected non-nil APIError")
	}
	if got.Status != 422 {
		t.Errorf("status: got %d, want 422", got.Status)
	}
	if len(got.Errors) != 2 {
		t.Fatalf("expected 2 errors, got %d: %v", len(got.Errors), got.Errors)
	}
}

func TestTryParseAPIError_StatusAsNumber(t *testing.T) {
	stream := `{"message":"Bad Request","status":422}`
	got := tryParseAPIError(stream)
	if got == nil {
		t.Fatal("expected non-nil APIError")
	}
	if got.Status != 422 {
		t.Errorf("status: got %d, want 422", got.Status)
	}
}

func TestTryParseAPIError_PlainMessage(t *testing.T) {
	tests := []struct {
		name       string
		stream     string
		wantNil    bool
		wantStatus int
	}{
		{
			name:       "numeric prefix Not Found",
			stream:     "404 Not Found",
			wantStatus: 404,
		},
		{
			name:       "Forbidden label",
			stream:     "Forbidden",
			wantStatus: 403,
		},
		{
			name:    "unrecognized message",
			stream:  "something went wrong",
			wantNil: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tryParseAPIError(tt.stream)
			if tt.wantNil {
				if got != nil {
					t.Fatalf("expected nil, got %+v", got)
				}
				return
			}
			if got == nil {
				t.Fatal("expected non-nil APIError")
			}
			if got.Status != tt.wantStatus {
				t.Errorf("status: got %d, want %d", got.Status, tt.wantStatus)
			}
		})
	}
}

func TestExtractJSON(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"plain JSON", `{"message":"404 Not Found"}`, `{"message":"404 Not Found"}`},
		{"JSON + trailing text", `{"message":"err"}glab: err`, `{"message":"err"}`},
		{"no JSON", "plain text", ""},
		{"nested braces", `{"a":{"b":"c"}}trailing`, `{"a":{"b":"c"}}`},
		{"brace in string value", `{"message":"value with } inside","status":"422"}`, `{"message":"value with } inside","status":"422"}`},
		{"escaped quote in string", `{"message":"say \"hello\"","status":"404"}`, `{"message":"say \"hello\"","status":"404"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := extractJSON(tt.input)
			if got != tt.want {
				t.Errorf("extractJSON(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestInferHTTPStatus(t *testing.T) {
	tests := []struct {
		name    string
		status  any
		message string
		want    int
	}{
		{"float64 status", float64(404), "", 404},
		{"string status", "422", "", 422},
		{"zero float64 falls back to message", float64(0), "403 Forbidden", 403},
		{"nil status falls back to message", nil, "Not Found", 404},
		{"numeric prefix 404", nil, "404 Project Not Found", 404},
		{"numeric prefix 401", nil, "401 Unauthorized", 401},
		{"numeric prefix 400", nil, "400 Bad request", 400},
		{"message Unauthorized", nil, "Unauthorized access", 401},
		{"message Forbidden", nil, "Forbidden", 403},
		{"message validation failed", nil, "validation failed", 422},
		{"unknown", nil, "unknown error", 0},
		{"empty", nil, "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := inferHTTPStatus(tt.status, tt.message)
			if got != tt.want {
				t.Errorf("inferHTTPStatus(%v, %q) = %d, want %d", tt.status, tt.message, got, tt.want)
			}
		})
	}
}

func TestParseStatusString(t *testing.T) {
	tests := []struct {
		input string
		want  int
	}{
		{"404", 404},
		{"422", 422},
		{"0", 0},
		{"abc", 0},
		{"", 0},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := parseStatusString(tt.input)
			if got != tt.want {
				t.Errorf("parseStatusString(%q) = %d, want %d", tt.input, got, tt.want)
			}
		})
	}
}

func TestExitError_Error(t *testing.T) {
	tests := []struct {
		name string
		err  ExitError
		want string
	}{
		{
			name: "with APIError",
			err: ExitError{
				Cmd:      "api projects/o%2Fr",
				ExitCode: 1,
				Stderr:   `{"message":"404 Project Not Found"}`,
				APIError: &APIError{Status: 404, Message: "404 Project Not Found"},
			},
			want: "404 Project Not Found (HTTP 404)",
		},
		{
			name: "without APIError",
			err: ExitError{
				Cmd:      "api projects/o%2Fr",
				ExitCode: 1,
				Stderr:   "something went wrong",
			},
			want: "something went wrong",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.err.Error()
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
