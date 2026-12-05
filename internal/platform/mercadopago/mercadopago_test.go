package mercadopago

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"basket-bliss-backend/internal/platform/apperr"
)

const (
	secret    = "clave-de-prueba"
	requestID = "bb56a2f1-6aae-46ac-982e-9dcd3581d08e"
	ts        = "1704908010"
)

// sign arma x-signature como lo documenta Mercado Pago, sin pasar por el SDK: HMAC-SHA256 en
// hex de "id:<data.id>;request-id:<x-request-id>;ts:<ts>;" con la clave secreta.
func sign(key, dataID string) string {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte("id:" + dataID + ";request-id:" + requestID + ";ts:" + ts + ";"))
	return "ts=" + ts + ",v1=" + hex.EncodeToString(mac.Sum(nil))
}

func notification(query, signature string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, WebhookPath+query, nil)
	if signature != "" {
		r.Header.Set("x-signature", signature)
	}
	r.Header.Set("x-request-id", requestID)
	return r
}

func TestWebhook(t *testing.T) {
	down := errors.New("Firestore no responde")

	cases := []struct {
		name       string
		secret     string // clave configurada en la API
		req        *http.Request
		confirmErr error
		wantStatus int
		wantID     int // 0 = confirm no debe llamarse
	}{
		{"firma válida: confirma el pago", secret,
			notification("?type=payment&data.id=123", sign(secret, "123")), nil, 200, 123},
		{"sin x-signature", secret,
			notification("?type=payment&data.id=123", ""), nil, 401, 0},
		{"firmado con otra clave", secret,
			notification("?type=payment&data.id=123", sign("otra-clave", "123")), nil, 401, 0},
		{"data.id cambiado después de firmar", secret,
			notification("?type=payment&data.id=999", sign(secret, "123")), nil, 401, 0},
		{"ts cambiado después de firmar", secret,
			notification("?type=payment&data.id=123", "ts=1704908011,"+sign(secret, "123")[len("ts="+ts+","):]), nil, 401, 0},
		{"sin clave configurada rechaza todo, incluso lo firmado con clave vacía", "",
			notification("?type=payment&data.id=123", sign("", "123")), nil, 401, 0},
		{"aviso firmado que no es de pagos", secret,
			notification("?type=merchant_order&data.id=123", sign(secret, "123")), nil, 200, 0},
		{"data.id en mayúsculas se firma en minúsculas", secret,
			notification("?type=payment&data.id=ABC", sign(secret, "abc")), nil, 200, 0},
		{"pago que no cuadra (apperr): 200, no se reintenta", secret,
			notification("?type=payment&data.id=123", sign(secret, "123")), apperr.Conflict("monto distinto"), 200, 123},
		{"falla temporal: 500, Mercado Pago reintenta", secret,
			notification("?type=payment&data.id=123", sign(secret, "123")), down, 500, 123},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &Client{webhookSecret: tc.secret}
			var got int
			confirm := func(_ context.Context, id int) error {
				got = id
				return tc.confirmErr
			}
			rec := httptest.NewRecorder()
			c.Webhook(confirm).ServeHTTP(rec, tc.req)

			if rec.Code != tc.wantStatus {
				t.Errorf("status = %d, quería %d", rec.Code, tc.wantStatus)
			}
			if got != tc.wantID {
				t.Errorf("confirm recibió el pago %d, quería %d (0 = no llamarlo)", got, tc.wantID)
			}
		})
	}
}

func TestPreferenceRequest(t *testing.T) {
	in := Checkout{Reference: "m1/o1", ItemID: "a1", Title: "Desayuno", Quantity: 2, UnitPrice: 85000}

	t.Run("sitio publicado", func(t *testing.T) {
		req := preferenceRequest("https://tienda.example", in)
		if req.ExternalReference != "m1/o1" {
			t.Errorf("external_reference = %q", req.ExternalReference)
		}
		it := req.Items[0]
		if it.Quantity != 2 || it.UnitPrice != 85000 || it.CurrencyID != "COP" {
			t.Errorf("item = %+v", it)
		}
		if req.BackURLs.Success != "https://tienda.example/c/shop?pago=aprobado" {
			t.Errorf("back_urls.success = %q", req.BackURLs.Success)
		}
		if req.AutoReturn != "approved" {
			t.Errorf("auto_return = %q", req.AutoReturn)
		}
	})

	t.Run("local sin https: sin regreso automático", func(t *testing.T) {
		req := preferenceRequest("http://localhost:5173", in)
		if req.AutoReturn != "" {
			t.Errorf("auto_return = %q, quería vacío", req.AutoReturn)
		}
		if req.BackURLs.Failure != "http://localhost:5173/c/shop?pago=rechazado" {
			t.Errorf("back_urls.failure = %q", req.BackURLs.Failure)
		}
	})

	t.Run("nunca lleva notification_url: los avisos llegan solo por el webhook firmado del panel", func(t *testing.T) {
		for _, url := range []string{"https://tienda.example", "http://localhost:5173"} {
			if req := preferenceRequest(url, in); req.NotificationURL != "" {
				t.Errorf("notification_url = %q con %s", req.NotificationURL, url)
			}
		}
	})
}
