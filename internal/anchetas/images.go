package anchetas

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"

	"basket-bliss-backend/internal/platform/apperr"
)

const (
	MaxImageBytes    = 5 << 20 // 5 MB por foto
	MaxImagesPerItem = 6
	sniffLen         = 512 // lo que lee http.DetectContentType
)

// ImageStore es donde viven los archivos de las fotos (un bucket de Cloud Storage).
type ImageStore interface {
	Put(ctx context.Context, object, contentType string, r io.Reader) error
	Delete(ctx context.Context, object string) error
	URL(object string) string
}

// Tipos aceptados según los primeros bytes del archivo, no según lo que diga el cliente.
var imageExt = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
}

// detectImage mira los primeros bytes del archivo y dice si es una foto aceptada.
func detectImage(head []byte) (contentType, ext string, ok bool) {
	contentType = http.DetectContentType(head)
	ext, ok = imageExt[contentType]
	return contentType, ext, ok
}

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

	head := make([]byte, sniffLen)
	n, err := io.ReadFull(file, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return Image{}, err
	}
	head = head[:n]
	contentType, ext, ok := detectImage(head)
	if !ok {
		return Image{}, apperr.Invalid("la foto debe ser JPG, PNG o WebP")
	}

	imageID := rand.Text() + ext
	object := imageObject(merchantID, anchetaID, imageID)
	if err := s.images.Put(ctx, object, contentType, io.MultiReader(bytes.NewReader(head), file)); err != nil {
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
