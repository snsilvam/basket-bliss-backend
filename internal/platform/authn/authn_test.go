package authn

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"firebase.google.com/go/v4/auth"
)

type fakeVerifier struct{}

func (fakeVerifier) VerifyIDToken(_ context.Context, token string) (*auth.Token, error) {
	if token != "bueno" {
		return nil, errors.New("token inválido")
	}
	return &auth.Token{UID: "u1", Claims: map[string]any{"email": "ana@example.com", "role": "merchant"}}, nil
}

func TestRequire(t *testing.T) {
	handler := Require(fakeVerifier{}, http.HandlerFunc(Me))

	cases := []struct {
		name   string
		header string
		status int
	}{
		{"sin header", "", http.StatusUnauthorized},
		{"esquema distinto", "Basic bueno", http.StatusUnauthorized},
		{"bearer vacío", "Bearer ", http.StatusUnauthorized},
		{"token inválido", "Bearer malo", http.StatusUnauthorized},
		{"token válido", "Bearer bueno", http.StatusOK},
		{"bearer en minúsculas", "bearer bueno", http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
			if tc.header != "" {
				req.Header.Set("Authorization", tc.header)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, quería %d (body %s)", rec.Code, tc.status, rec.Body)
			}
			if tc.status != http.StatusOK {
				return
			}
			var u User
			if err := json.NewDecoder(rec.Body).Decode(&u); err != nil {
				t.Fatal(err)
			}
			if u.UID != "u1" || u.Email != "ana@example.com" || u.Claims["role"] != "merchant" {
				t.Fatalf("usuario inesperado: %+v", u)
			}
		})
	}
}
