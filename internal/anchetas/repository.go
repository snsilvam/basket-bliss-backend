package anchetas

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

func (r *Repository) Create(ctx context.Context, merchantID string, a Ancheta) (Ancheta, error) {
	ref := database.Anchetas(r.db, merchantID).NewDoc()
	if _, err := ref.Create(ctx, a); err != nil {
		return Ancheta{}, err
	}
	a.ID = ref.ID
	return a, nil
}

func (r *Repository) List(ctx context.Context, merchantID string) ([]Ancheta, error) {
	docs, err := database.Anchetas(r.db, merchantID).OrderBy("createdAt", firestore.Asc).Documents(ctx).GetAll()
	if err != nil {
		return nil, err
	}
	out := make([]Ancheta, 0, len(docs))
	for _, d := range docs {
		var a Ancheta
		if err := d.DataTo(&a); err != nil {
			return nil, err
		}
		a.ID = d.Ref.ID
		out = append(out, a)
	}
	return out, nil
}

func (r *Repository) Get(ctx context.Context, merchantID, anchetaID string) (Ancheta, error) {
	snap, err := database.Anchetas(r.db, merchantID).Doc(anchetaID).Get(ctx)
	if err != nil {
		if database.IsNotFound(err) {
			return Ancheta{}, apperr.NotFound("la ancheta %q no existe", anchetaID)
		}
		return Ancheta{}, err
	}
	var a Ancheta
	if err := snap.DataTo(&a); err != nil {
		return Ancheta{}, err
	}
	a.ID = snap.Ref.ID
	return a, nil
}

func (r *Repository) Delete(ctx context.Context, merchantID, anchetaID string) error {
	_, err := database.Anchetas(r.db, merchantID).Doc(anchetaID).Delete(ctx)
	if database.IsNotFound(err) {
		return apperr.NotFound("la ancheta %q no existe", anchetaID)
	}
	return err
}

// Update aplica los cambios a la ancheta (por ejemplo occasions y status).
func (r *Repository) Update(ctx context.Context, merchantID, anchetaID string, updates []firestore.Update) error {
	_, err := database.Anchetas(r.db, merchantID).Doc(anchetaID).Update(ctx, updates)
	if database.IsNotFound(err) {
		return apperr.NotFound("la ancheta %q no existe", anchetaID)
	}
	return err
}

func (r *Repository) AddImage(ctx context.Context, merchantID, anchetaID, imageID string) error {
	return r.updateImages(ctx, merchantID, anchetaID, firestore.ArrayUnion(imageID))
}

func (r *Repository) RemoveImage(ctx context.Context, merchantID, anchetaID, imageID string) error {
	return r.updateImages(ctx, merchantID, anchetaID, firestore.ArrayRemove(imageID))
}

func (r *Repository) updateImages(ctx context.Context, merchantID, anchetaID string, op any) error {
	_, err := database.Anchetas(r.db, merchantID).Doc(anchetaID).Update(ctx, []firestore.Update{{Path: "images", Value: op}})
	if database.IsNotFound(err) {
		return apperr.NotFound("la ancheta %q no existe", anchetaID)
	}
	return err
}
