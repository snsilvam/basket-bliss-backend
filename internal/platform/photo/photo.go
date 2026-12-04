// Package photo valida las fotos que suben los merchants (anchetas, logo y portada de la
// tienda) y define dónde se guardan.
package photo

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/http"

	"basket-bliss-backend/internal/platform/apperr"
)

const (
	MaxBytes = 5 << 20 // 5 MB por foto
	sniffLen = 512     // lo que lee http.DetectContentType
)

// Store es donde viven los archivos de las fotos (un bucket de Cloud Storage, o una carpeta
// local en desarrollo).
type Store interface {
	Put(ctx context.Context, object, contentType string, r io.Reader) error
	Delete(ctx context.Context, object string) error
	URL(object string) string
}

// Tipos aceptados según los primeros bytes del archivo, no según lo que diga el cliente.
var extByType = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
}

// Detect mira los primeros bytes del archivo y dice si es una foto aceptada.
func Detect(head []byte) (contentType, ext string, ok bool) {
	contentType = http.DetectContentType(head)
	ext, ok = extByType[contentType]
	return contentType, ext, ok
}

// Read lee el inicio de la foto para saber su tipo y devuelve un reader con la foto completa.
func Read(file io.Reader) (contentType, ext string, full io.Reader, err error) {
	head := make([]byte, sniffLen)
	n, err := io.ReadFull(file, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return "", "", nil, err
	}
	head = head[:n]
	contentType, ext, ok := Detect(head)
	if !ok {
		return "", "", nil, apperr.Invalid("la foto debe ser JPG, PNG o WebP")
	}
	return contentType, ext, io.MultiReader(bytes.NewReader(head), file), nil
}

// FromForm saca la foto del campo "image" de un multipart/form-data, con el límite de tamaño.
// El llamador cierra el archivo.
func FromForm(w http.ResponseWriter, r *http.Request) (multipart.File, error) {
	// Margen de 64 KB para los encabezados del multipart.
	r.Body = http.MaxBytesReader(w, r.Body, MaxBytes+64<<10)
	file, header, err := r.FormFile("image")
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return nil, apperr.Invalid("la foto no puede pesar más de 5 MB")
		}
		return nil, apperr.Invalid("envía la foto en el campo \"image\" (multipart/form-data)")
	}
	if header.Size > MaxBytes {
		file.Close()
		return nil, apperr.Invalid("la foto no puede pesar más de 5 MB")
	}
	return file, nil
}
