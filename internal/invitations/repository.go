package invitations

import (
	"context"
	"time"

	"cloud.google.com/go/firestore"

	"basket-bliss-backend/internal/customers"
	"basket-bliss-backend/internal/platform/apperr"
	"basket-bliss-backend/internal/platform/authn"
	"basket-bliss-backend/internal/platform/database"
)

type Repository struct {
	db *firestore.Client
}

func NewRepository(db *firestore.Client) *Repository {
	return &Repository{db: db}
}

func (r *Repository) Create(ctx context.Context, id string, inv Invitation) error {
	_, err := database.Invitations(r.db).Doc(id).Create(ctx, inv)
	return err
}

// Accept valida la invitación y crea el customer (con ID = uid) en una sola transacción.
// Devuelve el merchant de la invitación.
func (r *Repository) Accept(ctx context.Context, id string, u authn.User, c customers.Customer, now time.Time) (string, error) {
	var merchantID string
	err := r.db.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		ref := database.Invitations(r.db).Doc(id)
		snap, err := tx.Get(ref)
		if database.IsNotFound(err) {
			return apperr.NotFound("la invitación no existe")
		}
		if err != nil {
			return err
		}
		var inv Invitation
		if err := snap.DataTo(&inv); err != nil {
			return err
		}
		merchantID = inv.MerchantID

		switch {
		case inv.AcceptedBy == u.UID:
			return nil // reintento del mismo usuario
		case inv.AcceptedBy != "":
			return apperr.Conflict("esta invitación ya fue usada")
		case now.After(inv.ExpiresAt):
			return apperr.Invalid("la invitación venció; pide una nueva a la tienda")
		case u.Role == authn.RoleCustomer && u.MerchantID != inv.MerchantID:
			return apperr.Conflict("tu cuenta ya es customer de otra tienda")
		}

		if err := tx.Set(database.Customers(r.db, inv.MerchantID).Doc(u.UID), c); err != nil {
			return err
		}
		return tx.Update(ref, []firestore.Update{
			{Path: "acceptedBy", Value: u.UID},
			{Path: "acceptedAt", Value: now},
		})
	})
	return merchantID, err
}
