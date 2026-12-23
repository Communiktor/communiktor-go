package communiktor

import (
	"context"
	"iter"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// Messages sends, cancels and reads messages. Each send gives the identifier
// of the message, found again in the webhooks.
type Messages struct{ client *Client }

// TextMessage and the other messages share these fields:
//   - Receiver: a phone number with its country code (237690000000), or the id of a group with Group;
//   - Instance: the number that sends, the one of the client by default;
//   - SendsAt: sends later;
//   - ReplyTo: the message this one answers, the id of a received or of a sent one;
//   - Metadata: yours, given back in the webhooks of this message;
//   - IdempotencyKey: yours, 1 to 255 characters such as an order number. For 24 hours, the same message with the same key leaves once.
type TextMessage struct {
	Receiver       string         `json:"receiver"`
	Text           string         `json:"text"`
	Instance       string         `json:"instance"`
	SendsAt        time.Time      `json:"sendsAt,omitzero"`
	ReplyTo        string         `json:"replyTo,omitempty"`
	Group          bool           `json:"group,omitempty"`
	Metadata       map[string]any `json:"metadata,omitempty"`
	IdempotencyKey string         `json:"-"`
}

// TemplateMessage is a template approved by Meta. Official numbers only: the
// way to write first to someone.
type TemplateMessage struct {
	Receiver string `json:"receiver"`
	Template string `json:"template"`
	// As shown in the dashboard: fr, en_US, pt_BR...
	Language string `json:"language"`
	// Values of {{1}}, {{2}}... in the text, in order.
	Variables []string `json:"variables,omitempty"`
	// For a header that changes: its text, or the link of its file.
	Header *Header `json:"header,omitempty"`
	// Values of the buttons that change.
	Buttons []Button `json:"buttons,omitempty"`
	// Instead of the variables, the header and the buttons: a value for each of the
	// Fields of the template, by its key.
	Values         map[string]string `json:"values,omitempty"`
	Instance       string            `json:"instance"`
	SendsAt        time.Time         `json:"sendsAt,omitzero"`
	ReplyTo        string            `json:"replyTo,omitempty"`
	Metadata       map[string]any    `json:"metadata,omitempty"`
	IdempotencyKey string            `json:"-"`
}

// Header of a template.
type Header struct {
	Text     string `json:"text,omitempty"`
	URL      string `json:"url,omitempty"`
	Filename string `json:"filename,omitempty"`
}

// Button of a template, by position: the first is 0.
type Button struct {
	Index int    `json:"index"`
	Value string `json:"value"`
}

// ImageMessage sends the image at URL, a public link.
type ImageMessage struct {
	Receiver string `json:"receiver"`
	URL      string `json:"url"`
	Caption  string `json:"caption,omitempty"`
	// The receiver can open it only once.
	ViewOnce       bool           `json:"viewOnce,omitempty"`
	Instance       string         `json:"instance"`
	SendsAt        time.Time      `json:"sendsAt,omitzero"`
	ReplyTo        string         `json:"replyTo,omitempty"`
	Group          bool           `json:"group,omitempty"`
	Metadata       map[string]any `json:"metadata,omitempty"`
	IdempotencyKey string         `json:"-"`
}

// VideoMessage sends the video at URL.
type VideoMessage struct {
	Receiver string `json:"receiver"`
	URL      string `json:"url"`
	Caption  string `json:"caption,omitempty"`
	// Plays in a loop, without sound.
	AsGIF bool `json:"asGif,omitempty"`
	// Round video note.
	AsNote         bool           `json:"asNote,omitempty"`
	ViewOnce       bool           `json:"viewOnce,omitempty"`
	Instance       string         `json:"instance"`
	SendsAt        time.Time      `json:"sendsAt,omitzero"`
	ReplyTo        string         `json:"replyTo,omitempty"`
	Group          bool           `json:"group,omitempty"`
	Metadata       map[string]any `json:"metadata,omitempty"`
	IdempotencyKey string         `json:"-"`
}

// AudioMessage sends the audio at URL.
type AudioMessage struct {
	Receiver string `json:"receiver"`
	URL      string `json:"url"`
	// Voice note.
	AsNote         bool           `json:"asNote,omitempty"`
	ViewOnce       bool           `json:"viewOnce,omitempty"`
	Instance       string         `json:"instance"`
	SendsAt        time.Time      `json:"sendsAt,omitzero"`
	ReplyTo        string         `json:"replyTo,omitempty"`
	Group          bool           `json:"group,omitempty"`
	Metadata       map[string]any `json:"metadata,omitempty"`
	IdempotencyKey string         `json:"-"`
}

// DocumentMessage sends the file at URL.
type DocumentMessage struct {
	Receiver string `json:"receiver"`
	URL      string `json:"url"`
	// Name shown to the receiver.
	Filename       string         `json:"filename,omitempty"`
	Caption        string         `json:"caption,omitempty"`
	ViewOnce       bool           `json:"viewOnce,omitempty"`
	Instance       string         `json:"instance"`
	SendsAt        time.Time      `json:"sendsAt,omitzero"`
	ReplyTo        string         `json:"replyTo,omitempty"`
	Group          bool           `json:"group,omitempty"`
	Metadata       map[string]any `json:"metadata,omitempty"`
	IdempotencyKey string         `json:"-"`
}

// LocationMessage sends a place on the map.
type LocationMessage struct {
	Receiver       string         `json:"receiver"`
	Location       Location       `json:"location"`
	Instance       string         `json:"instance"`
	SendsAt        time.Time      `json:"sendsAt,omitzero"`
	ReplyTo        string         `json:"replyTo,omitempty"`
	Group          bool           `json:"group,omitempty"`
	Metadata       map[string]any `json:"metadata,omitempty"`
	IdempotencyKey string         `json:"-"`
}

// Location is a place on the map.
type Location struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Name      string  `json:"name,omitempty"`
	Address   string  `json:"address,omitempty"`
}

