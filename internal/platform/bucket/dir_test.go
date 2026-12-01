package bucket

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDir(t *testing.T) {
	d, err := NewDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	const object = "merchants/m1/anchetas/a1/FOTO.webp"

	if err := d.Put(ctx, object, "image/webp", strings.NewReader("RIFF....WEBP")); err != nil {
		t.Fatal(err)
	}
	url := d.URL(object)
	if url != "/api/local-images/"+object {
		t.Fatalf("URL() = %q", url)
	}

	rec := httptest.NewRecorder()
	d.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, url, nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "RIFF....WEBP" {
		t.Fatalf("GET %s = %d %q", url, rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "image/webp" {
		t.Errorf("Content-Type = %q, quería image/webp", got)
	}

	if err := d.Delete(ctx, object); err != nil {
		t.Fatal(err)
	}
	if err := d.Delete(ctx, object); err != nil {
		t.Fatalf("borrar dos veces no debe fallar: %v", err)
	}
	rec = httptest.NewRecorder()
	d.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, url, nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("después de borrar, GET = %d, quería 404", rec.Code)
	}
}
