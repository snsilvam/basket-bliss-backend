package authn

import (
	"net/http"
	"testing"
)

func TestAllowed(t *testing.T) {
	nobody := User{UID: "n1"}
	merchant := User{UID: "m1", Role: RoleMerchant, MerchantID: "m1"}
	customer := User{UID: "c1", Role: RoleCustomer, MerchantID: "m1"}
	const get, post = http.MethodGet, http.MethodPost

	cases := []struct {
		name   string
		user   User
		method string
		path   string
		ok     bool
	}{
		{"cualquiera ve /me", nobody, get, "/api/me", true},
		{"sin rol registra merchant", nobody, post, "/api/merchants", true},
		{"merchant reintenta registro", merchant, post, "/api/merchants", true},
		{"customer no registra merchant", customer, post, "/api/merchants", false},
		{"nadie lista todos los merchants", merchant, get, "/api/merchants", false},
		{"sin rol acepta invitación", nobody, post, "/api/invitations/tok/accept", true},
		{"sin rol no entra a un merchant", nobody, get, "/api/merchants/m1/anchetas", false},

		{"merchant ve su tienda", merchant, get, "/api/merchants/m1", true},
		{"merchant crea productos", merchant, post, "/api/merchants/m1/products", true},
		{"merchant crea invitaciones", merchant, post, "/api/merchants/m1/invitations", true},
		{"merchant ve sus customers", merchant, get, "/api/merchants/m1/customers", true},
		{"merchant no entra a otro merchant", merchant, get, "/api/merchants/m2/products", false},
		{"merchant ve todas sus órdenes", merchant, get, "/api/merchants/m1/orders", true},
		{"merchant cambia el estado de una orden", merchant, http.MethodPatch, "/api/merchants/m1/orders/o1", true},
		{"merchant no cambia órdenes de otro", merchant, http.MethodPatch, "/api/merchants/m2/orders/o1", false},
		{"merchant sube fotos de anchetas", merchant, post, "/api/merchants/m1/anchetas/a1/images", true},
		{"merchant borra fotos de anchetas", merchant, http.MethodDelete, "/api/merchants/m1/anchetas/a1/images/i1.jpg", true},
		{"merchant no sube fotos a otro merchant", merchant, post, "/api/merchants/m2/anchetas/a1/images", false},
		{"merchant edita la portada de su tienda", merchant, http.MethodPatch, "/api/merchants/m1", true},
		{"merchant sube su logo", merchant, http.MethodPut, "/api/merchants/m1/branding/logo", true},
		{"merchant quita su portada", merchant, http.MethodDelete, "/api/merchants/m1/branding/cover", true},
		{"merchant no edita otra tienda", merchant, http.MethodPatch, "/api/merchants/m2", false},
		{"merchant cambia las ocasiones de una ancheta", merchant, http.MethodPatch, "/api/merchants/m1/anchetas/a1", true},

		{"customer ve su tienda", customer, get, "/api/merchants/m1", true},
		{"customer ve anchetas", customer, get, "/api/merchants/m1/anchetas", true},
		{"customer compra", customer, post, "/api/merchants/m1/customers/c1/orders", true},
		{"customer ve sus compras", customer, get, "/api/merchants/m1/customers/c1/orders", true},
		{"customer no ve compras de otro", customer, get, "/api/merchants/m1/customers/c2/orders", false},
		{"customer paga su compra", customer, post, "/api/merchants/m1/customers/c1/orders/o1/checkout", true},
		{"customer no paga compras de otro", customer, post, "/api/merchants/m1/customers/c2/orders/o1/checkout", false},
		{"customer no paga en otra tienda", customer, post, "/api/merchants/m2/customers/c1/orders/o1/checkout", false},
		{"customer no abre el pago con GET", customer, get, "/api/merchants/m1/customers/c1/orders/o1/checkout", false},
		{"customer no crea anchetas", customer, post, "/api/merchants/m1/anchetas", false},
		{"customer no cambia ocasiones", customer, http.MethodPatch, "/api/merchants/m1/anchetas/a1", false},
		{"customer no edita la tienda", customer, http.MethodPatch, "/api/merchants/m1", false},
		{"customer no sube el logo", customer, http.MethodPut, "/api/merchants/m1/branding/logo", false},
		{"customer no sube fotos", customer, post, "/api/merchants/m1/anchetas/a1/images", false},
		{"customer no borra fotos", customer, http.MethodDelete, "/api/merchants/m1/anchetas/a1/images/i1.jpg", false},
		{"customer no ve productos", customer, get, "/api/merchants/m1/products", false},
		{"customer no ve customers", customer, get, "/api/merchants/m1/customers", false},
		{"customer no invita", customer, post, "/api/merchants/m1/invitations", false},
		{"customer no entra a otra tienda", customer, get, "/api/merchants/m2/anchetas", false},
		{"customer no ve las órdenes del merchant", customer, get, "/api/merchants/m1/orders", false},
		{"customer no cambia el estado", customer, http.MethodPatch, "/api/merchants/m1/orders/o1", false},
		{"customer no cambia el estado de su compra", customer, http.MethodPatch, "/api/merchants/m1/customers/c1/orders", false},
		{"sin rol no ve órdenes", nobody, get, "/api/merchants/m1/orders", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := allowed(tc.user, tc.method, tc.path)
			if (err == nil) != tc.ok {
				t.Fatalf("allowed(%s %s) = %v, quería ok=%v", tc.method, tc.path, err, tc.ok)
			}
		})
	}
}
