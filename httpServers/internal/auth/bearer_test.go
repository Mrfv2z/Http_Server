package auth

import (
	"net/http"
	"testing"
)

func headerWith(value string) http.Header {
	h := http.Header{}
	h.Set("Authorization", value)
	return h
}

func TestGetBearerToken(t *testing.T) {
	tests := []struct {
		name      string
		headers   http.Header
		want      string
		wantError bool
	}{
		{
			name:    "valid header",
			headers: headerWith("Bearer abc123"),
			want:    "abc123",
		},
		{
			name:    "extra whitespace is trimmed",
			headers: headerWith("Bearer    abc123  "),
			want:    "abc123",
		},
		{
			name:      "header is missing",
			headers:   http.Header{},
			wantError: true,
		},
		{
			name:      "header is empty",
			headers:   headerWith(""),
			wantError: true,
		},
		{
			name:      "wrong scheme",
			headers:   headerWith("Basic abc123"),
			wantError: true,
		},
		{
			name:      "prefix without a token",
			headers:   headerWith("Bearer"),
			wantError: true,
		},
		{
			name:      "prefix followed only by spaces",
			headers:   headerWith("Bearer    "),
			wantError: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := GetBearerToken(tc.headers)

			if tc.wantError {
				if err == nil {
					t.Fatalf("expected an error, got nil (token %q)", got)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Errorf("expected token %q, got %q", tc.want, got)
			}
		})
	}
}
