// Package mercadopago cobra las órdenes con Checkout Pro, usando el SDK oficial de Mercado Pago.
//
// El customer paga en la página de Mercado Pago (init_point) y vuelve a la tienda. Mercado Pago
// avisa de cada pago al webhook (WebhookPath); ahí el pago se vuelve a consultar con el access
// token, así que no se confía en lo que diga el aviso.
package mercadopago

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/mercadopago/sdk-go/pkg/config"
	"github.com/mercadopago/sdk-go/pkg/mperror"
	"github.com/mercadopago/sdk-go/pkg/payment"
	"github.com/mercadopago/sdk-go/pkg/preference"

	"basket-bliss-backend/internal/platform/apperr"
)

// WebhookPath es donde Mercado Pago avisa de los pagos. Es público: no lleva token de Firebase.
const WebhookPath = "/api/webhooks/mercadopago"

// Currency es la moneda de los cobros: pesos colombianos.
const Currency = "COP"

type Client struct {
	preferences preference.Client
	payments    payment.Client
	publicURL   string
}

// New crea el cliente con el access token de la cuenta de Mercado Pago que recibe los pagos.
// publicURL es la URL del sitio (Firebase Hosting): de ahí salen las URLs de regreso del
// checkout y la del webhook.
func New(accessToken, publicURL string) (*Client, error) {
	cfg, err := config.New(accessToken)
	if err != nil {
		return nil, err
	}
	return &Client{
		preferences: preference.NewClient(cfg),
		payments:    payment.NewClient(cfg),
		publicURL:   strings.TrimRight(publicURL, "/"),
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
	// Mercado Pago no puede llamar a localhost ni regresar solo a él. En local (http) se omiten
	// el webhook y el regreso automático: el customer vuelve con "Volver al sitio" y el merchant
	// marca la orden pagada a mano.
	if strings.HasPrefix(publicURL, "https://") {
		req.NotificationURL = publicURL + WebhookPath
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

// PaymentID saca el ID del pago de un aviso de Mercado Pago. Los webhooks traen
// ?type=payment&data.id=123, y el formato anterior (IPN), ?topic=payment&id=123; si faltan en
// la URL, se buscan en el cuerpo JSON. Los demás avisos (merchant_order, etc.) dan false.
func PaymentID(r *http.Request) (int, bool) {
	var body struct {
		Type string `json:"type"`
		Data struct {
			ID json.Number `json:"id"` // llega como "123" o como 123
		} `json:"data"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&body)

	q := r.URL.Query()
	if cmp.Or(q.Get("type"), q.Get("topic"), body.Type) != "payment" {
		return 0, false
	}
	id, err := strconv.Atoi(cmp.Or(q.Get("data.id"), q.Get("id"), body.Data.ID.String()))
	return id, err == nil && id > 0
}
