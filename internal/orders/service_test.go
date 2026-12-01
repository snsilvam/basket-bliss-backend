package orders

import (
	"context"
	"errors"
	"testing"

	"basket-bliss-backend/internal/platform/apperr"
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
	svc := NewService(nil)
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
