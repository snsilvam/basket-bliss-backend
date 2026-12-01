// Package bucket guarda archivos en un bucket de Cloud Storage con lectura pública.
package bucket

import (
	"context"
	"errors"
	"io"

	"cloud.google.com/go/storage"
)

// Los nombres de objeto llevan un ID aleatorio y nunca se sobrescriben, así que el navegador
// y la CDN pueden guardarlos para siempre.
const cacheControl = "public, max-age=31536000, immutable"

type Bucket struct {
	client *storage.Client
	name   string
}

func New(ctx context.Context, name string) (*Bucket, error) {
	client, err := storage.NewClient(ctx)
	if err != nil {
		return nil, err
	}
	return &Bucket{client: client, name: name}, nil
}

func (b *Bucket) Close() error { return b.client.Close() }

func (b *Bucket) Put(ctx context.Context, object, contentType string, r io.Reader) error {
	// Cancelar el contexto aborta la subida; cerrar el writer la confirmaría a medias.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	w := b.client.Bucket(b.name).Object(object).NewWriter(ctx)
	w.ContentType = contentType
	w.CacheControl = cacheControl
	if _, err := io.Copy(w, r); err != nil {
		return err
	}
	return w.Close()
}

// Delete no falla si el objeto ya no existe.
func (b *Bucket) Delete(ctx context.Context, object string) error {
	err := b.client.Bucket(b.name).Object(object).Delete(ctx)
	if errors.Is(err, storage.ErrObjectNotExist) {
		return nil
	}
	return err
}

func (b *Bucket) URL(object string) string {
	return "https://storage.googleapis.com/" + b.name + "/" + object
}
