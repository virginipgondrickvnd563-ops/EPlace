package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"eplace/internal/database/db"
	"eplace/internal/storage"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"golang.org/x/crypto/bcrypt"
)

type Server struct {
	pool     *pgxpool.Pool
	q        *db.Queries
	store    storage.Store
	secret   []byte
	log      *slog.Logger
	requests *prometheus.CounterVec
	latency  *prometheus.HistogramVec
	registry *prometheus.Registry
}

func New(pool *pgxpool.Pool, store storage.Store, secret string, log *slog.Logger) *Server {
	reg := prometheus.NewRegistry()
	requests := prometheus.NewCounterVec(prometheus.CounterOpts{Name: "eplace_http_requests_total", Help: "HTTP requests by route and status."}, []string{"route", "status"})
	latency := prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "eplace_http_request_duration_seconds", Help: "HTTP request duration."}, []string{"route"})
	reg.MustRegister(requests, latency, prometheus.NewGoCollector(), prometheus.NewProcessCollector(prometheus.ProcessCollectorOpts{}))
	return &Server{pool: pool, q: db.New(pool), store: store, secret: []byte(secret), log: log, requests: requests, latency: latency, registry: reg}
}

type failure struct {
	status  int
	message string
}

func (e *failure) Error() string    { return e.message }
func bad(message string) error      { return &failure{400, message} }
func missing() error                { return &failure{404, "Товар или ресурс не найден"} }
func forbidden() error              { return &failure{403, "Нет доступа к этому товару"} }
func conflict(message string) error { return &failure{409, message} }

type endpoint func(http.ResponseWriter, *http.Request) error
type contextKey struct{}

func userID(r *http.Request) int64 { id, _ := r.Context().Value(contextKey{}).(int64); return id }

func (s *Server) wrap(fn endpoint, auth bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		r = r.WithContext(ctx)
		var err error
		if auth {
			token := bearer(r)
			var id int64
			id, err = s.verify(token)
			if err != nil {
				err = &failure{401, "Требуется авторизация"}
			} else {
				r = r.WithContext(context.WithValue(ctx, contextKey{}, id))
			}
		}
		if err == nil {
			err = fn(w, r)
		}
		if err != nil {
			var f *failure
			switch {
			case errors.As(err, &f):
			case errors.Is(err, pgx.ErrNoRows):
				f = &failure{404, "Ресурс не найден"}
			default:
				s.log.Error("request failed", "route", r.Pattern, "error", err)
				f = &failure{500, "Внутренняя ошибка сервера"}
			}
			writeJSON(w, f.status, map[string]string{"error": f.message})
		}
	}
}

