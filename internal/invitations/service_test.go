package invitations

import (
	"context"
	"errors"
	"testing"

	"basket-bliss-backend/internal/platform/apperr"
	"basket-bliss-backend/internal/platform/authn"
)

func TestToken(t *testing.T) {
	a, err := newToken()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := newToken()
	if a == b || len(a) != 32 {
		t.Fatalf("tokens inesperados: %q %q", a, b)
	}
	if hashToken(a) != hashToken(a) || hashToken(a) == hashToken(b) || hashToken(a) == a {
		t.Fatal("el hash debe ser estable, distinto por token y distinto del token")
	}
}

// Estas validaciones fallan antes de tocar Firestore, así que no hace falta repositorio.
func TestAcceptRejectsBeforeDatabase(t *testing.T) {
	svc := NewService(nil, nil)
	cases := []struct {
		name string
		user authn.User
		in   AcceptInput
		kind apperr.Kind
	}{
		{"merchant no puede ser customer", authn.User{UID: "m1", Email: "m@x.co", Role: authn.RoleMerchant, MerchantID: "m1"}, AcceptInput{Name: "Ana"}, apperr.KindConflict},
		{"nombre obligatorio", authn.User{UID: "u1", Email: "a@x.co"}, AcceptInput{Name: "  "}, apperr.KindInvalid},
		{"cuenta sin email", authn.User{UID: "u1"}, AcceptInput{Name: "Ana"}, apperr.KindInvalid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.Accept(context.Background(), tc.user, "tok", tc.in)
			var ae *apperr.Error
			if !errors.As(err, &ae) || ae.Kind != tc.kind {
				t.Fatalf("error = %v, quería kind %d", err, tc.kind)
			}
		})
	}
}
