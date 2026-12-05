package anchetas

import (
	"net/http"

	"basket-bliss-backend/internal/platform/apperr"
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
	mux.HandleFunc("POST /api/merchants/{merchantId}/anchetas", h.create)
	mux.HandleFunc("GET /api/merchants/{merchantId}/anchetas", h.list)
	mux.HandleFunc("DELETE /api/merchants/{merchantId}/anchetas/{anchetaId}", h.delete)
	mux.HandleFunc("PATCH /api/merchants/{merchantId}/anchetas/{anchetaId}", h.update)
	mux.HandleFunc("POST /api/merchants/{merchantId}/anchetas/{anchetaId}/images", h.addImage)
	mux.HandleFunc("DELETE /api/merchants/{merchantId}/anchetas/{anchetaId}/images/{imageId}", h.removeImage)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	anchetaID := r.PathValue("anchetaId")
	if !web.ValidID(anchetaID) {
		web.Error(w, r, apperr.Invalid("ID de ancheta inválido"))
		return
	}
	if err := h.svc.Delete(r.Context(), r.PathValue("merchantId"), anchetaID); err != nil {
		web.Error(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in CreateInput
	if err := web.Decode(w, r, &in); err != nil {
		web.Error(w, r, err)
		return
	}
	a, err := h.svc.Create(r.Context(), r.PathValue("merchantId"), in)
	if err != nil {
		web.Error(w, r, err)
		return
	}
	web.JSON(w, http.StatusCreated, a)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.List(r.Context(), r.PathValue("merchantId"))
	if err != nil {
		web.Error(w, r, err)
		return
	}
	web.JSON(w, http.StatusOK, list)
}

// update cambia las ocasiones y/o el estado de una ancheta
// (JSON: {"occasions": [...], "status": "published|draft"}).
func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	anchetaID := r.PathValue("anchetaId")
	if !web.ValidID(anchetaID) {
		web.Error(w, r, apperr.Invalid("ID de ancheta inválido"))
		return
	}
	var in UpdateInput
	if err := web.Decode(w, r, &in); err != nil {
		web.Error(w, r, err)
		return
	}
	a, err := h.svc.Update(r.Context(), r.PathValue("merchantId"), anchetaID, in)
	if err != nil {
		web.Error(w, r, err)
		return
	}
	web.JSON(w, http.StatusOK, a)
}

// addImage recibe multipart/form-data con la foto en el campo "image".
func (h *Handler) addImage(w http.ResponseWriter, r *http.Request) {
	anchetaID := r.PathValue("anchetaId")
	if !web.ValidID(anchetaID) {
		web.Error(w, r, apperr.Invalid("ID de ancheta inválido"))
		return
	}
	file, err := photo.FromForm(w, r)
	if err != nil {
		web.Error(w, r, err)
		return
	}
	defer file.Close()

	img, err := h.svc.AddImage(r.Context(), r.PathValue("merchantId"), anchetaID, file)
	if err != nil {
		web.Error(w, r, err)
		return
	}
	web.JSON(w, http.StatusCreated, img)
}

func (h *Handler) removeImage(w http.ResponseWriter, r *http.Request) {
	anchetaID, imageID := r.PathValue("anchetaId"), r.PathValue("imageId")
	if !web.ValidID(anchetaID) || !web.ValidID(imageID) {
		web.Error(w, r, apperr.Invalid("ruta inválida"))
		return
	}
	if err := h.svc.RemoveImage(r.Context(), r.PathValue("merchantId"), anchetaID, imageID); err != nil {
		web.Error(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
