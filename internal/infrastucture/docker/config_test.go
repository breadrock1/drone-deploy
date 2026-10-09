package docker

import (
	"encoding/base64"
	"testing"
)

func TestRegistryConfig_GetRegistryAuth(t *testing.T) {
	cfg := RegistryConfig{
		Host:     "dev.sova.local:5000",
		Username: "sova",
		Password: "12345678",
	}

	got := cfg.GetRegistryAuth()
	want := base64.RawStdEncoding.EncodeToString([]byte("sova:12345678"))
	if got != want {
		t.Errorf("GetRegistryAuth() = %q, want %q", got, want)
	}
}

func TestRegistryConfig_GetRegistryAuth_EmptyCredentials(t *testing.T) {
	cfg := RegistryConfig{}

	got := cfg.GetRegistryAuth()
	want := base64.RawStdEncoding.EncodeToString([]byte(":"))
	if got != want {
		t.Errorf("GetRegistryAuth() with empty credentials = %q, want %q", got, want)
	}

	// Result must round-trip back to the plain "user:password" pair.
	decoded, err := base64.RawStdEncoding.DecodeString(got)
	if err != nil {
		t.Fatalf("GetRegistryAuth output is not valid base64: %v", err)
	}
	if string(decoded) != ":" {
		t.Errorf("decoded = %q, want %q", decoded, ":")
	}
}
