package merchants

import "time"

type Merchant struct {
	ID    string `json:"id" firestore:"-"`
	Name  string `json:"name" firestore:"name"`
	Email string `json:"email" firestore:"email"`

	// Portada de la Tienda que ven los customers. Todo es opcional.
	Tagline  string `json:"tagline" firestore:"tagline,omitempty"`   // frase corta bajo el nombre
	WhatsApp string `json:"whatsapp" firestore:"whatsapp,omitempty"` // solo dígitos, con indicativo: 573001234567

	// LogoID y CoverID son los nombres de archivo en el bucket (ver brandingObject); el front
	// recibe las URLs, que se calculan y no se guardan.
	LogoID   string `json:"-" firestore:"logo,omitempty"`
	CoverID  string `json:"-" firestore:"cover,omitempty"`
	LogoURL  string `json:"logoUrl" firestore:"-"`
	CoverURL string `json:"coverUrl" firestore:"-"`

	CreatedAt time.Time `json:"createdAt" firestore:"createdAt"`
}

// CreateInput es el registro del merchant. El email sale de la sesión de Firebase.
type CreateInput struct {
	Name string `json:"name"`
}

// UpdateInput cambia los datos de la portada de la Tienda. Un campo ausente (nil) no se
// toca; vacío ("") lo borra.
type UpdateInput struct {
	Tagline  *string `json:"tagline"`
	WhatsApp *string `json:"whatsapp"`
}

// Fotos de la tienda: el logo y la portada. Son también el campo en Firestore.
const (
	ImageLogo  = "logo"
	ImageCover = "cover"
)

const MaxTagline = 120 // caracteres
