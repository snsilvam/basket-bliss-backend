// Package mercadopago cobra las órdenes con Checkout Pro, usando el SDK oficial de Mercado Pago.
//
// El customer paga en la página de Mercado Pago (init_point) y vuelve a la tienda. Mercado Pago
// avisa de cada pago al webhook (WebhookPath), configurado en Tus integraciones. El aviso pasa
// dos controles antes de tocar una orden: su firma (x-signature) tiene que cuadrar con la clave
// secreta de los webhooks, y el pago se vuelve a consultar con el access token, así que tampoco
// se confía en lo que diga el aviso.
package mercadopago

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/mercadopago/sdk-go/pkg/config"
	"github.com/mercadopago/sdk-go/pkg/mperror"
	"github.com/mercadopago/sdk-go/pkg/payment"
	"github.com/mercadopago/sdk-go/pkg/preference"
	"github.com/mercadopago/sdk-go/pkg/webhook"

	"basket-bliss-backend/internal/platform/apperr"
	"basket-bliss-backend/internal/platform/web"
)

// WebhookPath es donde Mercado Pago avisa de los pagos. No lleva token de Firebase: lo protege
// la firma del aviso.
const WebhookPath = "/api/webhooks/mercadopago"

// Currency es la moneda de los cobros: pesos colombianos.
const Currency = "COP"

type Client struct {
	preferences   preference.Client
	payments      payment.Client
	publicURL     string
	webhookSecret string
}

// New crea el cliente con el access token de la cuenta de Mercado Pago que recibe los pagos.
// webhookSecret es la clave secreta de los webhooks (Tus integraciones → Webhooks); vacía, el
// webhook rechaza todos los avisos. publicURL es la URL del sitio: de ahí salen las URLs de
// regreso del checkout.
func New(accessToken, webhookSecret, publicURL string) (*Client, error) {
	cfg, err := config.New(accessToken)
	if err != nil {
		return nil, err
	}
	return &Client{
		preferences:   preference.NewClient(cfg),
		payments:      payment.NewClient(cfg),
		publicURL:     strings.TrimRight(publicURL, "/"),
		webhookSecret: webhookSecret,
	}, nil
}

// Checkout es lo que se cobra: una ancheta, cuántas y a qué precio.
type Checkout struct {
	Reference string // external_reference: con ella el webhook encuentra la orden
	ItemID    string
	Title     string
	Quantity  int
	UnitPrice int64 // pesos enteros
}

// CreateCheckout crea la preferencia de pago y devuelve la URL de Mercado Pago a la que se
// lleva al customer.
func (c *Client) CreateCheckout(ctx context.Context, in Checkout) (string, error) {
	res, err := c.preferences.Create(ctx, preferenceRequest(c.publicURL, in))
	if err != nil {
		return "", fmt.Errorf("creando la preferencia de Mercado Pago: %w", err)
	}
	return res.InitPoint, nil
}

// preferenceRequest no lleva notification_url a propósito. Mercado Pago solo documenta la firma
// de los avisos del webhook configurado en Tus integraciones, y una notification_url en la
// preferencia tendría prioridad sobre ese webhook.
func preferenceRequest(publicURL string, in Checkout) preference.Request {
	back := publicURL + "/c/shop?pago="
	req := preference.Request{
		Items: []preference.ItemRequest{{
			ID:         in.ItemID,
			Title:      in.Title,
			Quantity:   in.Quantity,
			UnitPrice:  float64(in.UnitPrice),
			CurrencyID: Currency,
		}},
		ExternalReference: in.Reference,
		BackURLs: &preference.BackURLsRequest{
			Success: back + "aprobado",
			Pending: back + "pendiente",
			Failure: back + "rechazado",
		},
	}
	// Mercado Pago no regresa solo a localhost: en local (http) el customer vuelve con
	// "Volver al sitio".
	if strings.HasPrefix(publicURL, "https://") {
		req.AutoReturn = "approved"
	}
	return req
}

// Payment es lo que importa de un pago para confirmar una orden.
type Payment struct {
	ID        int
	Status    string // approved, pending, rejected, refunded...
	Reference string // external_reference de la preferencia
	Amount    float64
	Currency  string
}

func (p Payment) Approved() bool { return p.Status == "approved" }

