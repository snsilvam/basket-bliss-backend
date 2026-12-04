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

// Update escribe los campos de texto de la tienda; un valor vacío borra el campo.
func (r *Repository) Update(ctx context.Context, id string, fields map[string]string) error {
	updates := make([]firestore.Update, 0, len(fields))
	for path, value := range fields {
		updates = append(updates, firestore.Update{Path: path, Value: valueOrDelete(value)})
	}
	_, err := database.Merchants(r.db).Doc(id).Update(ctx, updates)
	if database.IsNotFound(err) {
		return apperr.NotFound("el merchant %q no existe", id)
	}
	return err
}

// SetImage guarda imageID como el logo o la portada (field) y devuelve el que había antes,
// para que el servicio borre ese archivo. imageID vacío quita la foto.
func (r *Repository) SetImage(ctx context.Context, id, field, imageID string) (old string, err error) {
	err = r.db.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		ref := database.Merchants(r.db).Doc(id)
		snap, err := tx.Get(ref)
		if err != nil {
			if database.IsNotFound(err) {
				return apperr.NotFound("el merchant %q no existe", id)
			}
			return err
		}
		old = ""
		if v, err := snap.DataAt(field); err == nil {
			old, _ = v.(string)
		}
		return tx.Update(ref, []firestore.Update{{Path: field, Value: valueOrDelete(imageID)}})
	})
	return old, err
}

func valueOrDelete(v string) any {
	if v == "" {
		return firestore.Delete
	}
	return v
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
