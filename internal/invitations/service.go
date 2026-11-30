// Package invitations implementa el alta de customers: el merchant crea un enlace de un solo
// uso y el customer, con su sesión de Firebase, lo acepta y queda ligado a esa tienda.
package invitations

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"basket-bliss-backend/internal/customers"
	"basket-bliss-backend/internal/platform/apperr"
	"basket-bliss-backend/internal/platform/authn"
)

const ttl = 7 * 24 * time.Hour

type roleAssigner interface {
	Assign(ctx context.Context, uid, role, merchantID string) error
}

type Service struct {
	repo  *Repository
	roles roleAssigner
}

func NewService(repo *Repository, roles roleAssigner) *Service {
	return &Service{repo: repo, roles: roles}
}

// Create genera una invitación de un solo uso que vence en 7 días.
func (s *Service) Create(ctx context.Context, merchantID string) (Created, error) {
	token, err := newToken()
	if err != nil {
		return Created{}, err
	}
	now := time.Now().UTC()
	inv := Invitation{MerchantID: merchantID, CreatedAt: now, ExpiresAt: now.Add(ttl)}
	if err := s.repo.Create(ctx, hashToken(token), inv); err != nil {
		return Created{}, err
	}
	return Created{Token: token, ExpiresAt: inv.ExpiresAt}, nil
}

// Accept liga al usuario como customer del merchant que lo invitó y le asigna el rol.
// Es idempotente: si el mismo usuario reintenta, no falla.
func (s *Service) Accept(ctx context.Context, u authn.User, token string, in AcceptInput) (Accepted, error) {
	if u.Role == authn.RoleMerchant {
		return Accepted{}, apperr.Conflict("tu cuenta es de merchant; inicia sesión con otra cuenta para aceptar la invitación")
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return Accepted{}, apperr.Invalid("el nombre es obligatorio")
	}
	if u.Email == "" {
		return Accepted{}, apperr.Invalid("tu cuenta no tiene email")
	}
	if token == "" {
		return Accepted{}, apperr.NotFound("la invitación no existe")
	}
	now := time.Now().UTC()
	c := customers.Customer{Name: name, Email: strings.ToLower(u.Email), CreatedAt: now}
	merchantID, err := s.repo.Accept(ctx, hashToken(token), u, c, now)
	if err != nil {
		return Accepted{}, err
	}
	if err := s.roles.Assign(ctx, u.UID, authn.RoleCustomer, merchantID); err != nil {
		return Accepted{}, fmt.Errorf("asignando rol customer: %w", err)
	}
	return Accepted{MerchantID: merchantID, CustomerID: u.UID}, nil
}

func newToken() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generando token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