// Payment consulta un pago en Mercado Pago. Si no existe, el error es apperr.NotFound.
func (c *Client) Payment(ctx context.Context, id int) (Payment, error) {
	res, err := c.payments.Get(ctx, id)
	if err != nil {
		var notFound *mperror.NotFoundError
		if errors.As(err, &notFound) {
			return Payment{}, apperr.NotFound("el pago %d no existe en Mercado Pago", id)
		}
		return Payment{}, fmt.Errorf("consultando el pago %d en Mercado Pago: %w", id, err)
	}
	return Payment{
		ID:        res.ID,
		Status:    res.Status,
		Reference: res.ExternalReference,
		Amount:    res.TransactionAmount,
		Currency:  res.CurrencyID,
	}, nil
}

// Webhook atiende los avisos de Mercado Pago en WebhookPath (?type=payment&data.id=123).
// confirm recibe el ID del pago, lo consulta y actualiza la orden.
//
// Responde:
//   - 401 si la firma no es válida o no hay clave configurada. No se hace nada más. Si la causa
//     es una clave mal configurada, Mercado Pago reintenta y el aviso entra cuando se corrija.
//   - 200 a lo que no se arregla reintentando: avisos que no son de pagos, IDs inválidos y
//     errores de apperr (pagos ajenos o que no cuadran). Quedan en el log.
//   - 500 si confirm falló por otra causa (Mercado Pago o Firestore caídos), para que
//     Mercado Pago reintente.
func (c *Client) Webhook(confirm func(ctx context.Context, paymentID int) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		// Mercado Pago firma data.id en minúsculas. El SDK lo documenta, pero v1.14.0 no lo
		// aplica, así que se hace aquí. Los IDs de pago son números y no cambian.
		dataID := strings.ToLower(q.Get("data.id"))

		if err := c.verifySignature(r, dataID); err != nil {
			slog.Warn("aviso de Mercado Pago rechazado: firma inválida",
				"reason", signatureReason(err), "requestId", r.Header.Get("x-request-id"), "dataId", dataID)
			web.Error(w, r, apperr.Unauthorized("firma inválida"))
			return
		}

		// Solo cuenta el data.id firmado: el ID nunca sale del cuerpo ni de otros parámetros.
		if q.Get("type") != "payment" {
			w.WriteHeader(http.StatusOK)
			return
		}
		id, err := strconv.Atoi(dataID)
		if err != nil || id <= 0 {
			slog.Warn("aviso de pago de Mercado Pago con un ID inválido", "dataId", dataID)
			w.WriteHeader(http.StatusOK)
			return
		}

		if err := confirm(r.Context(), id); err != nil {
			var ae *apperr.Error
			if !errors.As(err, &ae) {
				web.Error(w, r, err)
				return
			}
			slog.Warn("aviso de Mercado Pago sin efecto", "paymentId", id, "reason", ae.Message)
		}
		w.WriteHeader(http.StatusOK)
	}
}

var errNoWebhookSecret = errors.New("MP_WEBHOOK_SECRET no está configurada")

// verifySignature valida x-signature: un HMAC-SHA256 de data.id, x-request-id y ts con la
// clave secreta de los webhooks, comparado en tiempo constante (SDK, webhook.ValidateSignature).
//
// No se usa WithTolerance (vencimiento por ts). La documentación de Mercado Pago muestra ts en
// segundos y en milisegundos, y el SDK lo toma en milisegundos, así que una tolerancia podría
// rechazar todos los avisos buenos. Además, los reintentos pueden llegar horas después. Repetir
// un aviso válido no hace daño: el pago se vuelve a consultar y una orden pagada no cambia.
func (c *Client) verifySignature(r *http.Request, dataID string) error {
	// Sin clave no hay verificación posible: con una clave vacía, cualquiera puede firmar.
	if c.webhookSecret == "" {
		return errNoWebhookSecret
	}
	return webhook.ValidateSignature(r.Header.Get("x-signature"), r.Header.Get("x-request-id"), dataID, c.webhookSecret)
}

func signatureReason(err error) string {
	var se *webhook.SignatureError
	if errors.As(err, &se) {
		return string(se.Reason)
	}
	return err.Error()
}
