package customers

import "context"

// Los customers se crean al aceptar una invitación (paquete invitations), con ID = uid.
type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) List(ctx context.Context, merchantID string) ([]Customer, error) {
	return s.repo.List(ctx, merchantID)
}
