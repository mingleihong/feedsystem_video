package upload

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

const pngSample = "\x89PNG\r\n\x1a\nPNG data"

type imageStorageStub struct {
	key         string
	contentType string
	size        int64
	body        []byte
	err         error
}

func (s *imageStorageStub) PutObject(_ context.Context, key string, body io.Reader, size int64, contentType string) error {
	s.key = key
	s.contentType = contentType
	s.size = size
	data, err := io.ReadAll(body)
	if err != nil {
		return err
	}
	s.body = data
	return s.err
}

func (s *imageStorageStub) PublicURL(key string) string {
	return "https://media.example.com/" + key
}

func imageRequest(t *testing.T, filename string, contents []byte) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(contents); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/", &body)
	c.Request.Header.Set("Content-Type", form.FormDataContentType())
	return c, rec
}

func TestImageUploadsOriginalBytesWithDetectedContentType(t *testing.T) {
	for _, tc := range []struct {
		filename    string
		contents    string
		contentType string
	}{
		{"cover.JPG", "\xff\xd8\xffJPEG data", "image/jpeg"},
		{"cover.jpeg", "\xff\xd8\xffJPEG data", "image/jpeg"},
		{"cover.png", pngSample, "image/png"},
		{"cover.webp", "RIFF\x10\x00\x00\x00WEBPVP8 WEBP data", "image/webp"},
	} {
		t.Run(tc.filename, func(t *testing.T) {
			contents := []byte(tc.contents)
			c, rec := imageRequest(t, tc.filename, contents)
			store := &imageStorageStub{}
			const objectDir = "covers/7/20261211"
			url, ok := Image(c, store, objectDir)
			if !ok {
				t.Fatalf("upload failed with %d: %s", rec.Code, rec.Body.String())
			}
			if path.Dir(store.key) != objectDir || path.Ext(store.key) != strings.ToLower(path.Ext(tc.filename)) ||
				strings.EqualFold(path.Base(store.key), tc.filename) {
				t.Errorf("unexpected object key %q", store.key)
			}
			if url != store.PublicURL(store.key) {
				t.Errorf("unexpected public URL %q", url)
			}
			if store.contentType != tc.contentType || store.size != int64(len(contents)) || !bytes.Equal(store.body, contents) {
				t.Errorf("upload changed content or metadata: type %q, size %d, body %q", store.contentType, store.size, store.body)
			}
		})
	}
}

func TestImageRejectsInvalidFilesBeforeWritingToStorage(t *testing.T) {
	for _, tc := range []struct {
		name     string
		filename string
		contents []byte
	}{
		{"empty", "avatar.png", nil},
		{"mismatched type", "avatar.jpg", []byte(pngSample)},
		{"unsupported extension", "avatar.gif", []byte("GIF89a")},
		{"over file limit", "avatar.png", make([]byte, maxImageSize+1)},
		{"over request limit", "avatar.png", make([]byte, maxImageSize+(1<<20)+1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, rec := imageRequest(t, tc.filename, tc.contents)
			store := &imageStorageStub{}
			if url, ok := Image(c, store, "avatars/7"); ok || url != "" || rec.Code != http.StatusBadRequest {
				t.Fatalf("unexpected result: %q, %v, %d, %s", url, ok, rec.Code, rec.Body.String())
			}
			if store.key != "" {
				t.Errorf("invalid file reached storage at %q", store.key)
			}
		})
	}
}

func TestImageReturnsNoURLWhenStorageWriteFails(t *testing.T) {
	c, rec := imageRequest(t, "avatar.png", []byte(pngSample))
	store := &imageStorageStub{err: errors.New("storage unavailable")}
	if url, ok := Image(c, store, "avatars/7"); ok || url != "" || rec.Code != http.StatusBadGateway {
		t.Fatalf("unexpected result: %q, %v, %d, %s", url, ok, rec.Code, rec.Body.String())
	}
}
