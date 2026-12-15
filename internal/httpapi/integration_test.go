//go:build integration

package httpapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"eplace/internal/database"
	"eplace/internal/storage"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/minio/minio-go/v7"
	minioCredentials "github.com/minio/minio-go/v7/pkg/credentials"
)

func TestMarketplaceIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	dsn := os.Getenv("TEST_DATABASE_URL")
	endpoint := os.Getenv("TEST_MINIO_ENDPOINT")
	if dsn == "" || endpoint == "" {
		t.Fatal("Set TEST_DATABASE_URL and TEST_MINIO_ENDPOINT; see README")
	}
	access := os.Getenv("TEST_MINIO_ACCESS_KEY")
	if access == "" {
		access = "eplace"
	}
	secret := os.Getenv("TEST_MINIO_SECRET_KEY")
	if secret == "" {
		secret = "eplace-local-password"
	}
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := "test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err = admin.Exec(ctx, "CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public"); err != nil {
		t.Fatal(err)
	}
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE") }()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema + ",public"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err = database.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	bucket := "test-" + uuid.NewString()
	store, err := storage.New(ctx, endpoint, access, secret, bucket, false)
	if err != nil {
		t.Fatal(err)
	}
	client, err := minio.New(endpoint, &minio.Options{Creds: minioCredentials.NewStaticV4(access, secret, "")})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		for obj := range client.ListObjects(context.Background(), bucket, minio.ListObjectsOptions{Recursive: true}) {
			if obj.Err == nil {
				_ = client.RemoveObject(context.Background(), bucket, obj.Key, minio.RemoveObjectOptions{})
			}
		}
		_ = client.RemoveBucket(context.Background(), bucket)
	}()
	server := httptest.NewServer(New(pool, store, "integration-secret-at-least-32-bytes", slog.New(slog.NewTextHandler(io.Discard, nil))).Handler())
	defer server.Close()
	request := func(method, path, token string, body io.Reader, content string, want int) []byte {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, method, server.URL+path, body)
		if err != nil {
			t.Fatal(err)
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if content != "" {
			req.Header.Set("Content-Type", content)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != want {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, res.StatusCode, want, data)
		}
		return data
	}
	jsonReq := func(method, path, token, body string, want int) map[string]any {
		t.Helper()
		data := request(method, path, token, strings.NewReader(body), "application/json", want)
		var result map[string]any
		if len(data) > 0 && data[0] == '{' {
			if err := json.Unmarshal(data, &result); err != nil {
				t.Fatal(err)
			}
		}
		return result
	}
	seller := jsonReq("POST", "/api/register", "", `{"email":"seller@example.com","password":"password123"}`, 201)["token"].(string)
	buyer := jsonReq("POST", "/api/register", "", `{"email":"buyer@example.com","password":"password123"}`, 201)["token"].(string)
	jsonReq("POST", "/api/register", "", `{"email":"seller@example.com","password":"password123"}`, 409)
	jsonReq("POST", "/api/login", "", `{"email":"seller@example.com","password":"wrongpass"}`, 401)
	jsonReq("POST", "/api/login", "", `{"email":"seller@example.com","password":"password123"}`, 200)
	product := `{"title":"Alpha Lamp","description":"A lovely lamp","price":1500,"category_id":1}`
	jsonReq("POST", "/api/products", "", product, 401)
	jsonReq("POST", "/api/products", seller, `{"title":"x","description":"bad","price":0,"category_id":1}`, 400)
	id := int64(jsonReq("POST", "/api/products", seller, product, 201)["id"].(float64))
	path := fmt.Sprintf("/api/products/%d", id)
	jsonReq("PUT", path, buyer, product, 403)
	jsonReq("DELETE", path, buyer, "", 403)
	jsonReq("POST", "/api/products", seller, strings.Replace(product, "Alpha Lamp", "Beta Lamp", 1), 201)
	result := jsonReq("GET", "/api/products?q=lAmP&category=1&min=1000&max=2000&limit=1&page=2", "", "", 200)
	if result["total"].(float64) != 2 || len(result["items"].([]any)) != 1 {
		t.Fatalf("bad pagination: %+v", result)
	}
	result = jsonReq("GET", "/api/products?q=Alpha&category=2", "", "", 200)
	if result["total"].(float64) != 0 {
		t.Fatalf("bad filter: %+v", result)
	}
	png, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jRZkAAAAASUVORK5CYII=")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	form := multipart.NewWriter(&buf)
	part, err := form.CreateFormFile("file", "image.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = part.Write(png); err != nil {
		t.Fatal(err)
	}
	if err = form.Close(); err != nil {
		t.Fatal(err)
	}
	uploaded := request("POST", path+"/images", seller, &buf, form.FormDataContentType(), 201)
	var image struct {
		ID  int64  `json:"id"`
		URL string `json:"url"`
	}
	if err = json.Unmarshal(uploaded, &image); err != nil {
		t.Fatal(err)
	}
	if got := request("GET", image.URL, "", nil, "", 200); !bytes.Equal(got, png) {
		t.Fatal("image differs")
	}
	jsonReq("DELETE", fmt.Sprintf("/api/images/%d", image.ID), buyer, "", 403)
	jsonReq("POST", path+"/purchase", seller, "", 400)
	purchase := jsonReq("POST", path+"/purchase", buyer, "", 201)
	if purchase["points"].(float64) != 1 {
		t.Fatalf("expected top category point: %+v", purchase)
	}
	jsonReq("POST", path+"/purchase", buyer, "", 409)
	if me := jsonReq("GET", "/api/me", buyer, "", 200); me["points"].(float64) != 1 {
		t.Fatalf("bad balance: %+v", me)
	}
	jsonReq("DELETE", fmt.Sprintf("/api/images/%d", image.ID), seller, "", 200)
	request("GET", image.URL, "", nil, "", 404)
	jsonReq("DELETE", path, seller, "", 200)
	request("GET", path, "", nil, "", 404)
}
