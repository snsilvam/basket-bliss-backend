package merchants

import (
	"net/http"

	"basket-bliss-backend/internal/platform/apperr"
	"basket-bliss-backend/internal/platform/authn"
	"basket-bliss-backend/internal/platform/photo"
	"basket-bliss-backend/internal/platform/web"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/merchants", h.create)
	mux.HandleFunc("GET /api/merchants/{merchantId}", h.get)
	mux.HandleFunc("PATCH /api/merchants/{merchantId}", h.update)
	mux.HandleFunc("PUT /api/merchants/{merchantId}/branding/{kind}", h.setImage)
	mux.HandleFunc("DELETE /api/merchants/{merchantId}/branding/{kind}", h.removeImage)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in CreateInput
	if err := web.Decode(w, r, &in); err != nil {
		web.Error(w, r, err)
		return
	}
	u, ok := authn.UserFrom(r.Context())
	if !ok {
		web.Error(w, r, apperr.Unauthorized("debes iniciar sesión"))
		return
	}
	m, err := h.svc.Onboard(r.Context(), u, in)
	if err != nil {
		web.Error(w, r, err)
		return
	}
	web.JSON(w, http.StatusCreated, m)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	m, err := h.svc.Get(r.Context(), r.PathValue("merchantId"))
	if err != nil {
		web.Error(w, r, err)
		return
	}
	web.JSON(w, http.StatusOK, m)
}

// update cambia el eslogan y el WhatsApp de la tienda (JSON).
func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	var in UpdateInput
	if err := web.Decode(w, r, &in); err != nil {
		web.Error(w, r, err)
		return
	}
	m, err := h.svc.Update(r.Context(), r.PathValue("merchantId"), in)
	if err != nil {
		web.Error(w, r, err)
		return
	}
	web.JSON(w, http.StatusOK, m)
}

// setImage recibe el logo o la portada (kind) en multipart/form-data, campo "image".
func (h *Handler) setImage(w http.ResponseWriter, r *http.Request) {
	file, err := photo.FromForm(w, r)
	if err != nil {
		web.Error(w, r, err)
		return
	}
	defer file.Close()
	m, err := h.svc.SetImage(r.Context(), r.PathValue("merchantId"), r.PathValue("kind"), file)
	if err != nil {
		web.Error(w, r, err)
		return
	}
	web.JSON(w, http.StatusOK, m)
}

func (h *Handler) removeImage(w http.ResponseWriter, r *http.Request) {
	m, err := h.svc.RemoveImage(r.Context(), r.PathValue("merchantId"), r.PathValue("kind"))
	if err != nil {
		web.Error(w, r, err)
		return
	}
	web.JSON(w, http.StatusOK, m)
}
