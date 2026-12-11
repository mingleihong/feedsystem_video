package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadR2ConfigWithEnvOverrides(t *testing.T) {
	t.Setenv("R2_ENDPOINT", "")
	t.Setenv("R2_BUCKET", "env-bucket")
	t.Setenv("R2_ACCESS_KEY_ID", "test-key")
	t.Setenv("R2_SECRET_ACCESS_KEY", "test-secret")
	t.Setenv("R2_PUBLIC_URL", "")

	path := filepath.Join(t.TempDir(), "config.yaml")
	data := []byte(`r2:
  endpoint: https://account.r2.cloudflarestorage.com
  bucket: yaml-bucket
  public_url: https://media.example.com
`)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	want := R2Config{
		Endpoint:        "https://account.r2.cloudflarestorage.com",
		Bucket:          "env-bucket",
		AccessKeyID:     "test-key",
		SecretAccessKey: "test-secret",
		PublicURL:       "https://media.example.com",
	}
	if cfg.R2 != want {
		t.Errorf("R2 config = %+v; want %+v", cfg.R2, want)
	}
}
