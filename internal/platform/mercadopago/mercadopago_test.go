package mercadopago

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPaymentID(t *testing.T) {
	cases := []struct {
		name  string
		query string
		body  string
		want  int
		ok    bool
	}{
		{"webhook", "?type=payment&data.id=123", "", 123, true},
		{"IPN", "?topic=payment&id=456", "", 456, true},
		{"solo en el cuerpo, id como texto", "", `{"type":"payment","data":{"id":"789"}}`, 789, true},
		{"solo en el cuerpo, id como número", "", `{"type":"payment","data":{"id":789}}`, 789, true},
		{"la URL manda sobre el cuerpo", "?type=payment&data.id=1", `{"type":"payment","data":{"id":"2"}}`, 1, true},
		{"merchant_order no es un pago", "?topic=merchant_order&id=99", "", 0, false},
		{"sin tipo", "?data.id=123", "", 0, false},
		{"sin id", "?type=payment", "", 0, false},
		{"id que no es número", "?type=payment&data.id=abc", "", 0, false},
		{"cuerpo que no es JSON", "", "hola", 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", WebhookPath+tc.query, strings.NewReader(tc.body))
			got, ok := PaymentID(r)
			if got != tc.want || ok != tc.ok {
				t.Fatalf("PaymentID = %d, %v; quería %d, %v", got, ok, tc.want, tc.ok)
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
		if req.NotificationURL != "https://tienda.example/api/webhooks/mercadopago" || req.AutoReturn != "approved" {
			t.Errorf("notification_url = %q, auto_return = %q", req.NotificationURL, req.AutoReturn)
		}
	})

	t.Run("local sin https: sin webhook ni regreso automático", func(t *testing.T) {
		req := preferenceRequest("http://localhost:5173", in)
		if req.NotificationURL != "" || req.AutoReturn != "" {
			t.Errorf("notification_url = %q, auto_return = %q; querían vacíos", req.NotificationURL, req.AutoReturn)
		}
		if req.BackURLs.Failure != "http://localhost:5173/c/shop?pago=rechazado" {
			t.Errorf("back_urls.failure = %q", req.BackURLs.Failure)
		}
	})
}
