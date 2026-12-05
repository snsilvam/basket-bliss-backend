package meta_messages

import (
	"context"
	"crypto/sha256"
	"encoding/hex"

	"cloud.google.com/go/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"basket-bliss-backend/internal/platform/database"
)

type Repository struct {
	db *firestore.Client
}

func NewRepository(db *firestore.Client) *Repository {
	return &Repository{db: db}
}

// Save crea el mensaje una sola vez. Meta puede reenviar el mismo evento, por eso
// el ID determinista evita duplicados sin guardar el payload completo.
func (r *Repository) Save(ctx context.Context, message Message) error {
	hash := sha256.Sum256([]byte(message.PageID + "\x00" + message.ExternalMessageID))
	docID := hex.EncodeToString(hash[:])
	_, err := database.MetaMessages(r.db).Doc(docID).Create(ctx, message)
	if status.Code(err) == codes.AlreadyExists {
		return nil
	}
	return err
}