// ContactMessage sends a contact card.
type ContactMessage struct {
	Receiver string      `json:"receiver"`
	Contact  ContactCard `json:"contact"`
	// Shown on the message. Default: the full name of the contact.
	Name           string         `json:"name"`
	Instance       string         `json:"instance"`
	SendsAt        time.Time      `json:"sendsAt,omitzero"`
	ReplyTo        string         `json:"replyTo,omitempty"`
	Group          bool           `json:"group,omitempty"`
	Metadata       map[string]any `json:"metadata,omitempty"`
	IdempotencyKey string         `json:"-"`
}

// ContactCard is what a contact card holds.
type ContactCard struct {
	Fullname     string `json:"fullname"`
	Phone        string `json:"phone"`
	WAID         string `json:"waid,omitempty"`
	Organization string `json:"organization,omitempty"`
	Title        string `json:"title,omitempty"`
	Email        string `json:"email,omitempty"`
	URL          string `json:"url,omitempty"`
	Address      string `json:"address,omitempty"`
	Note         string `json:"note,omitempty"`
}

func (m *Messages) send(ctx context.Context, kind string, instance *string, key string, message any) (string, error) {
	if err := m.client.fill(instance); err != nil {
		return "", err
	}
	var sent struct {
		Message string `json:"message"`
	}
	if err := m.client.RequestWithKey(ctx, key, http.MethodPost, "/messages/"+kind, message, &sent); err != nil {
		return "", err
	}
	if sent.Message == "" {
		return "", &Error{Status: http.StatusOK, Message: "the answer could not be read. The message may have left: check before you send it again", Uncertain: true}
	}
	return sent.Message, nil
}

// Text sends a text.
func (m *Messages) Text(ctx context.Context, message TextMessage) (string, error) {
	return m.send(ctx, "text", &message.Instance, message.IdempotencyKey, &message)
}

// Template sends a template approved by Meta, from an official number.
func (m *Messages) Template(ctx context.Context, message TemplateMessage) (string, error) {
	return m.send(ctx, "template", &message.Instance, message.IdempotencyKey, &message)
}

// Image sends an image.
func (m *Messages) Image(ctx context.Context, message ImageMessage) (string, error) {
	return m.send(ctx, "image", &message.Instance, message.IdempotencyKey, &message)
}

// Video sends a video.
func (m *Messages) Video(ctx context.Context, message VideoMessage) (string, error) {
	return m.send(ctx, "video", &message.Instance, message.IdempotencyKey, &message)
}

