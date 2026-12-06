package directstream

import "testing"

func TestIsStreamableVideoContentType(t *testing.T) {
	tests := []struct {
		contentType string
		want        bool
	}{
		{"video/mp4", true},
		{"video/x-matroska; charset=utf-8", true},
		{"application/octet-stream", true},
		{"binary/octet-stream", true},
		{"application/x-matroska", true},
		{"application/vnd.apple.mpegurl", true},
		{"text/html", false},
		{"application/json", false},
		{"", false},
	}

	for _, tt := range tests {
		if got := isStreamableVideoContentType(tt.contentType); got != tt.want {
			t.Errorf("isStreamableVideoContentType(%q) = %v, want %v", tt.contentType, got, tt.want)
		}
	}
}
