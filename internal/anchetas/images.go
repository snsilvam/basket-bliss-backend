package anchetas

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"log/slog"
	"slices"

	"basket-bliss-backend/internal/platform/apperr"
	"basket-bliss-backend/internal/platform/photo"
)

const MaxImagesPerItem = 6

// ImageStore es donde viven los archivos de las fotos (un bucket de Cloud Storage).
type ImageStore = photo.Store

func imageObject(merchantID, anchetaID, imageID string) string {
	return "merchants/" + merchantID + "/anchetas/" + anchetaID + "/" + imageID
}

// AddImage sube una foto al bucket y la agrega a la ancheta.
func (s *Service) AddImage(ctx context.Context, merchantID, anchetaID string, file io.Reader) (Image, error) {
	if s.images == nil {
		return Image{}, errors.New("IMAGES_BUCKET no está configurado")
	}
	a, err := s.repo.Get(ctx, merchantID, anchetaID)
	if err != nil {
		return Image{}, err
	}
	if len(a.ImageIDs) >= MaxImagesPerItem {
		return Image{}, apperr.Invalid("la ancheta ya tiene %d fotos, el máximo", MaxImagesPerItem)
	}

	contentType, ext, body, err := photo.Read(file)
	if err != nil {
		return Image{}, err
	}

	imageID := rand.Text() + ext
	object := imageObject(merchantID, anchetaID, imageID)
	if err := s.images.Put(ctx, object, contentType, body); err != nil {
		return Image{}, err
	}
	if err := s.repo.AddImage(ctx, merchantID, anchetaID, imageID); err != nil {
		// Sin registro en Firestore la foto quedaría huérfana en el bucket.
		if derr := s.images.Delete(context.WithoutCancel(ctx), object); derr != nil {
			slog.Error("no se pudo borrar la foto huérfana", "object", object, "err", derr)
		}
		return Image{}, err
	}
	return Image{ID: imageID, URL: s.images.URL(object)}, nil
}

// RemoveImage quita la foto de la ancheta y borra el archivo del bucket.
func (s *Service) RemoveImage(ctx context.Context, merchantID, anchetaID, imageID string) error {
	if s.images == nil {
		return errors.New("IMAGES_BUCKET no está configurado")
	}
	a, err := s.repo.Get(ctx, merchantID, anchetaID)
	if err != nil {
		return err
	}
	if !slices.Contains(a.ImageIDs, imageID) {
		return apperr.NotFound("la foto %q no existe en esta ancheta", imageID)
	}
	if err := s.repo.RemoveImage(ctx, merchantID, anchetaID, imageID); err != nil {
		return err
	}
	return s.images.Delete(ctx, imageObject(merchantID, anchetaID, imageID))
}

// withImageURLs llena Images a partir de ImageIDs para la respuesta.
func (s *Service) withImageURLs(merchantID string, a *Ancheta) {
	a.Images = make([]Image, 0, len(a.ImageIDs))
	if s.images == nil {
		return
	}
	for _, id := range a.ImageIDs {
		a.Images = append(a.Images, Image{ID: id, URL: s.images.URL(imageObject(merchantID, a.ID, id))})
	}
}
