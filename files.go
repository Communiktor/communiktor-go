package communiktor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// Files takes the files that have no public link: made by your program, or
// kept in a private folder.
type Files struct{ client *Client }

// UploadedFile is a file ready to be sent.
type UploadedFile struct {
	// To give to a message, or to the header of a template.
	URL string `json:"url"`
	// The link works until then: do not schedule a message later.
	ExpiresAt time.Time `json:"expiresAt"`
}

// Upload hands over a file, 60 MB at most, and gives its link, which works for
// 7 days. The extension of the name says what the file is.
func (f *Files) Upload(ctx context.Context, filename string, content []byte, instance ...string) (*UploadedFile, error) {
	var file struct {
		UploadedFile
		Upload struct {
			URL string `json:"url"`
		} `json:"upload"`
	}
	if err := f.client.about(ctx, "/files", one(instance), map[string]any{"filename": filename, "size": len(content)}, &file); err != nil {
		return nil, err
	}
	if err := f.store(ctx, file.Upload.URL, content); err != nil {
		return nil, err
	}
	return &file.UploadedFile, nil
}

// store sends a file to the address the API gave for it: straight to the
// storage, without the API key.
func (f *Files) store(ctx context.Context, address string, content []byte) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodPut, address, bytes.NewReader(content))
	if err != nil {
		return notSent(0, err)
	}
	request.Header.Set("Content-Type", "application/octet-stream")
	storage := *f.client.http
	if storage.Timeout > 0 {
		// A slow line has time: one more second for each 50 KB.
		storage.Timeout += time.Duration(len(content)) * time.Second / 50_000
	}
	response, err := storage.Do(request)
	if err != nil {
		return notSent(0, err)
	}
	_ = response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return notSent(response.StatusCode, nil)
	}
	return nil
}

func notSent(status int, err error) *Error {
	said := "the file could not be sent"
	if status > 0 {
		said += fmt.Sprintf(" (%d)", status)
	}
	// The address lets anyone replace the file for a while: not in the logs.
	var failed *url.Error
	if errors.As(err, &failed) {
		err = failed.Err
	}
	if err != nil {
		said += ": " + err.Error()
	}
	return &Error{Status: status, Message: said + ". No message left: you can try again", cause: err}
}
