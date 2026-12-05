package orders

import (
	"net/http"

	"basket-bliss-backend/internal/platform/web"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Register monta las rutas. Quién puede usar cada una lo decide authn.Authorize:
// las de customers/{customerId}/orders son del propio customer; las demás, del merchant.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/merchants/{merchantId}/customers/{customerId}/orders", h.create)
	mux.HandleFunc("GET /api/merchants/{merchantId}/customers/{customerId}/orders", h.listByCustomer)
	mux.HandleFunc("POST /api/merchants/{merchantId}/customers/{customerId}/orders/{orderId}/checkout", h.checkout)
	mux.HandleFunc("GET /api/merchants/{merchantId}/orders", h.list)
	mux.HandleFunc("PATCH /api/merchants/{merchantId}/orders/{orderId}", h.updateStatus)
}

func (h *Handler) checkout(w http.ResponseWriter, r *http.Request) {
	url, err := h.svc.Checkout(r.Context(), r.PathValue("merchantId"), r.PathValue("customerId"), r.PathValue("orderId"))
	if err != nil {
		web.Error(w, r, err)
		return
	}
	web.JSON(w, http.StatusOK, map[string]string{"url": url})
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in CreateInput
	if err := web.Decode(w, r, &in); err != nil {
		web.Error(w, r, err)
		return
	}
	o, err := h.svc.Create(r.Context(), r.PathValue("merchantId"), r.PathValue("customerId"), in)
	if err != nil {
		web.Error(w, r, err)
		return
	}
	web.JSON(w, http.StatusCreated, o)
}

func (h *Handler) listByCustomer(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.ListByCustomer(r.Context(), r.PathValue("merchantId"), r.PathValue("customerId"))
	if err != nil {
		web.Error(w, r, err)
		return
	}
	web.JSON(w, http.StatusOK, list)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.List(r.Context(), r.PathValue("merchantId"))
	if err != nil {
		web.Error(w, r, err)
		return
	}
	web.JSON(w, http.StatusOK, list)
}

func (h *Handler) updateStatus(w http.ResponseWriter, r *http.Request) {
	var in UpdateStatusInput
	if err := web.Decode(w, r, &in); err != nil {
		web.Error(w, r, err)
		return
	}
	o, err := h.svc.UpdateStatus(r.Context(), r.PathValue("merchantId"), r.PathValue("orderId"), in)
	if err != nil {
		web.Error(w, r, err)
		return
	}
	web.JSON(w, http.StatusOK, o)
}
