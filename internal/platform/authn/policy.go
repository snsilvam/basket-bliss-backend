package authn

import (
	"context"
	"net/http"
	"strings"

	"firebase.google.com/go/v4/auth"

	"basket-bliss-backend/internal/platform/apperr"
	"basket-bliss-backend/internal/platform/web"
)

const (
	RoleMerchant = "merchant"
	RoleCustomer = "customer"
)

// Roles asigna el rol de un usuario como custom claims de Firebase:
// {"role": "merchant"|"customer", "merchantId": "..."}.
// El cliente ve el cambio cuando refresca su ID token (getIdToken(true)).
type Roles struct {
	client *auth.Client
}

func NewRoles(client *auth.Client) *Roles {
	return &Roles{client: client}
}

func (r *Roles) Assign(ctx context.Context, uid, role, merchantID string) error {
	return r.client.SetCustomUserClaims(ctx, uid, map[string]any{"role": role, "merchantId": merchantID})
}

// Authorize aplica la política de acceso de toda la API en un solo lugar.
// Va después de Require, que deja el usuario en el contexto.
func Authorize(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, ok := UserFrom(r.Context())
		if !ok {
			web.Error(w, r, apperr.Unauthorized("debes iniciar sesión"))
			return
		}
		if err := allowed(u, r.Method, r.URL.Path); err != nil {
			web.Error(w, r, err)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// allowed es la política:
//
//	GET  /api/me                                         cualquiera con sesión
//	POST /api/merchants                                  sin rol (o merchant: reintento idempotente)
//	POST /api/invitations/{token}/accept                 cualquiera (el servicio valida)
//	*    /api/merchants/{id}/...                         el merchant dueño (merchantId del token),
//	                                                     incluidas orders y orders/{orderId} (solo él)
//	GET  /api/merchants/{id}                             customer de esa tienda
//	GET  /api/merchants/{id}/anchetas                    customer de esa tienda
//	*    /api/merchants/{id}/customers/{uid}/orders      el propio customer (uid del token)
//	POST /api/merchants/{id}/customers/{uid}/orders/{orderId}/checkout   el propio customer
//
// El webhook de Mercado Pago no pasa por aquí: va fuera de /api/ protegido (ver cmd/api).
func allowed(u User, method, path string) error {
	seg := strings.Split(strings.Trim(strings.TrimPrefix(path, "/api"), "/"), "/")

	switch {
	case len(seg) == 1 && seg[0] == "me" && method == http.MethodGet:
		return nil

	case len(seg) == 1 && seg[0] == "merchants" && method == http.MethodPost:
		if u.Role == RoleCustomer {
			return apperr.Forbidden("tu cuenta ya es customer de una tienda; usa otra cuenta para registrar un merchant")
		}
		return nil

	case len(seg) == 3 && seg[0] == "invitations" && seg[2] == "accept" && method == http.MethodPost:
		return nil

	case len(seg) >= 2 && seg[0] == "merchants":
		if u.MerchantID == "" || u.MerchantID != seg[1] {
			return apperr.Forbidden("no tienes acceso a este merchant")
		}
		if u.Role == RoleMerchant {
			return nil
		}
		if u.Role == RoleCustomer && customerMay(u, method, seg[2:]) {
			return nil
		}
	}
	return apperr.Forbidden("no tienes permiso para esta acción")
}

// customerMay recibe la ruta después de /api/merchants/{id}.
func customerMay(u User, method string, rest []string) bool {
	switch {
	case len(rest) == 0:
		return method == http.MethodGet
	case len(rest) == 1 && rest[0] == "anchetas":
		return method == http.MethodGet
	case len(rest) == 3 && rest[0] == "customers" && rest[1] == u.UID && rest[2] == "orders":
		return method == http.MethodGet || method == http.MethodPost
	case len(rest) == 5 && rest[0] == "customers" && rest[1] == u.UID && rest[2] == "orders" && rest[4] == "checkout":
		return method == http.MethodPost
	}
	return false
}
