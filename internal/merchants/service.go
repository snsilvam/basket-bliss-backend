package merchants

import (
	"context"
	"fmt"
	"strings"
	"time"

	"basket-bliss-backend/internal/platform/apperr"
	"basket-bliss-backend/internal/platform/authn"
)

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

// Onboard es el flujo 1: el usuario con sesión registra su tienda y queda con rol merchant.
// El merchant usa el uid como ID, así que reintentar no crea duplicados.
func (s *Service) Onboard(ctx context.Context, u authn.User, in CreateInput) (Merchant, error) {
	if u.Role == authn.RoleMerchant {
		return s.repo.Get(ctx, u.MerchantID)
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return Merchant{}, apperr.Invalid("el nombre es obligatorio")
	}
	if u.Email == "" {
		return Merchant{}, apperr.Invalid("tu cuenta no tiene email")
	}
	m, err := s.repo.CreateOrGet(ctx, u.UID, Merchant{
		Name:      name,
		Email:     strings.ToLower(u.Email),
		CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		return Merchant{}, err
	}
	if err := s.roles.Assign(ctx, u.UID, authn.RoleMerchant, m.ID); err != nil {
		return Merchant{}, fmt.Errorf("asignando rol merchant: %w", err)
	}
	return m, nil
}

func (s *Service) Get(ctx context.Context, id string) (Merchant, error) {
	return s.repo.Get(ctx, id)
}
