package storage

import (
	"net/url"
	"testing"

	"feedsystem_video_go/internal/config"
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
