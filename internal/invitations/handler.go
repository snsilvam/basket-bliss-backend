package invitations

import (
	"net/http"

	"basket-bliss-backend/internal/platform/apperr"
	"basket-bliss-backend/internal/platform/authn"
	"basket-bliss-backend/internal/platform/web"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/merchants/{merchantId}/invitations", h.create)
	mux.HandleFunc("POST /api/invitations/{token}/accept", h.accept)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	inv, err := h.svc.Create(r.Context(), r.PathValue("merchantId"))
	if err != nil {
		web.Error(w, r, err)
		return
	}
	web.JSON(w, http.StatusCreated, inv)
}

func (h *Handler) accept(w http.ResponseWriter, r *http.Request) {
	u, ok := authn.UserFrom(r.Context())
	if !ok {
		web.Error(w, r, apperr.Unauthorized("debes iniciar sesión"))
		return
	}
	var in AcceptInput
	if err := web.Decode(w, r, &in); err != nil {
		web.Error(w, r, err)
		return
	}
	res, err := h.svc.Accept(r.Context(), u, r.PathValue("token"), in)
	if err != nil {
		web.Error(w, r, err)
		return
	}
	web.JSON(w, http.StatusOK, res)
}
