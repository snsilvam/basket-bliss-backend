package anchetas

import "time"

// Item es un producto dentro de la ancheta. ProductName es una copia del nombre
// para poder mostrar la ancheta sin leer cada producto.
type Item struct {
	ProductID   string `json:"productId" firestore:"productId"`
	ProductName string `json:"productName" firestore:"productName"`
	Quantity    int    `json:"quantity" firestore:"quantity"`
}

type Ancheta struct {
	ID          string    `json:"id" firestore:"-"`
	Name        string    `json:"name" firestore:"name"`
	Description string    `json:"description" firestore:"description"`
	Price       int64     `json:"price" firestore:"price"` // en pesos, sin decimales
	Status      string    `json:"status" firestore:"status"`
	Items       []Item    `json:"items" firestore:"items"`
	CreatedAt   time.Time `json:"createdAt" firestore:"createdAt"`

	// Occasions son claves de la lista Occasions, en ese mismo orden. La Tienda las usa
	// como filtros.
	Occasions []string `json:"occasions" firestore:"occasions,omitempty"`

	// ImageIDs son los nombres de archivo de las fotos, en orden de subida. El objeto en el
	// bucket es imageObject(merchantId, anchetaId, imageId).
	ImageIDs []string `json:"-" firestore:"images"`
	// Images es lo que ve el front: ID y URL pública. Se calcula, no se guarda.
	Images []Image `json:"images" firestore:"-"`

	// Available es cuántas anchetas se pueden armar con el stock actual. Se calcula, no se guarda.
	Available int `json:"available" firestore:"-"`
	// Sold es cuántas unidades se han vendido en órdenes ya pagadas. Se calcula, no se guarda.
	Sold int `json:"sold" firestore:"-"`
}

// Occasions son las ocasiones con las que el merchant etiqueta sus anchetas. Las claves y su
// orden deben coincidir con OCCASIONS en el front (shared/lib/occasions.js).
var Occasions = []string{
	"cumpleanos",
	"amor-amistad",
	"dia-madre",
	"dia-padre",
	"navidad",
	"aniversario",
	"agradecimiento",
}

type Image struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}

type ItemInput struct {
	ProductID string `json:"productId"`
	Quantity  int    `json:"quantity"`
}

type CreateInput struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Price       int64       `json:"price"`
	Items       []ItemInput `json:"items"`
	Occasions   []string    `json:"occasions"`
	// Status es published (por defecto) o draft. Un borrador no se ve en la Tienda ni se puede comprar.
	Status string `json:"status"`
}

// UpdateInput cambia una ancheta ya registrada: sus ocasiones y/o su estado. Un campo
// ausente (nil) no se toca.
type UpdateInput struct {
	Occasions *[]string `json:"occasions"`
	Status    *string   `json:"status"`
}

const StatusPublished = "published"
const StatusDraft = "draft"
