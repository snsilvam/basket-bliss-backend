package merchants

import (
	"context"
	"errors"
	"strings"
	"testing"

	"basket-bliss-backend/internal/platform/apperr"
)

func TestNormalizeWhatsApp(t *testing.T) {
	tests := []struct {
		in   string
		want string
		ok   bool
	}{
		{"57 300 123 4567", "573001234567", true},
		{"+57 (300) 123-4567", "573001234567", true},
		{"", "", true},
		{"   ", "", true},
		{"300 123 4567", "", false},      // falta el indicativo
		{"0057 300 123 4567", "", false}, // con 00 delante wa.me no lo abre
		{"57 300 123 4567 ext 2", "", false},
		{"5730012345678901", "", false}, // más de 15 dígitos
	}
	for _, tt := range tests {
		got, err := normalizeWhatsApp(tt.in)
		if (err == nil) != tt.ok || got != tt.want {
			t.Errorf("normalizeWhatsApp(%q) = (%q, %v), quería (%q, ok=%v)", tt.in, got, err, tt.want, tt.ok)
		}
	}
}

// Estas validaciones fallan antes de tocar Firestore o el bucket.
func TestRejectsBeforeDatabase(t *testing.T) {
	svc := NewService(nil, nil, nil)
	long := strings.Repeat("ñ", MaxTagline+1)
	cases := map[string]func() error{
		"nada que cambiar": func() error { _, err := svc.Update(context.Background(), "m1", UpdateInput{}); return err },
		"eslogan largo": func() error {
			_, err := svc.Update(context.Background(), "m1", UpdateInput{Tagline: &long})
			return err
		},
		"foto desconocida": func() error { _, err := svc.RemoveImage(context.Background(), "m1", "banner"); return err },
	}
	for name, call := range cases {
		t.Run(name, func(t *testing.T) {
			var ae *apperr.Error
			if err := call(); !errors.As(err, &ae) {
				t.Fatalf("error = %v, quería un apperr", err)
			}
		})
	}
}