func (s *Server) Handler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /health", s.wrap(func(w http.ResponseWriter, r *http.Request) error {
		if err := s.pool.Ping(r.Context()); err != nil {
			return err
		}
		writeJSON(w, 200, map[string]string{"status": "ok"})
		return nil
	}, false))
	m.Handle("GET /metrics", promhttp.HandlerFor(s.registry, promhttp.HandlerOpts{}))
	m.HandleFunc("POST /api/register", s.wrap(s.register, false))
	m.HandleFunc("POST /api/login", s.wrap(s.login, false))
	m.HandleFunc("GET /api/me", s.wrap(s.me, true))
	m.HandleFunc("GET /api/categories", s.wrap(s.categories, false))
	m.HandleFunc("GET /api/weekly-top", s.wrap(s.weeklyTop, false))
	m.HandleFunc("GET /api/products", s.wrap(s.list, false))
	m.HandleFunc("GET /api/products/{id}", s.wrap(s.detail, false))
	m.HandleFunc("POST /api/products", s.wrap(s.create, true))
	m.HandleFunc("PUT /api/products/{id}", s.wrap(s.update, true))
	m.HandleFunc("DELETE /api/products/{id}", s.wrap(s.remove, true))
	m.HandleFunc("POST /api/products/{id}/images", s.wrap(s.upload, true))
	m.HandleFunc("DELETE /api/images/{id}", s.wrap(s.deleteImage, true))
	m.HandleFunc("GET /api/images/{id}", s.wrap(s.image, false))
	m.HandleFunc("POST /api/products/{id}/purchase", s.wrap(s.purchase, true))
	m.HandleFunc("GET /api/purchases", s.wrap(s.history, true))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusWriter{ResponseWriter: w, status: 200}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		m.ServeHTTP(rec, r)
		route := r.Pattern
		if route == "" {
			route = "unmatched"
		}
		s.requests.WithLabelValues(route, strconv.Itoa(rec.status)).Inc()
		s.latency.WithLabelValues(route).Observe(time.Since(start).Seconds())
		s.log.Info("http", "method", r.Method, "route", r.Pattern, "duration", time.Since(start))
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (w *statusWriter) WriteHeader(status int) {
	if w.wrote {
		return
	}
	w.status = status
	w.wrote = true
	w.ResponseWriter.WriteHeader(status)
}
func (w *statusWriter) Write(p []byte) (int, error) {
	if !w.wrote {
		w.WriteHeader(200)
	}
	return w.ResponseWriter.Write(p)
}
func bearer(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if !strings.HasPrefix(h, "Bearer ") {
		return ""
	}
	return strings.TrimPrefix(h, "Bearer ")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func decode(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return bad("Некорректный JSON")
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return bad("Некорректный JSON")
	}
	return nil
}
func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		return 0, bad("Некорректный идентификатор")
	}
	return id, nil
}

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func readCredentials(w http.ResponseWriter, r *http.Request) (credentials, error) {
	var c credentials
	if err := decode(w, r, &c); err != nil {
		return c, err
	}
	c.Email = strings.ToLower(strings.TrimSpace(c.Email))
	a, err := mail.ParseAddress(c.Email)
	if err != nil || a.Address != c.Email || len(c.Email) > 254 || len(c.Password) < 8 || len(c.Password) > 72 {
		return c, bad("Укажите корректный email и пароль от 8 до 72 байт")
	}
	return c, nil
}
func (s *Server) token(id int64) (string, error) {
	now := time.Now()
	return jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject: strconv.FormatInt(id, 10), IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(24 * time.Hour)),
	}).SignedString(s.secret)
}
func (s *Server) verify(token string) (int64, error) {
	claims := new(jwt.RegisteredClaims)
	_, err := jwt.ParseWithClaims(token, claims, func(t *jwt.Token) (any, error) { return s.secret, nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired())
	if err != nil {
		return 0, err
	}
	id, err := strconv.ParseInt(claims.Subject, 10, 64)
	if err != nil || id < 1 {
		return 0, fmt.Errorf("invalid subject")
	}
	return id, nil
}
func (s *Server) register(w http.ResponseWriter, r *http.Request) error {
	c, err := readCredentials(w, r)
	if err != nil {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(c.Password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	u, err := s.q.CreateUser(r.Context(), db.CreateUserParams{Email: c.Email, PasswordHash: string(hash)})
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return conflict("Email уже зарегистрирован")
	}
	if err != nil {
		return err
	}
	return s.authResponse(w, 201, u)
}
func (s *Server) login(w http.ResponseWriter, r *http.Request) error {
	c, err := readCredentials(w, r)
	if err != nil {
		return err
	}
	u, err := s.q.UserByEmail(r.Context(), c.Email)
	if errors.Is(err, pgx.ErrNoRows) {
		return &failure{401, "Неверный email или пароль"}
	}
	if err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(c.Password)) != nil {
		return &failure{401, "Неверный email или пароль"}
	}
	return s.authResponse(w, 200, u)
}
func (s *Server) authResponse(w http.ResponseWriter, status int, u db.User) error {
	token, err := s.token(u.ID)
	if err != nil {
		return err
	}
	writeJSON(w, status, map[string]any{"token": token, "user": map[string]any{"id": u.ID, "email": u.Email}})
	return nil
}
func (s *Server) me(w http.ResponseWriter, r *http.Request) error {
	u, err := s.q.UserByID(r.Context(), userID(r))
	if err != nil {
		return err
	}
	points, err := s.q.Points(r.Context(), u.ID)
	if err != nil {
		return err
	}
	writeJSON(w, 200, map[string]any{"id": u.ID, "email": u.Email, "points": points})
	return nil
}
func (s *Server) categories(w http.ResponseWriter, r *http.Request) error {
	cats, err := s.q.Categories(r.Context())
	if err != nil {
		return err
	}
	out := make([]map[string]any, 0, len(cats))
	for _, c := range cats {
		out = append(out, map[string]any{"id": c.ID, "name": c.Name})
	}
	writeJSON(w, 200, out)
	return nil
}
func (s *Server) weeklyTop(w http.ResponseWriter, r *http.Request) error {
	c, err := s.q.WeeklyTop(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, 200, map[string]any{"id": c.ID, "name": c.Name})
	return nil
}

type productInput struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Price       int64  `json:"price"`
	CategoryID  int64  `json:"category_id"`
}

