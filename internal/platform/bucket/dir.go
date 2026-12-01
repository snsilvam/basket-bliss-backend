package bucket

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
)

// Dir guarda las fotos en una carpeta local. Es solo para desarrollo: así se prueba el flujo
// completo sin un bucket de GCP. La API las sirve en URLPrefix (ver ServeHTTP).
type Dir struct {
	root string
}

// URLPrefix cae bajo /api/ para que el proxy de Vite la reenvíe igual que el resto de la API.
const URLPrefix = "/api/local-images/"

func NewDir(root string) (*Dir, error) {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, err
	}
	return &Dir{root: root}, nil
}

func (d *Dir) Put(_ context.Context, object, _ string, r io.Reader) error {
	path := filepath.Join(d.root, filepath.FromSlash(object))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		os.Remove(path)
		return err
	}
	return f.Close()
}

func (d *Dir) Delete(_ context.Context, object string) error {
	err := os.Remove(filepath.Join(d.root, filepath.FromSlash(object)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func (d *Dir) URL(object string) string { return URLPrefix + object }

// ServeHTTP sirve las fotos con el mismo Cache-Control que el bucket.
func (d *Dir) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", cacheControl)
	http.StripPrefix(URLPrefix, http.FileServerFS(os.DirFS(d.root))).ServeHTTP(w, r)
}
