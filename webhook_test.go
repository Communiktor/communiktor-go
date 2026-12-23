package communiktor

import (
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const (
	secret = "whsec_test"
	body   = `{"event":"message.incoming","instance":"SHOP","data":{"message":{"text":"Ça va ? 👋","sender":null},"metadata":{}}}`
)

func sign(body string, at time.Time, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "%d.%s", at.Unix(), body)
	return fmt.Sprintf("t=%d,v1=%x", at.Unix(), mac.Sum(nil))
}

func TestReadsAnEventThatComesFromCommuniktor(t *testing.T) {
	request := httptest.NewRequest("POST", "/webhooks", strings.NewReader(body))
	request.Header.Set("X-Communiktor-Signature", sign(body, time.Now(), secret))
	event, err := ReadWebhook(request, secret)
	if err != nil {
		t.Fatal(err)
	}
	var data IncomingEvent
	if err := event.Read(&data); err != nil || event.Name != "message.incoming" || data.Message.Text != "Ça va ? 👋" {
		t.Error(event, data, err)
	}
}

func TestRefusesAnyOther(t *testing.T) {
	now := time.Now()
	for name, c := range map[string][3]string{
		"changed":        {strings.Replace(body, "SHOP", "EVIL", 1), sign(body, now, secret), secret},
		"another secret": {body, sign(body, now, "whsec_other"), secret},
		"too old":        {body, sign(body, now.Add(-6*time.Minute), secret), secret},
		"not signed":     {body, "", secret},
		"badly written":  {body, sign(body, now, secret) + "\n", secret},
		"16 digits":      {body, "t=" + strings.Repeat("9", 16) + ",v1=" + strings.Repeat("0", 64), secret},
		"400 digits":     {body, "t=" + strings.Repeat("9", 400) + ",v1=" + strings.Repeat("0", 64), secret},
		"no secret set":  {body, sign(body, now, ""), ""},
	} {
		if _, err := VerifyWebhook([]byte(c[0]), c[1], c[2]); !errors.Is(err, ErrSignature) {
			t.Error(name, err)
		}
	}
}

// Shared by all our libraries: a change here would break them.
func TestTheSameSignatureAsTheOtherLibraries(t *testing.T) {
	event, err := verify([]byte(`{"event":"instance.connected","instance":"SHOP","data":null}`), "t=1793181600,v1=e8c3f758bd2f87426cec60a62b1763754869168a30ab0d940dc79b8a4e6d5694", "whsec_shared", time.Unix(1793181600, 0))
	if err != nil || event.Name != "instance.connected" {
		t.Error(event, err)
	}
}
