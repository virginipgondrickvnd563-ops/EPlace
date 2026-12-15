package httpapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"eplace/internal/mocks"
	"github.com/stretchr/testify/mock"
)

func testServer() *Server {
	return New(nil, nil, "a-test-secret-with-at-least-32-bytes", slog.New(slog.NewTextHandler(io.Discard, nil)))
}
func TestAuthorization(t *testing.T) {
	s := testServer()
	token, err := s.token(42)
	if err != nil {
		t.Fatal(err)
	}
	if id, err := s.verify(token); err != nil || id != 42 {
		t.Fatalf("verify: %d %v", id, err)
	}
	if _, err = s.verify(token + "x"); err == nil {
		t.Fatal("tampered token accepted")
	}
	for _, header := range []string{"", "invalid", token, "Bearer invalid"} {
		r := httptest.NewRequest(http.MethodPost, "/api/products", strings.NewReader("{}"))
		r.Header.Set("Authorization", header)
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		if w.Code != 401 {
			t.Errorf("header %q: got %d", header, w.Code)
		}
	}
}
func TestProductValidation(t *testing.T) {
	valid := productInput{Title: "  Лампа  ", Description: "Описание", Price: 100, CategoryID: 1}
	if err := validateProduct(&valid); err != nil || valid.Title != "Лампа" {
		t.Fatalf("valid: %+v %v", valid, err)
	}
	for _, p := range []productInput{
		{Title: "x", Description: "Описание", Price: 100, CategoryID: 1},
		{Title: "Лампа", Description: "x", Price: 100, CategoryID: 1},
		{Title: "Лампа", Description: "Описание", Price: 0, CategoryID: 1},
		{Title: "Лампа", Description: "Описание", Price: 100, CategoryID: 0},
	} {
		if validateProduct(&p) == nil {
			t.Errorf("accepted %+v", p)
		}
	}
}
func TestImageValidation(t *testing.T) {
	for _, data := range [][]byte{[]byte("<svg></svg>"), []byte("hello"), {0, 1, 2}} {
		if _, _, err := imageType(data); err == nil {
			t.Errorf("accepted %q", data)
		}
	}
	if typ, ext, err := imageType([]byte{0xff, 0xd8, 0xff, 0xe0, 0}); err != nil || typ != "image/jpeg" || ext != "jpg" {
		t.Fatalf("%s %s %v", typ, ext, err)
	}
}
func TestCleanupUsesObjectStore(t *testing.T) {
	store := mocks.NewStore(t)
	store.EXPECT().Delete(mock.MatchedBy(func(ctx context.Context) bool { return ctx != nil }), "products/1/a.jpg").Return(errors.New("storage unavailable")).Once()
	s := testServer()
	s.store = store
	s.clean("products/1/a.jpg")
}
func TestInvalidInputAndFilters(t *testing.T) {
	s := testServer()
	for _, path := range []string{"/api/products?page=0", "/api/products?min=9&max=2", "/api/products?limit=49", "/api/products?category=-1"} {
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 400 {
			t.Errorf("%s: %d %s", path, w.Code, w.Body.String())
		}
	}
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequest("POST", "/api/register", strings.NewReader(`{"email":"bad","password":"short"}`)))
	if w.Code != 400 {
		t.Fatalf("got %d", w.Code)
	}
}
