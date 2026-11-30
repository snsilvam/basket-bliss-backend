package merchants

import "time"

type Merchant struct {
	ID        string    `json:"id" firestore:"-"`
	Name      string    `json:"name" firestore:"name"`
	Email     string    `json:"email" firestore:"email"`
	CreatedAt time.Time `json:"createdAt" firestore:"createdAt"`
}

// CreateInput es el registro del merchant. El email sale de la sesión de Firebase.
type CreateInput struct {
	Name string `json:"name"`
}
