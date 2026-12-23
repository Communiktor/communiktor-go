// Package communiktor sends and receives WhatsApp messages, verification codes
// and payment links with the Communiktor API.
//
//	client := communiktor.New(os.Getenv("COMMUNIKTOR_API_KEY"), communiktor.WithInstance("BUV3WTC"))
//	id, err := client.Messages.Text(ctx, communiktor.TextMessage{Receiver: "237690000000", Text: "Hello"})
package communiktor

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Version of this library.
const Version = "1.1.0"

// Client calls the Communiktor API. It can be used by several goroutines.
type Client struct {
	Messages     *Messages
	Files        *Files
	OTP          *OTP
	PaymentLinks *PaymentLinks
	Contacts     *Contacts
	Instances    *Instances
	Templates    *Templates
	Groups       *Groups
	Webhooks     *Webhooks

	apiKey   string
	instance string
	baseURL  string
	http     *http.Client
}

// Option changes a new client.
type Option func(*Client)

// WithInstance gives the number used when a call names none.
func WithInstance(instance string) Option { return func(c *Client) { c.instance = instance } }

// WithHTTPClient replaces the HTTP client, which waits 30 seconds for an answer.
// It is copied, and the copy follows no redirect.
func WithHTTPClient(client *http.Client) Option { return func(c *Client) { c.http = client } }

// WithBaseURL changes the address of the API, for your tests.
func WithBaseURL(address string) Option {
	return func(c *Client) { c.baseURL = strings.TrimRight(address, "/") }
}

// New makes a client from an API key of your dashboard.
func New(apiKey string, options ...Option) *Client {
	c := &Client{apiKey: apiKey, baseURL: "https://api.communiktor.com", http: &http.Client{Timeout: 30 * time.Second}}
	for _, option := range options {
		option(c)
	}
	// A redirect is not followed: the key and the message would go to another host.
	own := *c.http
	own.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	c.http = &own
	c.Messages = &Messages{c}
	c.Files = &Files{c}
	c.OTP = &OTP{c}
	c.PaymentLinks = &PaymentLinks{c}
	c.Contacts = &Contacts{c}
	c.Instances = &Instances{c}
	c.Templates = &Templates{c}
	c.Groups = &Groups{c}
	c.Webhooks = &Webhooks{c}
	return c
}

// Format keeps the API key out of what is printed and logged.
func (c Client) Format(state fmt.State, _ rune) {
	_, _ = fmt.Fprintf(state, "communiktor.Client{instance: %q, baseURL: %q}", c.instance, c.baseURL)
}

// Error is what the API refused, or no answer at all.
type Error struct {
	// Status of the HTTP answer, 0 when there was none: 400 refused (Message
	// says why), 401 wrong key or number, 402 not enough credit, 404 not found,
	// 409 the first request with this key is still running, 422 a value is
	// missing or wrong, 429 too many requests.
	Status  int
	Message string
	// Uncertain is true when the request may have been taken all the same:
	// check before you send it again, or send it again with the same
	// IdempotencyKey. When false, nothing was done.
	Uncertain bool
	cause     error
}

func (e *Error) Error() string { return "communiktor: " + e.Message }

func (e *Error) Unwrap() error { return e.cause }

// Request makes any call of the API, for what has no method here yet. The path
// starts with "/". The values are the body of a POST, or a url.Values
// otherwise. The "data" of the answer is read into out, which can be nil.
//
// A call is never repeated by itself: a message could leave twice.
func (c *Client) Request(ctx context.Context, method, path string, values, out any) error {
	return c.RequestWithKey(ctx, "", method, path, values, out)
}

