package communiktor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type call struct {
	request *http.Request
	body    map[string]any
}

type answer struct {
	status int
	data   any    // "data" of the answer
	raw    string // or the whole answer
}

// api keeps what it was asked and gives the answers prepared, in order.
func api(t *testing.T, answers ...answer) (*Client, *[]call) {
	t.Helper()
	calls := &[]call{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		*calls = append(*calls, call{r, body})
		next := answer{status: 200}
		if len(answers) > 0 {
			next, answers = answers[0], answers[1:]
		}
		w.WriteHeader(next.status)
		if next.raw != "" {
			_, _ = io.WriteString(w, next.raw)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "code": next.status, "message": "OK", "data": next.data})
	}))
	t.Cleanup(server.Close)
	return New("key", WithInstance("SHOP"), WithBaseURL(server.URL+"/")), calls
}

func refusal(status int, message string) answer {
	raw, _ := json.Marshal(map[string]any{"success": false, "code": status, "message": message, "data": nil})
	return answer{status: status, raw: string(raw)}
}

var sent = answer{status: 200, data: map[string]any{"message": "m-1"}}

func same(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %#v\nwant %#v", got, want)
	}
}

func TestSendsATextAndGivesItsIdentifier(t *testing.T) {
	client, calls := api(t, sent)
	at := time.Date(2027, 1, 5, 10, 0, 0, 0, time.FixedZone("Douala", 3600))
	id, err := client.Messages.Text(t.Context(), TextMessage{Receiver: "237690000000", Text: "Ça va ?", SendsAt: at, Metadata: map[string]any{"order": "A-1024"}})
	same(t, []any{id, err}, []any{"m-1", nil})

	got := (*calls)[0]
	same(t, got.request.Method+" "+got.request.URL.Path, "POST /messages/text")
	same(t, got.body, map[string]any{"instance": "SHOP", "receiver": "237690000000", "text": "Ça va ?", "sendsAt": "2027-01-05T10:00:00+01:00", "metadata": map[string]any{"order": "A-1024"}})
	same(t, got.request.Header.Get("X-API-KEY"), "key")
	same(t, got.request.UserAgent(), "communiktor-go/"+Version)
}

func TestACallCanUseAnotherNumber(t *testing.T) {
	client, calls := api(t, sent)
	message := TextMessage{Receiver: "1", Text: "Hello", Instance: "OTHER"}
	if _, err := client.Messages.Text(t.Context(), message); err != nil {
		t.Fatal(err)
	}
	if err := client.Instances.Start(t.Context(), "THIRD"); err != nil {
		t.Fatal(err)
	}
	same(t, []any{(*calls)[0].body["instance"], (*calls)[1].body["instance"]}, []any{"OTHER", "THIRD"})
}

func TestSaysWhatIsMissingBeforeCalling(t *testing.T) {
	if _, err := New("").Account(t.Context()); err == nil || !strings.Contains(err.Error(), "API key") {
		t.Error(err)
	}
	if _, err := New("key", WithBaseURL("http://127.0.0.1:1")).Messages.Text(t.Context(), TextMessage{Receiver: "1", Text: "Hello"}); err == nil || !strings.Contains(err.Error(), "which number") {
		t.Error(err)
	}
}

func TestARedirectIsNotFollowed(t *testing.T) {
	var taken atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { taken.Add(1) }))
	defer other.Close()
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/files" {
			_, _ = io.WriteString(w, `{"success":true,"data":{"url":"x","expiresAt":"2026-12-30T10:00:00Z","upload":{"url":"`+server.URL+`/put"}}}`)
			return
		}
		w.Header().Set("Location", other.URL+"/taken")
		w.WriteHeader(http.StatusTemporaryRedirect)
		_, _ = io.WriteString(w, `{"success":true}`)
	}))
	defer server.Close()
	mine := &http.Client{}
	for _, client := range []*Client{
		New("key", WithInstance("SHOP"), WithBaseURL(server.URL)),
		New("key", WithInstance("SHOP"), WithBaseURL(server.URL), WithHTTPClient(mine)),
	} {
		_, err := client.Account(t.Context())
		same(t, status(err), 307)
		_, err = client.Messages.Text(t.Context(), TextMessage{Receiver: "1", Text: "Hello"})
		same(t, status(err), 307)
		_, err = client.Files.Upload(t.Context(), "a.pdf", []byte("abc"))
		same(t, status(err), 307)
	}
	same(t, taken.Load(), int32(0))
	same(t, mine.CheckRedirect == nil, true) // the client given stays as it was
}

