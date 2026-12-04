package orders

import (
	"context"
	"errors"
	"strings"
	"testing"

	"basket-bliss-backend/internal/platform/apperr"
	"basket-bliss-backend/internal/platform/mercadopago"
)

func TestCheckTransition(t *testing.T) {
	tests := []struct {
		name     string
		from, to string
		ok       bool
	}{
		{"confirmar pago", StatusPendingPayment, StatusPaid, true},
		{"empezar a preparar", StatusPaid, StatusInProgress, true},
		{"despachar", StatusInProgress, StatusInTransit, true},
		{"entregar", StatusInTransit, StatusDelivered, true},
		{"corregir: volver a pagada", StatusInProgress, StatusPaid, true},
		{"corregir: deshacer la entrega", StatusDelivered, StatusInTransit, true},
		{"no salta pasos hacia adelante", StatusPaid, StatusDelivered, false},
		{"no salta pasos hacia atrás", StatusDelivered, StatusPendingPayment, false},
		{"estado fuera del flujo se corrige a cualquiera", "EN proceso", StatusInProgress, true},
		{"orden sin estado se corrige a cualquiera", "", StatusDelivered, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := checkTransition(tt.from, tt.to)
			if (err == nil) != tt.ok {
				t.Fatalf("checkTransition(%q, %q) = %v, quería ok=%v", tt.from, tt.to, err, tt.ok)
			}
			var ae *apperr.Error
			if err != nil && (!errors.As(err, &ae) || ae.Kind != apperr.KindConflict) {
				t.Fatalf("un salto inválido debe ser 409, fue %v", err)
			}
		})
	}
}

func TestCheckTransitionMessage(t *testing.T) {
	cases := map[string]string{
		StatusPendingPayment: "la orden está en Pendiente de pago; solo puede avanzar a Pagada",
		StatusPaid:           "la orden está en Pagada; solo puede avanzar a En progreso o regresar a Pendiente de pago",
		StatusDelivered:      "la orden está en Entregada; solo puede regresar a En camino",
	}
	for from, want := range cases {
		to := StatusDelivered
		if from == StatusDelivered {
			to = StatusPaid
		}
		if err := checkTransition(from, to); err == nil || err.Error() != want {
			t.Errorf("checkTransition(%q, %q) = %v, quería %q", from, to, err, want)
		}
	}
}

// Estas validaciones fallan antes de tocar Firestore, así que no hace falta repositorio.
func TestRejectsBeforeDatabase(t *testing.T) {
	svc := NewService(nil, nil)
	cases := []struct {
		name string
		call func() error
	}{
		{"estado desconocido", func() error {
			_, err := svc.UpdateStatus(context.Background(), "m1", "o1", UpdateStatusInput{Status: "EN proceso"})
			return err
		}},
		{"estado vacío", func() error {
			_, err := svc.UpdateStatus(context.Background(), "m1", "o1", UpdateStatusInput{})
			return err
		}},
		{"compra sin ancheta", func() error {
			_, err := svc.Create(context.Background(), "m1", "c1", CreateInput{Quantity: 1})
			return err
		}},
		{"compra con cantidad cero", func() error {
			_, err := svc.Create(context.Background(), "m1", "c1", CreateInput{AnchetaID: "a1"})
			return err
		}},
		{"dedicatoria demasiado larga", func() error {
			long := strings.Repeat("ñ", MaxGiftMessage+1)
			_, err := svc.Create(context.Background(), "m1", "c1", CreateInput{AnchetaID: "a1", Quantity: 1, GiftMessage: long})
			return err
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var ae *apperr.Error
			if err := tc.call(); !errors.As(err, &ae) || ae.Kind != apperr.KindInvalid {
				t.Fatalf("error = %v, quería 400", err)
			}
		})
	}
}

