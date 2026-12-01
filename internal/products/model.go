package products

import "time"

// Product es un producto físico del merchant. Su stock es el inventario real y
// se descuenta al vender una ancheta que lo contiene.
type Product struct {
	ID        string    `json:"id" firestore:"-"`
	Name      string    `json:"name" firestore:"name"`
	Price     int64     `json:"price" firestore:"price"` // en pesos, sin decimales
	Stock     int       `json:"stock" firestore:"stock"`
	CreatedAt time.Time `json:"createdAt" firestore:"createdAt"`
}

type CreateInput struct {
	Name  string `json:"name"`
	Price int64  `json:"price"`
	Stock int    `json:"stock"`
}
