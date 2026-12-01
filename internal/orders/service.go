package orders

import (
	"context"
	"slices"
	"strings"
	"time"

	"basket-bliss-backend/internal/platform/apperr"
	"basket-bliss-backend/internal/platform/web"
)

const maxQuantity = 100

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

// Create es el flujo 5: el customer compra una ancheta. No hay pasarela de pagos todavía.
func (s *Service) Create(ctx context.Context, merchantID, customerID string, in CreateInput) (Order, error) {
	if !web.ValidID(in.AnchetaID) {
		return Order{}, apperr.Invalid("anchetaId es obligatorio")
	}
	if in.Quantity < 1 || in.Quantity > maxQuantity {
		return Order{}, apperr.Invalid("la cantidad debe estar entre 1 y %d", maxQuantity)
	}
	return s.repo.Purchase(ctx, merchantID, customerID, in.AnchetaID, in.Quantity, time.Now().UTC())
}

// ListByCustomer son las compras de un customer, de la más reciente a la más antigua.
func (s *Service) ListByCustomer(ctx context.Context, merchantID, customerID string) ([]Order, error) {
	return s.repo.ListByCustomer(ctx, merchantID, customerID)
}

// List es el flujo 6: todas las órdenes del merchant, de la más reciente a la más antigua.
func (s *Service) List(ctx context.Context, merchantID string) ([]Order, error) {
	return s.repo.List(ctx, merchantID)
}

// UpdateStatus es el flujo 6: el merchant mueve la orden a mano por el ciclo de vida.
// Pedir el estado en que ya está no cambia nada, así un doble clic no avanza dos pasos.
func (s *Service) UpdateStatus(ctx context.Context, merchantID, orderID string, in UpdateStatusInput) (Order, error) {
	if !slices.Contains(Flow, in.Status) {
		return Order{}, apperr.Invalid("estado inválido %q; usa uno de: %s", in.Status, strings.Join(Flow, ", "))
	}
	return s.repo.UpdateStatus(ctx, merchantID, orderID, in.Status, time.Now().UTC(), checkTransition)
}

// checkTransition permite avanzar un paso o regresar uno (para corregir un error).
// Si la orden tiene un estado fuera del flujo (por ejemplo, editado a mano en Firestore),
// se puede llevar a cualquier estado válido para corregirla.
func checkTransition(from, to string) error {
	f, t := slices.Index(Flow, from), slices.Index(Flow, to)
	if f < 0 || t == f+1 || t == f-1 {
		return nil
	}

	var options []string
	if f+1 < len(Flow) {
		options = append(options, "avanzar a "+labels[Flow[f+1]])
	}
	if f > 0 {
		options = append(options, "regresar a "+labels[Flow[f-1]])
	}
	return apperr.Conflict("la orden está en %s; solo puede %s", labels[from], strings.Join(options, " o "))
}