func TestPaymentReference(t *testing.T) {
	m, o, ok := parsePaymentReference(paymentReference("m1", "o1"))
	if !ok || m != "m1" || o != "o1" {
		t.Fatalf("ida y vuelta = %q, %q, %v", m, o, ok)
	}
	for _, ref := range []string{"", "m1", "m1/", "/o1", "m1/o1/x"} {
		if _, _, ok := parsePaymentReference(ref); ok {
			t.Errorf("parsePaymentReference(%q) aceptó una referencia inválida", ref)
		}
	}
}

func TestPaymentFits(t *testing.T) {
	pending := Order{ID: "o1", Status: StatusPendingPayment, Total: 170000}
	paid := mercadopago.Payment{ID: 9, Status: "approved", Amount: 170000, Currency: "COP"}

	cases := []struct {
		name     string
		order    Order
		payment  mercadopago.Payment
		write    bool
		conflict bool
	}{
		{"pendiente y por el total: se marca pagada", pending, paid, true, false},
		{"aviso repetido: ya está pagada", withStatus(pending, StatusPaid), paid, false, false},
		{"aviso tardío no la regresa a pagada", withStatus(pending, StatusInProgress), paid, false, false},
		{"monto distinto", pending, mercadopago.Payment{ID: 9, Amount: 1000, Currency: "COP"}, false, true},
		{"otra moneda", pending, mercadopago.Payment{ID: 9, Amount: 170000, Currency: "USD"}, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			write, err := paymentFits(tc.order, tc.payment)
			if write != tc.write {
				t.Errorf("escribe = %v, quería %v", write, tc.write)
			}
			var ae *apperr.Error
			if isConflict := errors.As(err, &ae) && ae.Kind == apperr.KindConflict; isConflict != tc.conflict {
				t.Errorf("error = %v, quería 409: %v", err, tc.conflict)
			}
		})
	}
}

func withStatus(o Order, status string) Order {
	o.Status = status
	return o
}

type fakePayments struct {
	payment mercadopago.Payment
	err     error
}

func (f fakePayments) CreateCheckout(context.Context, mercadopago.Checkout) (string, error) {
	return "https://mercadopago.example/checkout", nil
}

func (f fakePayments) Payment(context.Context, int) (mercadopago.Payment, error) {
	return f.payment, f.err
}

// Sin repositorio: si alguno de estos casos tocara Firestore, la prueba entraría en pánico.
func TestPaymentsBeforeDatabase(t *testing.T) {
	ctx := context.Background()

	t.Run("sin Mercado Pago no se abre el pago", func(t *testing.T) {
		_, err := NewService(nil, nil).Checkout(ctx, "m1", "c1", "o1")
		var ae *apperr.Error
		if !errors.As(err, &ae) || ae.Kind != apperr.KindConflict {
			t.Fatalf("error = %v, quería 409", err)
		}
	})

	t.Run("pago no aprobado: la orden sigue esperando", func(t *testing.T) {
		svc := NewService(nil, fakePayments{payment: mercadopago.Payment{ID: 1, Status: "pending", Reference: "m1/o1"}})
		if err := svc.ConfirmPayment(ctx, 1); err != nil {
			t.Fatalf("error = %v, quería nil", err)
		}
	})

	t.Run("pago aprobado sin orden conocida", func(t *testing.T) {
		svc := NewService(nil, fakePayments{payment: mercadopago.Payment{ID: 1, Status: "approved", Reference: "otra-cosa"}})
		var ae *apperr.Error
		if err := svc.ConfirmPayment(ctx, 1); !errors.As(err, &ae) || ae.Kind != apperr.KindInvalid {
			t.Fatalf("error = %v, quería 400 (definitivo, no se reintenta)", err)
		}
	})

	t.Run("Mercado Pago caído: error temporal", func(t *testing.T) {
		down := errors.New("timeout")
		svc := NewService(nil, fakePayments{err: down})
		var ae *apperr.Error
		if err := svc.ConfirmPayment(ctx, 1); !errors.Is(err, down) || errors.As(err, &ae) {
			t.Fatalf("error = %v, quería el error de Mercado Pago tal cual (500, se reintenta)", err)
		}
	})
}