func TestAPathCannotNameAnotherHost(t *testing.T) {
	client, calls := api(t)
	for _, path := range []string{"@other.test/x", ".other.test/x", ":1@other.test/x", "account", ""} {
		var refused *Error
		if err := client.Request(t.Context(), "GET", path, nil, nil); !errors.As(err, &refused) || refused.Status != 0 || refused.Uncertain || !strings.Contains(err.Error(), `starts with "/"`) {
			t.Error(path, err)
		}
	}
	same(t, len(*calls), 0)
}

func TestTheKeyIsNeverShown(t *testing.T) {
	client := New("secret-key", WithInstance("SHOP"), WithBaseURL("http://127.0.0.1:1"))
	_, err := client.Account(t.Context())
	raw, _ := json.Marshal(client)
	shown := fmt.Sprintf("%v %+v %#v %s %q %d %v %+v %#v %v", client, client, client, client, client, client, *client, *client, client.Messages, err) + string(raw)
	if strings.Contains(shown, "secret-key") || !strings.Contains(shown, "SHOP") {
		t.Error(shown)
	}
	for _, key := range []string{"secret-key\r\nX-Other: 1", "secret-key\n", "secret-kéy"} {
		var refused *Error
		if _, err := New(key).Account(t.Context()); !errors.As(err, &refused) || refused.Uncertain || strings.Contains(err.Error(), "secret-k") {
			t.Error(err)
		}
	}
}

func TestLinksAreSentUnlessAskedNotTo(t *testing.T) {
	client, calls := api(t, answer{status: 200, data: map[string]any{"link": "l-1", "paidAt": nil}}, answer{status: 200, data: map[string]any{}})
	link, err := client.PaymentLinks.Create(t.Context(), PaymentLinkRequest{Amount: 15000, Description: "2 chargers"})
	if err != nil || link.ID != "l-1" || !link.PaidAt.IsZero() {
		t.Error(link, err)
	}
	if _, err := client.PaymentLinks.Create(t.Context(), PaymentLinkRequest{Amount: 15000, Description: "2 chargers", DoNotSend: true}); err != nil {
		t.Error(err)
	}
	same(t, (*calls)[0].body, map[string]any{"instance": "SHOP", "amount": 15000.0, "description": "2 chargers"})
	same(t, (*calls)[1].body["send"], false)
}

func TestARefusalIsAnErrorWithItsStatus(t *testing.T) {
	client, _ := api(t, refusal(402, "Your message credit is too low"), answer{status: 502, raw: "<html>Bad gateway"})
	_, err := client.Messages.Text(t.Context(), TextMessage{Receiver: "1", Text: "Hello"})
	var refused *Error
	if !errors.As(err, &refused) || refused.Status != 402 || refused.Message != "Your message credit is too low" {
		t.Error(err)
	}
	if _, err = client.Account(t.Context()); !errors.As(err, &refused) || refused.Message != "Communiktor answered 502." || !refused.Uncertain {
		t.Error(err)
	}
}

func TestAnAnswerWithoutAnIdentifierIsAnErrorThatSaysSo(t *testing.T) {
	client, _ := api(t, answer{status: 200})
	var refused *Error
	if _, err := client.Messages.Text(t.Context(), TextMessage{Receiver: "1", Text: "Hello"}); !errors.As(err, &refused) || !refused.Uncertain {
		t.Error(err)
	}
}