// Audio sends an audio file or a voice note.
func (m *Messages) Audio(ctx context.Context, message AudioMessage) (string, error) {
	return m.send(ctx, "audio", &message.Instance, message.IdempotencyKey, &message)
}

// Document sends a file.
func (m *Messages) Document(ctx context.Context, message DocumentMessage) (string, error) {
	return m.send(ctx, "document", &message.Instance, message.IdempotencyKey, &message)
}

// Location sends a place on the map.
func (m *Messages) Location(ctx context.Context, message LocationMessage) (string, error) {
	return m.send(ctx, "location", &message.Instance, message.IdempotencyKey, &message)
}

// Contact sends a contact card.
func (m *Messages) Contact(ctx context.Context, message ContactMessage) (string, error) {
	if message.Name == "" {
		message.Name = message.Contact.Fullname
	}
	return m.send(ctx, "vcard", &message.Instance, message.IdempotencyKey, &message)
}

// Cancel cancels a scheduled message. Refused with 404 once it left.
func (m *Messages) Cancel(ctx context.Context, message string, instance ...string) error {
	return m.client.about(ctx, "/messages/cancel", one(instance), map[string]any{"message": message}, nil)
}

// IncomingMessage is a message received. A field that WhatsApp did not give is empty.
type IncomingMessage struct {
	ID string `json:"id"`
	// text, image, video, audio, document, location or vcard.
	Type      string    `json:"type"`
	Text      string    `json:"text"`
	MIME      string    `json:"mime"`
	Sender    string    `json:"sender"`
	Name      string    `json:"name"`
	Timestamp time.Time `json:"timestamp"`
	ReplyTo   string    `json:"reply_to"`
	Media     *Media    `json:"media"`
	Location  *Location `json:"location"`
	Contact   *struct {
		Name  string `json:"name"`
		VCard string `json:"vcard"`
	} `json:"contact"`
	// In a webhook only: messages of groups are not kept.
	Group       bool   `json:"group"`
	GroupID     string `json:"group_id"`
	Participant string `json:"participant"`
}

// Media is the file of a message received. Its link does not last: download it.
type Media struct {
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expires_at"`
	MIME      string    `json:"mime"`
	Size      int64     `json:"size"`
	FileName  string    `json:"file_name"`
}

// IncomingQuery chooses the messages to read. All its fields can be left out.
type IncomingQuery struct {
	// Only the messages of this number.
	Phone        string
	Since, Until time.Time
	// Messages per page, 1 to 100. Default: 50.
	Limit int
	// NextCursor of the page before.
	Cursor   string
	Instance string
}

// IncomingPage is a page of messages. NextCursor is empty on the last one.
type IncomingPage struct {
	Messages   []IncomingMessage `json:"messages"`
	NextCursor string            `json:"next_cursor"`
}

// Incoming reads one page of the messages received in the last 30 days, the newest first.
func (m *Messages) Incoming(ctx context.Context, query IncomingQuery) (*IncomingPage, error) {
	values := url.Values{}
	for name, value := range map[string]string{"phone": query.Phone, "cursor": query.Cursor} {
		if value != "" {
			values.Set(name, value)
		}
	}
	for name, value := range map[string]time.Time{"since": query.Since, "until": query.Until} {
		if !value.IsZero() {
			values.Set(name, value.Format(time.RFC3339Nano))
		}
	}
	if query.Limit > 0 {
		values.Set("limit", strconv.Itoa(query.Limit))
	}
	var page IncomingPage
	if err := m.client.read(ctx, http.MethodGet, "/messages/incoming", query.Instance, values, &page); err != nil {
		return nil, err
	}
	return &page, nil
}

// AllIncoming reads them all, page after page:
//
//	for message, err := range client.Messages.AllIncoming(ctx, communiktor.IncomingQuery{}) {
func (m *Messages) AllIncoming(ctx context.Context, query IncomingQuery) iter.Seq2[IncomingMessage, error] {
	return func(yield func(IncomingMessage, error) bool) {
		for {
			page, err := m.Incoming(ctx, query)
			if err != nil {
				yield(IncomingMessage{}, err)
				return
			}
			for _, message := range page.Messages {
				if !yield(message, nil) {
					return
				}
			}
			if page.NextCursor == "" {
				return
			}
			query.Cursor = page.NextCursor
		}
	}
}
