package httpserver

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"

	"drone-deploy/cmd/deploy-server/httpserver/form"
)

func TestExtractContainerIDParameter(t *testing.T) {
	app := fiber.New()
	var (
		got    string
		gotErr error
	)
	app.Get("/:container_id", func(c *fiber.Ctx) error {
		got, gotErr = ExtractContainerIDParameter(c)
		return nil
	})

	req := httptest.NewRequest(http.MethodGet, "/cid123", nil)
	if _, err := app.Test(req, -1); err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if got != "cid123" || gotErr != nil {
		t.Errorf("got %q/%v, want %q/nil", got, gotErr, "cid123")
	}
}

func TestExtractContainerIDParameter_Empty(t *testing.T) {
	// A route that carries a different param: Params("container_id") is empty.
	app := fiber.New()
	var (
		gotErr error
	)
	app.Get("/:other", func(c *fiber.Ctx) error {
		_, gotErr = ExtractContainerIDParameter(c)
		return nil
	})
	req := httptest.NewRequest(http.MethodGet, "/anything", nil)
	if _, err := app.Test(req, -1); err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if gotErr == nil {
		t.Fatal("want an error when container_id is absent")
	}
}

func TestExtractInstanceIDParameter(t *testing.T) {
	app := fiber.New()
	var (
		got    string
		gotErr error
	)
	app.Get("/:instance_id", func(c *fiber.Ctx) error {
		got, gotErr = ExtractInstanceIDParameter(c)
		return nil
	})

	req := httptest.NewRequest(http.MethodGet, "/main", nil)
	if _, err := app.Test(req, -1); err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if got != "main" || gotErr != nil {
		t.Errorf("got %q/%v, want %q/nil", got, gotErr, "main")
	}
}

func TestExtractInstanceIDParameter_Empty(t *testing.T) {
	// A route that carries a different param: Params("instance_id") is empty.
	app := fiber.New()
	var (
		gotErr error
	)
	app.Get("/:other", func(c *fiber.Ctx) error {
		_, gotErr = ExtractInstanceIDParameter(c)
		return nil
	})
	req := httptest.NewRequest(http.MethodGet, "/anything", nil)
	if _, err := app.Test(req, -1); err != nil {
		t.Fatalf("app.Test: %v", err)
	}
	if gotErr == nil {
		t.Fatal("want an error when instance_id is absent")
	}
}

func postJSONHandler(t *testing.T, handler func(c *fiber.Ctx) error) *fiber.App {
	t.Helper()
	app := fiber.New()
	app.Post("/", handler)
	return app
}

func TestExtractAddImageForm(t *testing.T) {
	var (
		got    *form.AddImageForm
		gotErr error
	)
	app := postJSONHandler(t, func(c *fiber.Ctx) error {
		got, gotErr = ExtractAddImageForm(c)
		return nil
	})

	do := func(t *testing.T, body string) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		if _, err := app.Test(req, -1); err != nil {
			t.Fatalf("app.Test: %v", err)
		}
	}

	t.Run("valid", func(t *testing.T) {
		do(t, `{"tag":"img:1"}`)
		if gotErr != nil || got == nil || got.Tag != "img:1" {
			t.Errorf("got %+v/%v, want tag img:1", got, gotErr)
		}
	})
	t.Run("missing tag", func(t *testing.T) {
		do(t, `{}`)
		if gotErr == nil {
			t.Fatal("want an error when tag is missing")
		}
	})
	t.Run("malformed json", func(t *testing.T) {
		do(t, `{nope`)
		if gotErr == nil {
			t.Fatal("want a parse error for malformed json")
		}
	})
}

func TestExtractDeployForm(t *testing.T) {
	var (
		got    *form.DeployForm
		gotErr error
	)
	app := postJSONHandler(t, func(c *fiber.Ctx) error {
		got, gotErr = ExtractDeployForm(c)
		return nil
	})

	do := func(t *testing.T, body string) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		if _, err := app.Test(req, -1); err != nil {
			t.Fatalf("app.Test: %v", err)
		}
	}

	t.Run("valid", func(t *testing.T) {
		do(t, `{"project":"p","service":"web","container":"app","image":"img:1"}`)
		if gotErr != nil || got == nil || got.Service != "web" || got.Image != "img:1" {
			t.Errorf("got %+v/%v, want service web + image img:1", got, gotErr)
		}
	})
	t.Run("missing image", func(t *testing.T) {
		do(t, `{"service":"web"}`)
		if gotErr == nil {
			t.Fatal("want an error when image is missing")
		}
	})
	t.Run("missing service", func(t *testing.T) {
		do(t, `{"image":"img:1"}`)
		if gotErr == nil {
			t.Fatal("want an error when service is missing")
		}
	})
	t.Run("malformed json", func(t *testing.T) {
		do(t, `{nope`)
		if gotErr == nil {
			t.Fatal("want a parse error for malformed json")
		}
	})
}
