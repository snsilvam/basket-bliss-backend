package invitations

import "time"

// Invitation se guarda en invitations/{sha256 del token}. El token en claro solo lo ve
// el merchant al crearla: quien lea la base de datos no puede usar las invitaciones.
type Invitation struct {
	MerchantID string    `firestore:"merchantId"`
	CreatedAt  time.Time `firestore:"createdAt"`
	ExpiresAt  time.Time `firestore:"expiresAt"`
	AcceptedBy string    `firestore:"acceptedBy"`
	AcceptedAt time.Time `firestore:"acceptedAt,omitempty"`
}

// Created es lo que recibe el merchant: el token para armar el enlace de invitación.
type Created struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type AcceptInput struct {
	Name string `json:"name"`
}

type Accepted struct {
	MerchantID string `json:"merchantId"`
	CustomerID string `json:"customerId"`
}
