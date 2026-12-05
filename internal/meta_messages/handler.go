package meta_messages

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"basket-bliss-backend/internal/platform/apperr"
	"basket-bliss-backend/internal/platform/web"
)

const webhookPath = "/api/webhooks/meta"

type Handler struct {
	repo        *Repository
	appSecret   string
	verifyToken string
}

func NewHandler(repo *Repository, appSecret, verifyToken string) *Handler {
	return &Handler{repo: repo, appSecret: appSecret, verifyToken: verifyToken}
}

func (h *Handler) Verify(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("hub.mode") != "subscribe" ||
		r.URL.Query().Get("hub.verify_token") != h.verifyToken || h.verifyToken == "" {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(r.URL.Query().Get("hub.challenge")))
}

func (h *Handler) Receive(w http.ResponseWriter, r *http.Request) {
	if h.appSecret == "" {
		web.Error(w, r, apperr.Invalid("META_APP_SECRET no está configurado"))
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		web.Error(w, r, apperr.Invalid("el cuerpo del webhook no es válido"))
		return
	}
	if !validSignature(body, r.Header.Get("X-Hub-Signature-256"), h.appSecret) {
		web.Error(w, r, apperr.Unauthorized("firma de Meta inválida"))
		return
	}

	var payload webhookPayload
	if err := json.Unmarshal(body, &payload); err != nil || payload.Object != "page" {
		web.Error(w, r, apperr.Invalid("el webhook no corresponde a una Facebook Page"))
		return
	}
	for _, entry := range payload.Entry {
		for _, event := range entry.Messaging {
			if event.Message == nil || strings.TrimSpace(event.Message.MID) == "" || strings.TrimSpace(event.Sender.ID) == "" {
				continue
			}
			pageID := event.Recipient.ID
			if pageID == "" {
				pageID = entry.ID
			}
			if pageID == "" {
				continue
			}
			if err := h.repo.Save(r.Context(), Message{
				PageID:            pageID,
				ExternalMessageID: event.Message.MID,
				SenderID:          event.Sender.ID,
				Text:              event.Message.Text,
				ReceivedAt:        eventTime(event.Timestamp),
			}); err != nil {
				web.Error(w, r, err)
				return
			}
		}
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("EVENT_RECEIVED"))
}

func validSignature(body []byte, header, secret string) bool {
	if !strings.HasPrefix(header, "sha256=") {
		return false
	}
	provided, err := hex.DecodeString(strings.TrimPrefix(header, "sha256="))
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return subtle.ConstantTimeCompare(provided, mac.Sum(nil)) == 1
}

func eventTime(timestamp int64) time.Time {
	if timestamp <= 0 {
		return time.Now().UTC()
	}
	if timestamp >= 1_000_000_000_000 {
		return time.UnixMilli(timestamp).UTC()
	}
	return time.Unix(timestamp, 0).UTC()
}
