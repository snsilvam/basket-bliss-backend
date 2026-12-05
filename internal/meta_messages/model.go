package meta_messages

import "time"

// Message es el modelo mínimo persistido para un mensaje entrante de una Facebook Page.
// Solo se guardan estos cinco campos; el payload original no se persiste.
type Message struct {
	PageID            string    `firestore:"pageId"`
	ExternalMessageID string    `firestore:"externalMessageId"`
	SenderID          string    `firestore:"senderId"`
	Text              string    `firestore:"text"`
	ReceivedAt        time.Time `firestore:"receivedAt"`
}

type webhookPayload struct {
	Object string         `json:"object"`
	Entry  []webhookEntry `json:"entry"`
}

type webhookEntry struct {
	ID        string           `json:"id"`
	Messaging []messagingEvent `json:"messaging"`
}

type messagingEvent struct {
	Sender    endpoint         `json:"sender"`
	Recipient endpoint         `json:"recipient"`
	Timestamp int64            `json:"timestamp"`
	Message   *incomingMessage `json:"message"`
}

type endpoint struct {
	ID string `json:"id"`
}

type incomingMessage struct {
	MID  string `json:"mid"`
	Text string `json:"text"`
}