func validateProduct(p *productInput) error {
	p.Title = strings.TrimSpace(p.Title)
	p.Description = strings.TrimSpace(p.Description)
	if utf8.RuneCountInString(p.Title) < 2 || utf8.RuneCountInString(p.Title) > 120 ||
		utf8.RuneCountInString(p.Description) < 5 || utf8.RuneCountInString(p.Description) > 4000 ||
		p.Price < 1 || p.Price > 1000000000 || p.CategoryID < 1 {
		return bad("Проверьте название, описание, цену и категорию")
	}
	return nil
}
func (s *Server) input(w http.ResponseWriter, r *http.Request) (productInput, error) {
	var p productInput
	if err := decode(w, r, &p); err != nil {
		return p, err
	}
	if err := validateProduct(&p); err != nil {
		return p, err
	}
	exists, err := s.q.CategoryExists(r.Context(), p.CategoryID)
	if err != nil {
		return p, err
	}
	if !exists {
		return p, bad("Категория не найдена")
	}
	return p, nil
}
func (s *Server) create(w http.ResponseWriter, r *http.Request) error {
	p, err := s.input(w, r)
	if err != nil {
		return err
	}
	id, err := s.q.CreateProduct(r.Context(), db.CreateProductParams{SellerID: userID(r), CategoryID: p.CategoryID, Title: p.Title, Description: p.Description, Price: p.Price})
	if err != nil {
		return err
	}
	writeJSON(w, 201, map[string]int64{"id": id})
	return nil
}
func (s *Server) update(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	p, err := s.input(w, r)
	if err != nil {
		return err
	}
	n, err := s.q.UpdateProduct(r.Context(), db.UpdateProductParams{ID: id, SellerID: userID(r), CategoryID: p.CategoryID, Title: p.Title, Description: p.Description, Price: p.Price})
	if err != nil {
		return err
	}
	if n == 0 {
		return forbidden()
	}
	writeJSON(w, 200, map[string]int64{"id": id})
	return nil
}

type productView struct {
	ID          int64     `json:"id"`
	SellerID    int64     `json:"seller_id"`
	CategoryID  int64     `json:"category_id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Price       int64     `json:"price"`
	Category    string    `json:"category"`
	Seller      string    `json:"seller"`
	CreatedAt   time.Time `json:"created_at"`
	Sold        bool      `json:"sold"`
	Images      []string  `json:"images"`
}

func (s *Server) images(ctx context.Context, id int64) ([]string, error) {
	rows, err := s.q.ProductImages(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows))
	for _, im := range rows {
		out = append(out, fmt.Sprintf("/api/images/%d", im.ID))
	}
	return out, nil
}
func view(id, seller, cat int64, title, desc string, price int64, category, email string, created pgtype.Timestamptz, sold bool) productView {
	return productView{id, seller, cat, title, desc, price, category, email, created.Time, sold, []string{}}
}
func (s *Server) detail(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	p, err := s.q.ProductByID(r.Context(), id)
	if err != nil {
		return err
	}
	v := view(p.ID, p.SellerID, p.CategoryID, p.Title, p.Description, p.Price, p.Category, p.Seller, p.CreatedAt, p.Sold)
	v.Images, err = s.images(r.Context(), id)
	if err != nil {
		return err
	}
	writeJSON(w, 200, v)
	return nil
}
func number(raw string, fallback, max int64) (int64, error) {
	if raw == "" {
		return fallback, nil
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 0 || n > max {
		return 0, bad("Некорректные параметры фильтра")
	}
	return n, nil
}
func (s *Server) list(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	category, e := number(q.Get("category"), 0, 1<<62)
	if e != nil {
		return e
	}
	min, e := number(q.Get("min"), 0, 1000000000)
	if e != nil {
		return e
	}
	max, e := number(q.Get("max"), 0, 1000000000)
	if e != nil {
		return e
	}
	page, e := number(q.Get("page"), 1, 100000)
	if e != nil || page < 1 {
		return bad("Некорректная страница")
	}
	limit, e := number(q.Get("limit"), 12, 48)
	if e != nil || limit < 1 {
		return bad("Некорректный размер страницы")
	}
	seller, e := number(q.Get("seller"), 0, 1<<62)
	if e != nil {
		return e
	}
	if seller != 0 && q.Get("mine") == "true" {
		return bad("Некорректный фильтр")
	}
	if q.Get("mine") == "true" {
		id, err := s.verify(bearer(r))
		if err != nil {
			return &failure{401, "Требуется авторизация"}
		}
		seller = id
	}
	if max != 0 && min > max {
		return bad("Минимальная цена больше максимальной")
	}
	search := strings.TrimSpace(q.Get("q"))
	if utf8.RuneCountInString(search) > 120 {
		return bad("Слишком длинный запрос")
	}
	search = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(search)
	count, err := s.q.CountProducts(r.Context(), db.CountProductsParams{Column1: search, Column2: category, Column3: min, Column4: max, Column5: seller})
	if err != nil {
		return err
	}
	rows, err := s.q.ListProducts(r.Context(), db.ListProductsParams{Column1: search, Column2: category, Column3: min, Column4: max, Column5: seller, Limit: int32(limit), Offset: int32((page - 1) * limit)})
	if err != nil {
		return err
	}
	out := make([]productView, 0, len(rows))
	for _, p := range rows {
		v := view(p.ID, p.SellerID, p.CategoryID, p.Title, p.Description, p.Price, p.Category, p.Seller, p.CreatedAt, p.Sold)
		v.Images, err = s.images(r.Context(), p.ID)
		if err != nil {
			return err
		}
		out = append(out, v)
	}
	writeJSON(w, 200, map[string]any{"items": out, "total": count, "page": page, "limit": limit})
	return nil
}
