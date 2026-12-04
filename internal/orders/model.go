package orders

import "time"

// Ciclo de vida de una orden. La orden nace en pending_payment (con el stock ya descontado).
// Pasa a paid sola cuando Mercado Pago aprueba el pago (o a mano, si se pagó por otro medio);
// de ahí en adelante el merchant la avanza a mano.
const (
	StatusPendingPayment = "pending_payment"
	StatusPaid           = "paid"
	StatusInProgress     = "in_progress"
	StatusInTransit      = "in_transit"
	StatusDelivered      = "delivered"
)

// Flow es el orden de los estados: el merchant avanza un paso o regresa uno.
var Flow = []string{StatusPendingPayment, StatusPaid, StatusInProgress, StatusInTransit, StatusDelivered}

// PaidStatuses son los estados de una orden ya pagada: cuentan como vendidas.
var PaidStatuses = []string{StatusPaid, StatusInProgress, StatusInTransit, StatusDelivered}

// MaxGiftMessage es el largo máximo de la dedicatoria, en caracteres.
const MaxGiftMessage = 300

// labels son los nombres que ve el usuario; se usan en los mensajes de error.
var labels = map[string]string{
	StatusPendingPayment: "Pendiente de pago",
	StatusPaid:           "Pagada",
	StatusInProgress:     "En progreso",
	StatusInTransit:      "En camino",
	StatusDelivered:      "Entregada",
}

type Order struct {
	ID            string         `json:"id" firestore:"-"`
	CustomerID    string         `json:"customerId" firestore:"customerId"`
	CustomerName  string         `json:"customerName" firestore:"customerName"`
	CustomerEmail string         `json:"customerEmail" firestore:"customerEmail"`
	AnchetaID     string         `json:"anchetaId" firestore:"anchetaId"`
	AnchetaName   string         `json:"anchetaName" firestore:"anchetaName"`
	Quantity      int            `json:"quantity" firestore:"quantity"`
	UnitPrice     int64          `json:"unitPrice" firestore:"unitPrice"`
	Total         int64          `json:"total" firestore:"total"`
	Status        string         `json:"status" firestore:"status"`
	GiftMessage   string         `json:"giftMessage,omitempty" firestore:"giftMessage,omitempty"` // dedicatoria para la tarjeta
	PaymentID     string         `json:"paymentId,omitempty" firestore:"paymentId,omitempty"`     // pago de Mercado Pago que la pagó
	History       []StatusChange `json:"history" firestore:"history"`
	CreatedAt     time.Time      `json:"createdAt" firestore:"createdAt"`
	UpdatedAt     time.Time      `json:"updatedAt" firestore:"updatedAt"`
}

// StatusChange es una entrada del historial: a qué estado pasó la orden y cuándo.
type StatusChange struct {
	Status string    `json:"status" firestore:"status"`
	At     time.Time `json:"at" firestore:"at"`
}

type CreateInput struct {
	AnchetaID   string `json:"anchetaId"`
	Quantity    int    `json:"quantity"`
	GiftMessage string `json:"giftMessage"` // opcional
}

type UpdateStatusInput struct {
	Status string `json:"status"`
}
