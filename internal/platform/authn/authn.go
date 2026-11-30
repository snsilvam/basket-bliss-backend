// Package authn verifica la sesión de Firebase Auth en cada petición a la API.
//
// Require responde QUIÉN llama (uid, email y su rol en los custom claims).
// Authorize (policy.go) decide QUÉ puede hacer según ese rol.
package authn

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	firebase "firebase.google.com/go/v4"
	"firebase.google.com/go/v4/auth"

	"basket-bliss-backend/internal/platform/apperr"
	"basket-bliss-backend/internal/platform/web"
)

// User es el usuario autenticado de la petición.
// Role y MerchantID salen de los custom claims que asigna Roles.Assign.
type User struct {
	UID        string         `json:"uid"`
	Email      string         `json:"email"`
	Role       string         `json:"role"`       // "", RoleMerchant o RoleCustomer
	MerchantID string         `json:"merchantId"` // merchant propio o tienda del customer
	Claims     map[string]any `json:"claims"`
}

// Verifier valida un ID token de Firebase. *auth.Client lo cumple; en pruebas se usa uno falso.
type Verifier interface {
	VerifyIDToken(ctx context.Context, idToken string) (*auth.Token, error)
}

// NewFirebase crea el cliente de Firebase Auth con las credenciales por defecto (ADC).
// Verificar tokens solo necesita el project ID: las llaves públicas se descargan de Google.
// Si FIREBASE_AUTH_EMULATOR_HOST está definido, el SDK usa el emulador.
func NewFirebase(ctx context.Context, projectID string) (*auth.Client, error) {
	var cfg *firebase.Config
	if projectID != "" {
		cfg = &firebase.Config{ProjectID: projectID}
	}
	app, err := firebase.NewApp(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("iniciando Firebase: %w", err)
	}
	client, err := app.Auth(ctx)
	if err != nil {
		return nil, fmt.Errorf("iniciando Firebase Auth: %w", err)
	}
	return client, nil
}

// Require deja pasar solo peticiones con un ID token válido en "Authorization: Bearer <token>"
// y guarda el usuario en el contexto (ver UserFrom).
func Require(v Verifier, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, ok := bearerToken(r.Header.Get("Authorization"))
		if !ok {
			web.Error(w, r, apperr.Unauthorized("debes iniciar sesión"))
			return
		}
		tok, err := v.VerifyIDToken(r.Context(), raw)
		if err != nil {
			slog.Info("token rechazado", "path", r.URL.Path, "err", err)
			web.Error(w, r, apperr.Unauthorized("la sesión no es válida o venció; vuelve a iniciar sesión"))
			return
		}
		email, _ := tok.Claims["email"].(string)
		role, _ := tok.Claims["role"].(string)
		merchantID, _ := tok.Claims["merchantId"].(string)
		user := User{UID: tok.UID, Email: email, Role: role, MerchantID: merchantID, Claims: tok.Claims}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey{}, user)))
	})
}

// UserFrom devuelve el usuario que dejó Require en el contexto.
func UserFrom(ctx context.Context) (User, bool) {
	u, ok := ctx.Value(userKey{}).(User)
	return u, ok
}

// Me responde con el usuario autenticado. Sirve para comprobar la sesión desde el front.
func Me(w http.ResponseWriter, r *http.Request) {
	u, ok := UserFrom(r.Context())
	if !ok {
		web.Error(w, r, apperr.Unauthorized("debes iniciar sesión"))
		return
	}
	web.JSON(w, http.StatusOK, u)
}

type userKey struct{}

func bearerToken(header string) (string, bool) {
	scheme, token, ok := strings.Cut(header, " ")
	token = strings.TrimSpace(token)
	if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" {
		return "", false
	}
	return token, true
}
