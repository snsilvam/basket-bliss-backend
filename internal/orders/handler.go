package orders

import (
	"errors"
	"log/slog"
	"net/http"

	"basket-bliss-backend/internal/platform/apperr"
	"basket-bliss-backend/internal/platform/mercadopago"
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

// PaymentWebhook recibe los avisos de Mercado Pago en mercadopago.WebhookPath. Va fuera de
// authn.Require porque Mercado Pago no manda token de Firebase. Es seguro: ConfirmPayment no le
// cree al aviso, solo usa el ID para consultar el pago con el access token.
//
// Responde 200 a lo que no se arregla reintentando (avisos que no son de pagos, pagos ajenos o
// que no cuadran con la orden; estos quedan en el log) y 500 si falló Mercado Pago o Firestore,
// para que Mercado Pago vuelva a avisar.
func (h *Handler) PaymentWebhook(w http.ResponseWriter, r *http.Request) {
	id, ok := mercadopago.PaymentID(r)
	if !ok {
		w.WriteHeader(http.StatusOK)
		return
	}
	if err := h.svc.ConfirmPayment(r.Context(), id); err != nil {
		var ae *apperr.Error
		if !errors.As(err, &ae) {
			web.Error(w, r, err)
			return
		}
		slog.Warn("aviso de Mercado Pago sin efecto", "paymentId", id, "reason", ae.Message)
	}
	w.WriteHeader(http.StatusOK)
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
