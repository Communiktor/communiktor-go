package communiktor

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// OTP sends and checks verification codes. They leave from the number of
// Communiktor, unless you name one of yours: the number of the client is not
// used here.
type OTP struct{ client *Client }

// OTPRequest is a code to send. Only Receiver is needed.
type OTPRequest struct {
	Receiver string `json:"receiver"`
	Instance string `json:"instance,omitempty"`
	// Digits of the code, 4 to 10. Default: 6.
	Length int `json:"length,omitempty"`
	// Seconds the code is valid, 60 to 3600. Default: 600.
	ExpiresIn int `json:"expiresIn,omitempty"`
	// Tries allowed, 1 to 10. Default: 5.
	MaxAttempts int    `json:"maxAttempts,omitempty"`
	Language    string `json:"language,omitempty"`
	// Name shown in the message (linked numbers).
	Brand string `json:"brand,omitempty"`
	// Your own text, with {code} (linked numbers).
	Message string `json:"message,omitempty"`
	// Authentication template to use (official numbers).
	Template string         `json:"template,omitempty"`
	Metadata map[string]any `json:"metadata,omitempty"`
	// Yours, 1 to 255 characters such as an order number. For 24 hours, the same
	// request with the same key is done once.
	IdempotencyKey string `json:"-"`
}

// OTPCode is a code sent. Give its ID to Verify with the code typed.
type OTPCode struct {
	ID          string    `json:"otp"`
	Receiver    string    `json:"receiver"`
	ExpiresAt   time.Time `json:"expiresAt"`
	MaxAttempts int       `json:"maxAttempts"`
	// shared: the number of Communiktor. instance: yours.
	Sender  string  `json:"sender"`
	Message string  `json:"message"`
	Cost    float64 `json:"cost"`
}

// OTPResult says whether a code is the right one.
type OTPResult struct {
	Verified bool `json:"verified"`
	// verified, pending (wrong, with tries left), expired, too_many_attempts, replaced.
	Status       string `json:"status"`
	AttemptsLeft int    `json:"attemptsLeft"`
}

// Send sends a code.
func (o *OTP) Send(ctx context.Context, code OTPRequest) (*OTPCode, error) {
	var sent OTPCode
	if err := o.client.RequestWithKey(ctx, code.IdempotencyKey, http.MethodPost, "/otp/send", code, &sent); err != nil {
		return nil, err
	}
	return &sent, nil
}

