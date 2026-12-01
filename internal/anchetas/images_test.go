package anchetas

import "testing"

func TestDetectImage(t *testing.T) {
	tests := []struct {
		name string
		head string
		ext  string
		ok   bool
	}{
		{"jpeg", "\xFF\xD8\xFF\xE0\x00\x10JFIF", ".jpg", true},
		{"png", "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR", ".png", true},
		{"webp", "RIFF\x24\x00\x00\x00WEBPVP8 ", ".webp", true},
		{"gif no", "GIF89a\x01\x00\x01\x00", "", false},
		{"svg no", "<svg xmlns=\"http://www.w3.org/2000/svg\">", "", false},
		{"vacío no", "", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, ext, ok := detectImage([]byte(tt.head))
			if ok != tt.ok || ext != tt.ext {
				t.Errorf("detectImage() = (%q, %v), want (%q, %v)", ext, ok, tt.ext, tt.ok)
			}
		})
	}
}
