package orders

import (
	"context"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"basket-bliss-backend/internal/platform/apperr"
	"basket-bliss-backend/internal/platform/mercadopago"
	"basket-bliss-backend/internal/platform/web"
)

const maxQuantity = 100

// Payments cobra las órdenes en línea; lo implementa mercadopago.Client.
type Payments interface {
	CreateCheckout(ctx context.Context, in mercadopago.Checkout) (url string, err error)
	Payment(ctx context.Context, id int) (mercadopago.Payment, error)
}

type Service struct {
	repo     *Repository
	payments Payments // nil si Mercado Pago no está configurado: el merchant marca los pagos a mano
}

func NewService(repo *Repository, payments Payments) *Service {
	return &Service{repo: repo, payments: payments}
}

// Create es el flujo 5: el customer compra una ancheta. La orden queda pendiente de pago;
// el front lo lleva después a pagarla con Checkout.
func (s *Service) Create(ctx context.Context, merchantID, customerID string, in CreateInput) (Order, error) {
	if !web.ValidID(in.AnchetaID) {
		return Order{}, apperr.Invalid("anchetaId es obligatorio")
	}
	if in.Quantity < 1 || in.Quantity > maxQuantity {
		return Order{}, apperr.Invalid("la cantidad debe estar entre 1 y %d", maxQuantity)
	}
	in.GiftMessage = strings.TrimSpace(in.GiftMessage)
	if utf8.RuneCountInString(in.GiftMessage) > MaxGiftMessage {
		return Order{}, apperr.Invalid("la dedicatoria no puede tener más de %d caracteres", MaxGiftMessage)
	}
	return s.repo.Purchase(ctx, merchantID, customerID, in, time.Now().UTC())
}

// Checkout prepara el pago de una orden pendiente del customer y devuelve la URL de Mercado
// Pago a la que el front lo lleva. Se puede repetir (por ejemplo, si cerró la pestaña): cada
// vez crea una preferencia nueva para la misma orden.
func (s *Service) Checkout(ctx context.Context, merchantID, customerID, orderID string) (string, error) {
	if s.payments == nil {
		return "", apperr.Conflict("la tienda todavía no recibe pagos en línea; coordina el pago con ella")
	}
	o, err := s.repo.Get(ctx, merchantID, orderID)
	if err != nil {
		return "", err
	}
	if o.CustomerID != customerID {
		return "", apperr.NotFound("la orden %q no existe", orderID)
	}
	if o.Status != StatusPendingPayment {
		return "", apperr.Conflict("la orden ya no está pendiente de pago")
	}
	return s.payments.CreateCheckout(ctx, mercadopago.Checkout{
		Reference: paymentReference(merchantID, orderID),
		ItemID:    o.AnchetaID,
		Title:     o.AnchetaName,
		Quantity:  o.Quantity,
		UnitPrice: o.UnitPrice,
	})
}

// ConfirmPayment la llama el webhook de Mercado Pago, ya con la firma validada, con el ID de un
// pago. Tampoco confía en el aviso: consulta el pago con el access token y, si está aprobado y
// es por el total de la orden, la pasa de pending_payment a paid. Mercado Pago repite los avisos; repetirla no
// cambia nada.
//
// Los errores de apperr son definitivos (reintentar no los arregla); los demás, como Mercado
// Pago o Firestore caídos, son temporales.
func (s *Service) ConfirmPayment(ctx context.Context, paymentID int) error {
	if s.payments == nil {
		return apperr.Conflict("la tienda no recibe pagos en línea")
	}
	p, err := s.payments.Payment(ctx, paymentID)
	if err != nil {
		return err
	}
	slog.Info("aviso de pago de Mercado Pago", "paymentId", p.ID, "status", p.Status, "reference", p.Reference)
	if !p.Approved() {
		return nil // pendiente, rechazado, etc.: la orden sigue esperando el pago
	}
	merchantID, orderID, ok := parsePaymentReference(p.Reference)
	if !ok {
		return apperr.Invalid("el pago %d no corresponde a ninguna orden (external_reference %q)", p.ID, p.Reference)
	}
	return s.repo.MarkPaid(ctx, merchantID, orderID, strconv.Itoa(p.ID), time.Now().UTC(), func(o Order) (bool, error) {
		return paymentFits(o, p)
	})
}

// paymentReference es el external_reference del pago: "merchantId/orderId". Los IDs no
// llevan "/", así que se separan sin ambigüedad.
func paymentReference(merchantID, orderID string) string {
	return merchantID + "/" + orderID
}

func parsePaymentReference(ref string) (merchantID, orderID string, ok bool) {
	merchantID, orderID, ok = strings.Cut(ref, "/")
	return merchantID, orderID, ok && web.ValidID(merchantID) && web.ValidID(orderID)
}

// paymentFits decide si un pago aprobado marca la orden como pagada. Si la orden ya no está
// pendiente no hay nada que hacer: el aviso es repetido o el merchant ya la movió. (Por eso
// no se usa UpdateStatus: deja regresar un paso, y un aviso tardío devolvería a Pagada una
// orden En progreso). El pago tiene que ser por el total de la orden.
func paymentFits(o Order, p mercadopago.Payment) (bool, error) {
	if o.Status != StatusPendingPayment {
		return false, nil
	}
	if p.Currency != mercadopago.Currency || p.Amount != float64(o.Total) {
		return false, apperr.Conflict("el pago %d es por %v %s y la orden %q cuesta %d %s",
			p.ID, p.Amount, p.Currency, o.ID, o.Total, mercadopago.Currency)
	}
	return true, nil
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
