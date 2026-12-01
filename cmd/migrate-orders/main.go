// migrate-orders mueve las órdenes del modelo anterior al actual, una sola vez:
//
//	antes:  merchants/{m}/customers/{c}/orders/{o}
//	ahora:  merchants/{m}/orders/{o}   (+ customerName, customerEmail, history, updatedAt)
//
// Sin -apply solo muestra lo que haría. Cada orden se mueve en su propia transacción
// (escribe la nueva y borra la vieja), así que se puede volver a correr sin duplicar nada.
// Usa el mismo .env y las mismas credenciales (ADC) que la API.
//
//	go run ./cmd/migrate-orders          # revisar
//	go run ./cmd/migrate-orders -apply   # mover
//
// Cuando ya no queden órdenes en la ruta anterior, este comando se puede borrar.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"cloud.google.com/go/firestore"

	"basket-bliss-backend/internal/customers"
	"basket-bliss-backend/internal/orders"
	"basket-bliss-backend/internal/platform/config"
	"basket-bliss-backend/internal/platform/database"
)

func main() {
	apply := flag.Bool("apply", false, "mover las órdenes (sin esto solo las lista)")
	flag.Parse()
	if err := run(context.Background(), *apply); err != nil {
		slog.Error("la migración falló", "err", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, apply bool) error {
	if err := config.LoadDotEnv(".env"); err != nil {
		return err
	}
	cfg := config.Load()
	db, err := database.Connect(ctx, cfg.ProjectID, cfg.DatabaseID)
	if err != nil {
		return err
	}
	defer db.Close()

	// Todas las colecciones "orders" de la base; solo interesan las que cuelgan de un customer.
	docs, err := db.CollectionGroup("orders").Select().Documents(ctx).GetAll()
	if err != nil {
		return err
	}
	moved := 0
	for _, snap := range docs {
		old := snap.Ref
		customer := old.Parent.Parent
		if customer == nil || customer.Parent.ID != "customers" {
			continue // ya está en merchants/{m}/orders
		}
		merchantID := customer.Parent.Parent.ID
		dst := database.Orders(db, merchantID).Doc(old.ID)
		fmt.Printf("%s\n  → %s\n", docPath(old), docPath(dst))
		if apply {
			if err := move(ctx, db, old, dst, customer); err != nil {
				return fmt.Errorf("moviendo %s: %w", docPath(old), err)
			}
		}
		moved++
	}

	switch {
	case moved == 0:
		fmt.Println("No hay órdenes en la ruta anterior. Nada que hacer.")
	case apply:
		fmt.Printf("Listo: %d órdenes movidas.\n", moved)
	default:
		fmt.Printf("%d órdenes por mover. Corre de nuevo con -apply para moverlas.\n", moved)
	}
	return nil
}

// docPath quita el prefijo projects/…/documents/ de la ruta del documento.
func docPath(ref *firestore.DocumentRef) string {
	_, p, _ := strings.Cut(ref.Path, "/documents/")
	return p
}

func move(ctx context.Context, db *firestore.Client, old, dst, customer *firestore.DocumentRef) error {
	return db.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		snaps, err := tx.GetAll([]*firestore.DocumentRef{old, customer})
		if err != nil {
			return err
		}
		if !snaps[0].Exists() {
			return nil // otra corrida ya la movió
		}
		var o orders.Order
		if err := snaps[0].DataTo(&o); err != nil {
			return err
		}
		if snaps[1].Exists() {
			var c customers.Customer
			if err := snaps[1].DataTo(&c); err != nil {
				return err
			}
			o.CustomerName, o.CustomerEmail = c.Name, c.Email
		}
		if o.CustomerID == "" {
			o.CustomerID = customer.ID
		}
		// Antes del módulo de órdenes toda orden nacía pendiente de pago y no se movía.
		if len(o.History) == 0 {
			o.History = []orders.StatusChange{{Status: orders.StatusPendingPayment, At: o.CreatedAt}}
		}
		if o.UpdatedAt.IsZero() {
			o.UpdatedAt = o.CreatedAt
		}
		if err := tx.Set(dst, o); err != nil {
			return err
		}
		return tx.Delete(old)
	})
}
