package communiktor

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"time"
)

// ErrSignature is given for an event that does not come from Communiktor, or
// is too old: answer 401.
var ErrSignature = errors.New("communiktor: the signature is missing, wrong or too old")

// Event is what a webhook receives.
type Event struct {
	// message.incoming, message.sent.failed, payment.completed...
	Name string `json:"event"`
	// The number it is about.
	Instance string `json:"instance"`
	// Read it with Read: IncomingEvent, SentEvent, PaymentLink...
	Data json.RawMessage `json:"data"`
}

// IncomingEvent is the data of message.incoming.
type IncomingEvent struct {
	Message IncomingMessage `json:"message"`
}

// SentEvent is the data of message.sent, message.sent.failed, message.received and message.read.
type SentEvent struct {
	Message struct {
		// The identifier you got when you sent it.
		ID       string `json:"message"`
		Receiver string `json:"receiver"`
		Group    bool   `json:"group"`
		Text     string `json:"text"`
		URL      string `json:"url"`
	} `json:"message"`
	// Why it failed.
	Reason   string         `json:"reason"`
	Metadata map[string]any `json:"metadata"`
}

// Read puts the data of the event in a value.
func (e *Event) Read(data any) error { return json.Unmarshal(e.Data, data) }

var signature = regexp.MustCompile(`^t=([0-9]{1,15}),v1=([0-9a-f]{64})$`)

// ReadWebhook checks that a request comes from Communiktor, and reads its
// event. The secret is the one of the address, whsec_...
func ReadWebhook(request *http.Request, secret string) (*Event, error) {
	body, err := io.ReadAll(http.MaxBytesReader(nil, request.Body, 5<<20))
	if err != nil {
		return nil, err
	}
	return VerifyWebhook(body, request.Header.Get("X-Communiktor-Signature"), secret)
}

// VerifyWebhook does the same from the body as it was received and the
// X-Communiktor-Signature header.
func VerifyWebhook(body []byte, header, secret string) (*Event, error) {
	return verify(body, header, secret, time.Now())
}

func verify(body []byte, header, secret string, now time.Time) (*Event, error) {
	parts := signature.FindStringSubmatch(header)
	if parts == nil || secret == "" {
		return nil, ErrSignature
	}
	seconds, _ := strconv.ParseInt(parts[1], 10, 64)
	if now.Sub(time.Unix(seconds, 0)).Abs() > 5*time.Minute {
		return nil, ErrSignature
	}
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "%s.", parts[1])
	mac.Write(body)
	given, _ := hex.DecodeString(parts[2])
	if !hmac.Equal(mac.Sum(nil), given) {
		return nil, ErrSignature
	}
	var event Event
	if err := json.Unmarshal(body, &event); err != nil {
		return nil, fmt.Errorf("communiktor: the event could not be read: %w", err)
	}
	return &event, nil
}
