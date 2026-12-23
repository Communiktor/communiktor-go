# Communiktor for Go

Send and receive WhatsApp messages, verification codes and mobile money payment links with the [Communiktor](https://communiktor.com) API.

It needs Go 1.24 or later, and only uses the standard library.

```sh
go get github.com/communiktor/communiktor-go
```

## Send a message

Create an API key in your dashboard, and copy the identifier of the number that sends (such as `BUV3WTC`).

```go
wa := communiktor.New(os.Getenv("COMMUNIKTOR_API_KEY"), communiktor.WithInstance("BUV3WTC"))

id, err := wa.Messages.Text(ctx, communiktor.TextMessage{
	Receiver: "237690000000",
	Text:     "Your order is ready.",
})
```

The receiver is a phone number with its country code. You get the identifier of the message, found again in the webhooks.

Every kind of message takes the same options:

```go
reminder, err := wa.Messages.Text(ctx, communiktor.TextMessage{
	Receiver: "237690000000",
	Text:     "See you tomorrow at 9.",
	SendsAt:  time.Now().Add(24 * time.Hour), // sends later
	Metadata: map[string]any{"booking": 42},  // given back in the webhooks
})

err = wa.Messages.Cancel(ctx, reminder) // as long as it has not left
```

## Files, places and contacts

```go
wa.Messages.Image(ctx, communiktor.ImageMessage{Receiver: to, URL: "https://example.com/dress.jpg", Caption: "The blue one"})
wa.Messages.Document(ctx, communiktor.DocumentMessage{Receiver: to, URL: "https://example.com/invoice.pdf", Filename: "invoice.pdf"})
wa.Messages.Audio(ctx, communiktor.AudioMessage{Receiver: to, URL: "https://example.com/voice.ogg", AsNote: true})
wa.Messages.Location(ctx, communiktor.LocationMessage{Receiver: to, Location: communiktor.Location{Latitude: 4.05, Longitude: 9.7, Name: "Our shop"}})
wa.Messages.Contact(ctx, communiktor.ContactMessage{Receiver: to, Contact: communiktor.ContactCard{Fullname: "Awa Ndiaye", Phone: "237690000009"}})
```

There is also `Video`. The link of a file must be public. If yours has none, because your program makes it or keeps it in a private folder, hand it over first:

```go
content, err := os.ReadFile("/private/invoice.pdf")

file, err := wa.Files.Upload(ctx, "invoice.pdf", content)
if err != nil {
	return err
}
wa.Messages.Document(ctx, communiktor.DocumentMessage{Receiver: to, URL: file.URL, Filename: "invoice.pdf"})
```

It takes 60 MB at most, and its link works for 7 days, also in the header of a template.

## The official WhatsApp API

A number of yours is either linked to a WhatsApp app, or on Meta's [official WhatsApp API](https://docs.communiktor.com/docs/official-api). You use the same calls with both, and `wa.Instances.List(ctx)` tells which is which: its type is `linked` or `official`.

With an official number:

- **You write freely for 24 hours after the last message of a customer.** To write first, or later than that, send a template approved by Meta. Any other message is accepted, then fails: the reason comes in the `message.sent.failed` event.
- **Messages are paid from your message credit.** When it is too low, the API answers 402.
- **Contacts, groups, QR and pairing codes are for linked numbers only.** The API refuses them with a 400.

`wa.Templates.List(ctx)` gives the approved templates and what each one takes. This one has two variables, a document in its header and a button that changes:

```go
wa.Messages.Template(ctx, communiktor.TemplateMessage{
	Receiver:  "237690000000",
	Template:  "invoice_ready",
	Language:  "en",
	Variables: []string{"Awa", "1024"},
	Header:    &communiktor.Header{URL: "https://example.com/invoice.pdf", Filename: "invoice.pdf"}, // or Text
	Buttons:   []communiktor.Button{{Index: 0, Value: "A-1024"}},                                     // the end of its link
})
```

When your users choose the template, show one input for each of its `Fields`, then send the answers in `Values` by key, instead of the variables, the header and the buttons: `Values: map[string]string{"body_1": "Awa", "body_2": "1024"}`.

## Verification codes

```go
code, err := wa.OTP.Send(ctx, communiktor.OTPRequest{Receiver: "237690000000", Length: 6})
// Keep code.ID in the session of the visitor, with the number.

result, err := wa.OTP.Verify(ctx, code.ID, "482913")
if err == nil && result.Verified {
	// The number is theirs.
}
```

The code leaves from Communiktor's number. Add `Instance` to send it from yours. A wrong code is not an error: look at `Verified`.

Keep the identifier of the code on your server with the number it was sent to, in the session for example, and never take them from the browser: someone could confirm their own number and claim another.

## Payment links

```go
link, err := wa.PaymentLinks.Create(ctx, communiktor.PaymentLinkRequest{
	Amount:      15000, // XAF
	Description: "2 chargers",
	Receiver:    "237690000000", // leave it out to share link.URL yourself
})

link, err = wa.PaymentLinks.Get(ctx, link.ID) // link.Status: open, paid, expired or cancelled
```

## Receive messages and events

Add the address of your server on the page of your number, or with `wa.Webhooks.Create`, and keep its secret.

```go
http.HandleFunc("POST /communiktor", func(w http.ResponseWriter, r *http.Request) {
	event, err := communiktor.ReadWebhook(r, os.Getenv("COMMUNIKTOR_WEBHOOK_SECRET"))
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if event.Name == "message.incoming" {
		var data communiktor.IncomingEvent
		if err := event.Read(&data); err == nil {
			log.Println(data.Message.Sender, data.Message.Text)
		}
	}
})
```

No server? Read what you received in the last 30 days:

```go
for message, err := range wa.Messages.AllIncoming(ctx, communiktor.IncomingQuery{Phone: "237690000009"}) {
	if err != nil {
		return err
	}
	log.Println(message.Timestamp, message.Text)
}
```

## Errors

```go
var refused *communiktor.Error
if errors.As(err, &refused) {
	log.Println(refused.Status, refused.Message)
}
```

| Status | Meaning |
|---|---|
| 0 | No answer from Communiktor. |
| 400 | Refused, and the message says why. |
| 401 | Wrong key or number, or no active subscription. |
| 402 | Not enough message credit. |
| 404 | Not found, or already sent. |
| 409 | The first request with the same key is still running: wait, then send it again. |
| 422 | A value is missing or wrong, or the key was used for something else. |
| 429, 503 | Too many requests, or too busy: wait, then send it again. |

The library never sends a request again by itself. When the answer is lost, look at `refused.Uncertain`: when it is true, the message may have left without us knowing; when it is false, nothing left.

### Send it again without sending it twice

Give the message a key of yours, 1 to 255 characters. For 24 hours, the same message with the same key leaves once, so you can send it again after a lost answer:

```go
ready := communiktor.TextMessage{Receiver: "237690000000", Text: "Order 1024 is ready.", IdempotencyKey: "order-1024-ready"}

_, err := wa.Messages.Text(ctx, ready)
var refused *communiktor.Error
if errors.As(err, &refused) && refused.Uncertain {
	time.Sleep(2 * time.Second)
	_, err = wa.Messages.Text(ctx, ready) // if the first one left, nothing more leaves
}
```

`OTPRequest` and `PaymentLinkRequest` take one too. Take a new key for each new message: the same one with another content is refused with 422.

## Also

`wa.Contacts` checks whether a number is on WhatsApp and reads its profile, `wa.Instances` links and restarts your numbers, `wa.Groups` lists the groups, and `wa.Account(ctx)` gives your credit. Any call can use another number: with `Instance` in the message, or as the last argument. For what has no method here yet, use `wa.Request`.

Full documentation: [docs.communiktor.com](https://docs.communiktor.com)

## License

MIT
