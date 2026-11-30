package merchants

import (
	"context"

	"cloud.google.com/go/firestore"

	"basket-bliss-backend/internal/platform/apperr"
	"basket-bliss-backend/internal/platform/database"
)

type Repository struct {
	db *firestore.Client
}

func NewRepository(db *firestore.Client) *Repository {
	return &Repository{db: db}
}

// CreateOrGet crea el merchant con el ID dado; si ya existe, devuelve el existente.
func (r *Repository) CreateOrGet(ctx context.Context, id string, m Merchant) (Merchant, error) {
	_, err := database.Merchants(r.db).Doc(id).Create(ctx, m)
	if database.IsAlreadyExists(err) {
		return r.Get(ctx, id)
	}
	if err != nil {
		return Merchant{}, err
	}
	m.ID = id
	return m, nil
}

func (r *Repository) Get(ctx context.Context, id string) (Merchant, error) {
	snap, err := database.Merchants(r.db).Doc(id).Get(ctx)
	if database.IsNotFound(err) {
		return Merchant{}, apperr.NotFound("el merchant %q no existe", id)
	}
	if err != nil {
		return Merchant{}, err
	}
	var m Merchant
	if err := snap.DataTo(&m); err != nil {
		return Merchant{}, err
	}
	m.ID = snap.Ref.ID
	return m, nil
}