func TestASendWithoutAnAnswerIsNotRepeated(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = io.Copy(io.Discard, r.Body)
		<-r.Context().Done()
	}))
	defer server.Close()
	ctx, stop := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer stop()
	_, err := New("key", WithInstance("SHOP"), WithBaseURL(server.URL)).Messages.Text(ctx, TextMessage{Receiver: "1", Text: "Hello"})
	var lost *Error
	if !errors.Is(err, context.DeadlineExceeded) || !errors.As(err, &lost) || lost.Status != 0 || !lost.Uncertain {
		t.Error(err)
	}
	if _, err = New("key", WithBaseURL("http://127.0.0.1:1")).Account(t.Context()); !errors.As(err, &lost) || lost.Uncertain {
		t.Error(err)
	}
	same(t, calls.Load(), int32(1))
}

func TestHandsOverAFileAndGivesItsLink(t *testing.T) {
	var puts []*http.Request
	var content string
	refuse := false
	storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		puts, content = append(puts, r), string(raw)
		if refuse {
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	prepared := answer{status: 201, data: map[string]any{
		"url": "https://files.test/a.pdf", "expiresAt": "2026-12-30T10:00:00Z",
		"upload": map[string]any{"method": "PUT", "url": storage.URL + "/put?signature=secret"},
	}}
	client, calls := api(t, prepared, prepared, prepared)

	file, err := client.Files.Upload(t.Context(), "été.pdf", []byte("%PDF é"))
	if err != nil {
		t.Fatal(err)
	}
	same(t, *file, UploadedFile{URL: "https://files.test/a.pdf", ExpiresAt: time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)})
	same(t, (*calls)[0].request.URL.Path, "/files")
	same(t, (*calls)[0].body, map[string]any{"instance": "SHOP", "filename": "été.pdf", "size": 7.0})
	same(t, []any{puts[0].Method, puts[0].URL.String(), content, puts[0].ContentLength}, []any{"PUT", "/put?signature=secret", "%PDF é", int64(7)})
	same(t, []any{puts[0].Header.Get("Content-Type"), puts[0].Header.Get("X-API-KEY")}, []any{"application/octet-stream", ""})

	var refused *Error
	refuse = true
	if _, err = client.Files.Upload(t.Context(), "a.pdf", []byte("abc"), "OTHER"); !errors.As(err, &refused) || refused.Status != 403 || refused.Uncertain {
		t.Error(err)
	}
	same(t, (*calls)[1].body["instance"], "OTHER")
	storage.Close()
	if _, err = client.Files.Upload(t.Context(), "a.pdf", []byte("abc")); !errors.As(err, &refused) || refused.Status != 0 || refused.Uncertain || strings.Contains(err.Error(), "secret") {
		t.Error(err)
	}
}

func TestTellsWhetherANumberIsOnWhatsApp(t *testing.T) {
	client, _ := api(t, answer{status: 200}, refusal(400, "The phone number is not registered on WhatsApp."), refusal(400, "The instance is not connected"))
	for _, want := range []bool{true, false} {
		if got, err := client.Contacts.Check(t.Context(), "237690000000"); got != want || err != nil {
			t.Error(got, err)
		}
	}
	if _, err := client.Contacts.Check(t.Context(), "237690000000"); err == nil {
		t.Error("the third one is an error")
	}
}

func TestCodesLeaveFromTheNumberOfCommuniktorUnlessOneIsNamed(t *testing.T) {
	client, calls := api(t, answer{status: 200, data: map[string]any{"otp": "o"}}, answer{status: 200, data: map[string]any{}}, answer{status: 200, data: map[string]any{"verified": false, "status": "pending", "attemptsLeft": 4}})
	code, err := client.OTP.Send(t.Context(), OTPRequest{Receiver: "237690000000", Length: 6})
	if err != nil || code.ID != "o" {
		t.Error(code, err)
	}
	_, _ = client.OTP.Send(t.Context(), OTPRequest{Receiver: "237690000000", Instance: "SHOP"})
	same(t, (*calls)[0].body, map[string]any{"receiver": "237690000000", "length": 6.0})
	same(t, (*calls)[1].body["instance"], "SHOP")
	if result, err := client.OTP.Verify(t.Context(), "o", "000000"); err != nil || result.Verified || result.AttemptsLeft != 4 {
		t.Error(result, err)
	}
}

