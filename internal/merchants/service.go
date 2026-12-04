package merchants

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"basket-bliss-backend/internal/platform/apperr"
	"basket-bliss-backend/internal/platform/authn"
	"basket-bliss-backend/internal/platform/photo"
)

type roleAssigner interface {
	Assign(ctx context.Context, uid, role, merchantID string) error
}

type Service struct {
	repo   *Repository
	roles  roleAssigner
	images photo.Store // nil si no hay bucket configurado: no se pueden subir el logo ni la portada
}

func NewService(repo *Repository, roles roleAssigner, images photo.Store) *Service {
	return &Service{repo: repo, roles: roles, images: images}
}

// Onboard es el flujo 1: el usuario con sesión registra su tienda y queda con rol merchant.
// El merchant usa el uid como ID, así que reintentar no crea duplicados.
func (s *Service) Onboard(ctx context.Context, u authn.User, in CreateInput) (Merchant, error) {
	if u.Role == authn.RoleMerchant {
		return s.Get(ctx, u.MerchantID)
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return Merchant{}, apperr.Invalid("el nombre es obligatorio")
	}
	if u.Email == "" {
		return Merchant{}, apperr.Invalid("tu cuenta no tiene email")
	}
	m, err := s.repo.CreateOrGet(ctx, u.UID, Merchant{
		Name:      name,
		Email:     strings.ToLower(u.Email),
		CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		return Merchant{}, err
	}
	if err := s.roles.Assign(ctx, u.UID, authn.RoleMerchant, m.ID); err != nil {
		return Merchant{}, fmt.Errorf("asignando rol merchant: %w", err)
	}
	s.withImageURLs(&m)
	return m, nil
}

func (s *Service) Get(ctx context.Context, id string) (Merchant, error) {
	m, err := s.repo.Get(ctx, id)
	if err != nil {
		return Merchant{}, err
	}
	s.withImageURLs(&m)
	return m, nil
}

// Update cambia el eslogan y el WhatsApp de la portada de la Tienda.
func (s *Service) Update(ctx context.Context, id string, in UpdateInput) (Merchant, error) {
	fields := map[string]string{}
	if in.Tagline != nil {
		tagline := strings.TrimSpace(*in.Tagline)
		if utf8.RuneCountInString(tagline) > MaxTagline {
			return Merchant{}, apperr.Invalid("el eslogan no puede tener más de %d caracteres", MaxTagline)
		}
		fields["tagline"] = tagline
	}
	if in.WhatsApp != nil {
		whatsapp, err := normalizeWhatsApp(*in.WhatsApp)
		if err != nil {
			return Merchant{}, err
		}
		fields["whatsapp"] = whatsapp
	}
	if len(fields) == 0 {
		return Merchant{}, apperr.Invalid("no hay nada que cambiar: envía tagline o whatsapp")
	}
	if err := s.repo.Update(ctx, id, fields); err != nil {
		return Merchant{}, err
	}
	return s.Get(ctx, id)
}

// normalizeWhatsApp deja solo los dígitos (acepta espacios, guiones, puntos, paréntesis y "+").
// El número va con indicativo del país porque así lo pide el enlace de wa.me. Vacío lo borra.
func normalizeWhatsApp(s string) (string, error) {
	const msg = "escribe el WhatsApp con el indicativo del país, por ejemplo 57 300 123 4567"
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case strings.ContainsRune(" -.()+", r):
		default:
			return "", apperr.Invalid(msg)
		}
	}
	digits := b.String()
	if digits == "" {
		return "", nil
	}
	if len(digits) < 11 || len(digits) > 15 || digits[0] == '0' {
		return "", apperr.Invalid(msg)
	}
	return digits, nil
}

func validImageKind(kind string) bool {
	return kind == ImageLogo || kind == ImageCover
}

func brandingObject(merchantID, imageID string) string {
	return "merchants/" + merchantID + "/branding/" + imageID
}

// SetImage sube el logo o la portada de la tienda y reemplaza la anterior, si había.
func (s *Service) SetImage(ctx context.Context, merchantID, kind string, file io.Reader) (Merchant, error) {
	if !validImageKind(kind) {
		return Merchant{}, apperr.NotFound("la tienda solo tiene foto %q y %q", ImageLogo, ImageCover)
	}
	if s.images == nil {
		return Merchant{}, errors.New("IMAGES_BUCKET no está configurado")
	}
	contentType, ext, body, err := photo.Read(file)
	if err != nil {
		return Merchant{}, err
	}

	imageID := rand.Text() + ext
	object := brandingObject(merchantID, imageID)
	if err := s.images.Put(ctx, object, contentType, body); err != nil {
		return Merchant{}, err
	}
	old, err := s.repo.SetImage(ctx, merchantID, kind, imageID)
	if err != nil {
		// Sin registro en Firestore la foto quedaría huérfana en el bucket.
		s.deleteObject(context.WithoutCancel(ctx), object)
		return Merchant{}, err
	}
	if old != "" {
		s.deleteObject(ctx, brandingObject(merchantID, old))
	}
	return s.Get(ctx, merchantID)
}

// RemoveImage quita el logo o la portada de la tienda y borra el archivo del bucket.
func (s *Service) RemoveImage(ctx context.Context, merchantID, kind string) (Merchant, error) {
	if !validImageKind(kind) {
		return Merchant{}, apperr.NotFound("la tienda solo tiene foto %q y %q", ImageLogo, ImageCover)
	}
	if s.images == nil {
		return Merchant{}, errors.New("IMAGES_BUCKET no está configurado")
	}
	old, err := s.repo.SetImage(ctx, merchantID, kind, "")
	if err != nil {
		return Merchant{}, err
	}
	if old != "" {
		s.deleteObject(ctx, brandingObject(merchantID, old))
	}
	return s.Get(ctx, merchantID)
}

// deleteObject borra una foto que ya no usa la tienda. Si falla, la foto queda huérfana en el
// bucket pero la tienda ya no la muestra: no vale la pena fallar la petición.
func (s *Service) deleteObject(ctx context.Context, object string) {
	if err := s.images.Delete(ctx, object); err != nil {
		slog.Error("no se pudo borrar la foto de la tienda", "object", object, "err", err)
	}
}

// withImageURLs llena LogoURL y CoverURL para la respuesta.
func (s *Service) withImageURLs(m *Merchant) {
	if s.images == nil {
		return
	}
	if m.LogoID != "" {
		m.LogoURL = s.images.URL(brandingObject(m.ID, m.LogoID))
	}
	if m.CoverID != "" {
		m.CoverURL = s.images.URL(brandingObject(m.ID, m.CoverID))
	}
}
