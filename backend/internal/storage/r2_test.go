package storage

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"feedsystem_video_go/internal/config"

	"github.com/aws/aws-sdk-go-v2/service/s3"
)

func TestR2PresignsUploadPartWithIntegrityHeaders(t *testing.T) {
	t.Setenv("R2_ENDPOINT", "https://account.r2.cloudflarestorage.com/")
	t.Setenv("R2_PUBLIC_URL", "media.example.com")
	t.Setenv("R2_BUCKET", "videos")
	t.Setenv("R2_ACCESS_KEY_ID", "test-key")
	t.Setenv("R2_SECRET_ACCESS_KEY", "test-secret")
	r2, err := NewR2(config.DefaultLocalConfig().R2)
	if err != nil {
		t.Fatal(err)
	}
	const key = "videos/1/20260101/clip.mp4"
	if public := r2.PublicURL(key); public != "https://media.example.com/"+key {
		t.Errorf("unexpected public URL: %s", public)
	}
	signed, err := r2.PresignPart(t.Context(), key, "r2-upload-id", 2, 1, "DMF1ucDxtqgxw5niaXcmYQ==")
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(signed)
	if err != nil {
		t.Fatal(err)
	}
	if u.Host != "account.r2.cloudflarestorage.com" || u.Path != "/videos/"+key {
		t.Errorf("unexpected upload host or path: %s%s", u.Host, u.Path)
	}
	query := u.Query()
	if query.Get("partNumber") != "2" || query.Get("uploadId") != "r2-upload-id" ||
		query.Get("X-Amz-Expires") != "900" || query.Get("X-Amz-Signature") == "" ||
		query.Get("X-Amz-SignedHeaders") != "content-length;content-md5;host" {
		t.Errorf("unexpected presign parameters: %v", query)
	}
}

type r2TestHTTPClient func(*http.Request) (*http.Response, error)

func (f r2TestHTTPClient) Do(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestR2PutObjectSendsImageContentType(t *testing.T) {
	r2, err := NewR2(config.R2Config{
		Endpoint:        "https://account.r2.cloudflarestorage.com",
		Bucket:          "media",
		PublicURL:       "media.example.com",
		AccessKeyID:     "test-key",
		SecretAccessKey: "test-secret",
	})
	if err != nil {
		t.Fatal(err)
	}
	const key = "avatars/1/avatar.png"
	const contents = "\x89PNG\r\n\x1a\nPNG data"
	opts := r2.client.Options()
	opts.HTTPClient = r2TestHTTPClient(func(req *http.Request) (*http.Response, error) {
		if req.Method != http.MethodPut || req.URL.Path != "/media/"+key {
			t.Errorf("unexpected R2 request: %s %s", req.Method, req.URL.Path)
		}
		if req.Header.Get("Content-Type") != "image/png" || req.ContentLength != int64(len(contents)) {
			t.Errorf("unexpected upload metadata: type %q, length %d", req.Header.Get("Content-Type"), req.ContentLength)
		}
		defer req.Body.Close()
		body, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
		if string(body) != contents {
			t.Errorf("unexpected body %q", body)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
	})
	r2.client = s3.New(opts)
	if err := r2.PutObject(t.Context(), key, strings.NewReader(contents), int64(len(contents)), "image/png"); err != nil {
		t.Fatal(err)
	}
}