func TestReadsTheReceivedMessagesPageAfterPage(t *testing.T) {
	page := func(id string, cursor any) answer {
		return answer{status: 200, data: map[string]any{"messages": []any{map[string]any{"id": id, "sender": nil}}, "next_cursor": cursor}}
	}
	client, calls := api(t, page("b", "c-1"), page("a", nil), refusal(401, "no"))
	var ids []string
	for message, err := range client.Messages.AllIncoming(t.Context(), IncomingQuery{Phone: "237690000009", Since: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)}) {
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, message.ID)
	}
	same(t, ids, []string{"b", "a"})
	same(t, (*calls)[1].request.URL.Query().Encode(), "cursor=c-1&instance=SHOP&phone=237690000009&since=2026-12-01T00%3A00%3A00Z")
	for _, err := range client.Messages.AllIncoming(t.Context(), IncomingQuery{}) {
		same(t, status(err), 401)
	}
}

func TestAKeyGoesInAHeaderForAllThatIsSent(t *testing.T) {
	answers := make([]answer, 12)
	for i := range answers {
		answers[i] = sent
	}
	client, calls := api(t, answers...)
	ctx, key := t.Context(), "order 1024"
	for _, send := range []func() (string, error){
		func() (string, error) { return client.Messages.Text(ctx, TextMessage{IdempotencyKey: key}) },
		func() (string, error) { return client.Messages.Template(ctx, TemplateMessage{IdempotencyKey: key}) },
		func() (string, error) { return client.Messages.Image(ctx, ImageMessage{IdempotencyKey: key}) },
		func() (string, error) { return client.Messages.Video(ctx, VideoMessage{IdempotencyKey: key}) },
		func() (string, error) { return client.Messages.Audio(ctx, AudioMessage{IdempotencyKey: key}) },
		func() (string, error) { return client.Messages.Document(ctx, DocumentMessage{IdempotencyKey: key}) },
		func() (string, error) { return client.Messages.Location(ctx, LocationMessage{IdempotencyKey: key}) },
		func() (string, error) { return client.Messages.Contact(ctx, ContactMessage{IdempotencyKey: key}) },
		func() (string, error) {
			_, err := client.OTP.Send(ctx, OTPRequest{IdempotencyKey: key})
			return "", err
		},
		func() (string, error) {
			_, err := client.PaymentLinks.Create(ctx, PaymentLinkRequest{IdempotencyKey: key})
			return "", err
		},
		func() (string, error) {
			return "", client.RequestWithKey(ctx, key, http.MethodPost, "/messages/text", map[string]any{}, nil)
		},
	} {
		if _, err := send(); err != nil {
			t.Error(err)
		}
	}
	same(t, len(*calls), 11)
	for _, call := range *calls {
		same(t, call.request.Header.Get("Idempotency-Key"), key)
		for name := range call.body {
			if strings.EqualFold(name, "idempotencyKey") {
				t.Errorf("%s holds the key in its body", call.request.URL.Path)
			}
		}
	}

	_, err := client.Messages.Text(ctx, TextMessage{Receiver: "1", Text: "Hello"})
	same(t, []any{err, (*calls)[11].request.Header.Values("Idempotency-Key")}, []any{nil, []string(nil)})
}

func TestAKeyThatCannotBeSentIsRefusedBeforeCalling(t *testing.T) {
	client, calls := api(t)
	for _, key := range []string{"commandé", "a\r\nX-Other: 1", "a\n", strings.Repeat("a", 256)} {
		_, err := client.Messages.Text(t.Context(), TextMessage{Receiver: "1", Text: "Hello", IdempotencyKey: key})
		var refused *Error
		if !errors.As(err, &refused) || refused.Uncertain || !strings.Contains(refused.Message, "1 to 255") {
			t.Errorf("%q: %v", key, err)
		}
	}
	same(t, len(*calls), 0)
}

func TestTheFirstRequestWithAKeyCanStillBeRunning(t *testing.T) {
	client, _ := api(t, refusal(409, "Still running"))
	_, err := client.Messages.Text(t.Context(), TextMessage{Receiver: "1", Text: "Hello", IdempotencyKey: "a"})
	var refused *Error
	if !errors.As(err, &refused) || refused.Status != 409 || !refused.Uncertain {
		t.Errorf("%#v", err)
	}
}