// RequestWithKey is Request with an idempotency key of yours, 1 to 255
// characters such as an order number. For 24 hours, the same request with the
// same key is done once, and gives the first answer again.
func (c *Client) RequestWithKey(ctx context.Context, key, method, path string, values, out any) error {
	if c.apiKey == "" {
		return &Error{Message: "give your API key to New"}
	}
	if strings.ContainsFunc(c.apiKey, notForHeader) {
		return &Error{Message: "this API key holds a line break or another character that no key has"}
	}
	if !strings.HasPrefix(path, "/") {
		// Anything else could name another host, and give it the key: "@other.com".
		return &Error{Message: `a path starts with "/", such as /account`}
	}
	if len(key) > 255 || strings.ContainsFunc(key, notForHeader) {
		return &Error{Message: "an idempotency key has 1 to 255 characters, without accents: an order number or a UUID for example"}
	}
	address := c.baseURL + path
	var body io.Reader
	if method == http.MethodPost {
		raw, err := json.Marshal(values)
		if err != nil {
			return &Error{Message: err.Error(), cause: err}
		}
		body = bytes.NewReader(raw)
	} else if query, ok := values.(url.Values); ok && len(query) > 0 {
		address += "?" + query.Encode()
	}
	request, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return &Error{Message: err.Error(), cause: err}
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "communiktor-go/"+Version)
	request.Header.Set("X-API-KEY", c.apiKey)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		request.Header.Set("Idempotency-Key", key)
	}

	response, err := c.http.Do(request)
	if err != nil {
		return noAnswer(err, !neverLeft(err))
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		return noAnswer(err, true)
	}
	var answer struct {
		Success bool            `json:"success"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
	}
	// An answer that is not JSON does not come from the API: a proxy on the way.
	if json.Unmarshal(raw, &answer) != nil || response.StatusCode < 200 || response.StatusCode > 299 || !answer.Success {
		if answer.Message == "" {
			answer.Message = fmt.Sprintf("Communiktor answered %d.", response.StatusCode)
		}
		// A 503 comes before anything is done; the other failures of a server can come after.
		s := response.StatusCode
		return &Error{Status: s, Message: answer.Message, Uncertain: s < 400 || s == 408 || s == 409 || (s >= 500 && s != 503)}
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(answer.Data, out); err != nil {
		return &Error{Status: response.StatusCode, Message: "the answer could not be read: " + err.Error(), Uncertain: true, cause: err}
	}
	return nil
}

// notForHeader tells the characters that a header cannot hold: line breaks, accents...
func notForHeader(r rune) bool { return r < ' ' || r > '~' }

func noAnswer(err error, uncertain bool) *Error {
	said := "Communiktor could not be reached: "
	if uncertain {
		said = "no answer, and the request may have been taken: check before you send it again: "
	}
	return &Error{Message: said + err.Error(), Uncertain: uncertain, cause: err}
}

// neverLeft tells a failure that comes before the request leaves: address not
// found, connection refused, wrong certificate.
func neverLeft(err error) bool {
	var connection *net.OpError
	var certificate *tls.CertificateVerificationError
	return (errors.As(err, &connection) && connection.Op == "dial") || errors.As(err, &certificate)
}

// fill puts the number of the client where a call names none.
func (c *Client) fill(instance *string) error {
	if *instance == "" {
		*instance = c.instance
	}
	if *instance == "" {
		return &Error{Message: "say which number to use: give Instance to this call, or WithInstance to the client"}
	}
	return nil
}

// about posts to a path about one number, with other values.
func (c *Client) about(ctx context.Context, path string, instance string, values map[string]any, out any) error {
	if err := c.fill(&instance); err != nil {
		return err
	}
	body := map[string]any{"instance": instance}
	for name, value := range values {
		body[name] = value
	}
	return c.Request(ctx, http.MethodPost, path, body, out)
}

// read gets a path about one number.
func (c *Client) read(ctx context.Context, method, path string, instance string, query url.Values, out any) error {
	if err := c.fill(&instance); err != nil {
		return err
	}
	if query == nil {
		query = url.Values{}
	}
	query.Set("instance", instance)
	return c.Request(ctx, method, path, query, out)
}

func one(instance []string) string {
	if len(instance) > 0 {
		return instance[0]
	}
	return ""
}

// Account is your team and its credit.
type Account struct {
	Team   string `json:"team"`
	Credit struct {
		Balance  float64 `json:"balance"`
		Currency string  `json:"currency"`
	} `json:"credit"`
	// Verification codes can leave from the number of Communiktor.
	OTPService   bool `json:"otpService"`
	PaymentLinks bool `json:"paymentLinks"`
}

// Account reads your team and its credit. The simplest way to check a key.
func (c *Client) Account(ctx context.Context) (*Account, error) {
	var account Account
	if err := c.Request(ctx, http.MethodGet, "/account", nil, &account); err != nil {
		return nil, err
	}
	return &account, nil
}

// status of an error of the API, 0 for any other.
func status(err error) int {
	var refused *Error
	if errors.As(err, &refused) {
		return refused.Status
	}
	return 0
}