// Verify checks the code typed. A wrong code is not an error: look at Verified.
func (o *OTP) Verify(ctx context.Context, id, code string) (*OTPResult, error) {
	var result OTPResult
	if err := o.client.Request(ctx, http.MethodPost, "/otp/verify", map[string]string{"otp": id, "code": code}, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// PaymentLinks makes mobile money links.
type PaymentLinks struct{ client *Client }

// PaymentLinkRequest is a link to create. With a Receiver, it is also sent.
type PaymentLinkRequest struct {
	// In CFA francs (XAF), 100 to 5,000,000.
	Amount      int64  `json:"amount"`
	Description string `json:"description"`
	Receiver    string `json:"receiver,omitempty"`
	Instance    string `json:"instance"`
	// 1 to 30. Default: 7.
	ExpiresInDays int `json:"expiresInDays,omitempty"`
	// Sent to the customer once paid.
	ConfirmationMessage string `json:"confirmationMessage,omitempty"`
	// Creates the link without sending it.
	DoNotSend bool           `json:"-"`
	Metadata  map[string]any `json:"metadata,omitempty"`
	// Yours, 1 to 255 characters such as an order number. For 24 hours, the same
	// request with the same key is done once.
	IdempotencyKey string `json:"-"`
}

// PaymentLink is a mobile money link.
type PaymentLink struct {
	ID   string `json:"link"`
	Code string `json:"code"`
	URL  string `json:"url"`
	// open, paid, expired or cancelled.
	Status      string         `json:"status"`
	Amount      int64          `json:"amount"`
	Currency    string         `json:"currency"`
	Description string         `json:"description"`
	Receiver    string         `json:"receiver"`
	ExpiresAt   time.Time      `json:"expiresAt"`
	PaidAt      time.Time      `json:"paidAt"`
	Metadata    map[string]any `json:"metadata"`
	// After Create: whether the link left, in which message, or why it did not.
	Sent    bool   `json:"sent"`
	Message string `json:"message"`
	Reason  string `json:"reason"`
}

// Create makes a link and, when it has a receiver, sends it.
func (p *PaymentLinks) Create(ctx context.Context, link PaymentLinkRequest) (*PaymentLink, error) {
	if err := p.client.fill(&link.Instance); err != nil {
		return nil, err
	}
	body := struct {
		PaymentLinkRequest
		Send *bool `json:"send,omitempty"`
	}{PaymentLinkRequest: link}
	if link.DoNotSend {
		body.Send = new(bool)
	}
	var created PaymentLink
	if err := p.client.RequestWithKey(ctx, link.IdempotencyKey, http.MethodPost, "/payment-links", body, &created); err != nil {
		return nil, err
	}
	return &created, nil
}

// Get reads a link by its ID or its code.
func (p *PaymentLinks) Get(ctx context.Context, link string, instance ...string) (*PaymentLink, error) {
	var found PaymentLink
	if err := p.client.read(ctx, http.MethodGet, "/payment-links", one(instance), url.Values{"link": {link}}, &found); err != nil {
		return nil, err
	}
	return &found, nil
}

// Contacts checks numbers and keeps the address book of an instance.
type Contacts struct{ client *Client }

// Check says whether a number is on WhatsApp.
func (c *Contacts) Check(ctx context.Context, phone string, instance ...string) (bool, error) {
	err := c.client.about(ctx, "/contacts/check", one(instance), map[string]any{"phone": phone}, nil)
	if status(err) == http.StatusBadRequest && strings.Contains(strings.ToLower(err.Error()), "not registered on whatsapp") {
		return false, nil
	}
	return err == nil, err
}

// Profile is what WhatsApp shows of a number.
type Profile struct {
	Phone      string `json:"phone"`
	OnWhatsApp bool   `json:"onWhatsApp"`
	Name       string `json:"name"`
	Picture    string `json:"picture"`
	About      *struct {
		Text  string    `json:"text"`
		SetAt time.Time `json:"setAt"`
	} `json:"about"`
	Business *struct {
		Description string   `json:"description"`
		Category    string   `json:"category"`
		Email       string   `json:"email"`
		Website     []string `json:"website"`
		Address     string   `json:"address"`
	} `json:"business"`
}

// Info reads the picture, the about text and the business of a number.
func (c *Contacts) Info(ctx context.Context, phone string, instance ...string) (*Profile, error) {
	var profile Profile
	if err := c.client.about(ctx, "/contacts/info", one(instance), map[string]any{"phone": phone}, &profile); err != nil {
		return nil, err
	}
	return &profile, nil
}

// Save adds a contact to the address book of the number, or changes its name.
func (c *Contacts) Save(ctx context.Context, phone, firstname, lastname string, instance ...string) error {
	return c.client.about(ctx, "/contacts/push", one(instance), map[string]any{"phone": phone, "firstname": firstname, "lastname": lastname}, nil)
}

// Delete removes a contact from the address book of the number.
func (c *Contacts) Delete(ctx context.Context, phone string, instance ...string) error {
	return c.client.about(ctx, "/contacts/delete", one(instance), map[string]any{"phone": phone}, nil)
}

// Instances lists, links and stops your numbers.
type Instances struct{ client *Client }

// Instance is a number of your team.
type Instance struct {
	// The identifier to give as Instance.
	ID    string `json:"instance"`
	Name  string `json:"name"`
	Phone string `json:"phone"`
	// linked: a WhatsApp app. official: the WhatsApp API of Meta, which needs a template to write first.
	Type   string `json:"type"`
	Status string `json:"status"`
	// False when its subscription ended: it does not send anymore.
	Active bool `json:"active"`
}

// List gives the numbers of your team.
func (i *Instances) List(ctx context.Context) ([]Instance, error) {
	var data struct {
		Instances []Instance `json:"instances"`
	}
	err := i.client.Request(ctx, http.MethodGet, "/instances", nil, &data)
	return data.Instances, err
}

// Start starts a number.
func (i *Instances) Start(ctx context.Context, instance ...string) error {
	return i.client.about(ctx, "/instances/start", one(instance), nil, nil)
}

// Restart restarts a number.
func (i *Instances) Restart(ctx context.Context, instance ...string) error {
	return i.client.about(ctx, "/instances/restart", one(instance), nil, nil)
}

// Stop stops a number. Its link with WhatsApp is kept.
func (i *Instances) Stop(ctx context.Context, instance ...string) error {
	return i.client.about(ctx, "/instances/stop", one(instance), nil, nil)
}

// Disconnect logs a number out of WhatsApp: it must be linked again.
func (i *Instances) Disconnect(ctx context.Context, instance ...string) error {
	return i.client.about(ctx, "/instances/disconnect", one(instance), nil, nil)
}

// QR gives the content of the QR code to scan. It changes about every 20 seconds.
func (i *Instances) QR(ctx context.Context, instance ...string) (string, error) {
	var data struct {
		QRCode string `json:"qrCode"`
	}
	err := i.client.read(ctx, http.MethodGet, "/instances/qr", one(instance), nil, &data)
	return data.QRCode, err
}

// PairingCode gives the code to type in WhatsApp instead of scanning.
func (i *Instances) PairingCode(ctx context.Context, phone string, instance ...string) (string, error) {
	var data struct {
		Code string `json:"code"`
	}
	err := i.client.about(ctx, "/instances/code", one(instance), map[string]any{"phone": phone}, &data)
	return data.Code, err
}

// Templates lists the templates of an official number.
type Templates struct{ client *Client }

// Template is an approved template, with what it takes.
type Template struct {
	Name     string `json:"template"`
	Language string `json:"language"`
	Category string `json:"category"`
	Body     string `json:"body"`
	// How many values to give in Variables.
	Variables int `json:"variables"`
	Header    *struct {
		Type string `json:"type"`
		Text string `json:"text"`
		// url, text, or empty when it takes nothing.
		Takes string `json:"takes"`
	} `json:"header"`
	Footer  string `json:"footer"`
	Buttons []struct {
		Index      int    `json:"index"`
		Type       string `json:"type"`
		Text       string `json:"text"`
		URL        string `json:"url"`
		TakesValue bool   `json:"takesValue"`
	} `json:"buttons"`
	// What to ask for this template, to build a form. The answers go in Values, by key.
	Fields []struct {
		Key      string `json:"key"`
		Label    string `json:"label"`
		Example  string `json:"example"`
		Required bool   `json:"required"`
	} `json:"fields"`
}

// List gives the approved templates of an official number.
func (t *Templates) List(ctx context.Context, instance ...string) ([]Template, error) {
	var data struct {
		Templates []Template `json:"templates"`
	}
	err := t.client.read(ctx, http.MethodGet, "/templates", one(instance), nil, &data)
	return data.Templates, err
}

// Groups lists the groups of a number.
type Groups struct{ client *Client }

// Group is a WhatsApp group. Send to it with its ID and Group: true.
type Group struct {
	ID      string `json:"id"`
	Subject string `json:"subject"`
	Size    int    `json:"size"`
}

// List gives the groups of a number.
func (g *Groups) List(ctx context.Context, instance ...string) ([]Group, error) {
	var groups []Group
	err := g.client.read(ctx, http.MethodGet, "/groups", one(instance), nil, &groups)
	return groups, err
}

// Webhooks keeps the addresses that receive the events. To read an event, see ReadWebhook.
type Webhooks struct{ client *Client }

// WebhookRequest is an address to add.
type WebhookRequest struct {
	URL      string   `json:"url"`
	Events   []string `json:"events"`
	Source   string   `json:"source,omitempty"`
	Instance string   `json:"instance"`
}

// Webhook is an address added with the API.
type Webhook struct {
	ID     string   `json:"webhook"`
	URL    string   `json:"url"`
	Events []string `json:"events"`
	// After Create only. It signs the events of this address: keep it.
	Secret    string    `json:"secret"`
	Source    string    `json:"source"`
	Lost      int       `json:"lost"`
	CreatedAt time.Time `json:"createdAt"`
}

// Create adds an address. The same URL again changes its events and keeps its secret.
func (w *Webhooks) Create(ctx context.Context, webhook WebhookRequest) (*Webhook, error) {
	if err := w.client.fill(&webhook.Instance); err != nil {
		return nil, err
	}
	var created Webhook
	if err := w.client.Request(ctx, http.MethodPost, "/webhooks", webhook, &created); err != nil {
		return nil, err
	}
	return &created, nil
}

// List gives the addresses added with the API.
func (w *Webhooks) List(ctx context.Context, instance ...string) ([]Webhook, error) {
	var data struct {
		Webhooks []Webhook `json:"webhooks"`
	}
	err := w.client.read(ctx, http.MethodGet, "/webhooks", one(instance), nil, &data)
	return data.Webhooks, err
}

// Delete removes an address.
func (w *Webhooks) Delete(ctx context.Context, webhook string, instance ...string) error {
	return w.client.read(ctx, http.MethodDelete, "/webhooks", one(instance), url.Values{"webhook": {webhook}}, nil)
}
