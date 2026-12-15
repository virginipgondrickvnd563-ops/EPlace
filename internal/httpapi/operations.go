package httpapi

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"eplace/internal/database/db"
	"github.com/google/uuid"
)

func (s *Server) purchase(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// Serialize purchases while determining the weekly leader and awarding points.
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(73482911)"); err != nil {
		return err
	}
	q := s.q.WithTx(tx)
	p, err := q.LockProduct(ctx, id)
	if err != nil {
		return err
	}
	if p.SellerID == userID(r) {
		return bad("Нельзя купить собственный товар")
	}
	sold, err := q.IsSold(ctx, id)
	if err != nil {
		return err
	}
	if sold {
		return conflict("Товар уже куплен")
	}
	top, err := q.WeeklyTop(ctx)
	if err != nil {
		return err
	}
	var points int32
	if top.ID == p.CategoryID {
		points = 1
	}
	purchaseID, err := q.CreatePurchase(ctx, db.CreatePurchaseParams{ProductID: id, BuyerID: userID(r), Points: points})
	if err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	writeJSON(w, 201, map[string]any{"id": purchaseID, "points": points})
	return nil
}
func (s *Server) history(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.q.PurchaseHistory(r.Context(), userID(r))
	if err != nil {
		return err
	}
	out := make([]map[string]any, 0, len(rows))
	for _, p := range rows {
		out = append(out, map[string]any{"id": p.ID, "product_id": p.ProductID, "title": p.Title, "points": p.Points, "created_at": p.CreatedAt.Time})
	}
	writeJSON(w, 200, out)
	return nil
}
func (s *Server) clean(key string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := s.store.Delete(ctx, key); err != nil {
		s.log.Error("object cleanup failed", "key", key, "error", err)
	}
}
func (s *Server) remove(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)
	p, err := q.LockProduct(ctx, id)
	if err != nil {
		return err
	}
	if p.SellerID != userID(r) {
		return forbidden()
	}
	images, err := q.ProductImages(ctx, id)
	if err != nil {
		return err
	}
	if err = q.ClearImages(ctx, id); err != nil {
		return err
	}
	if _, err = q.DeleteProduct(ctx, db.DeleteProductParams{ID: id, SellerID: userID(r)}); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	for _, im := range images {
		s.clean(im.ObjectKey)
	}
	writeJSON(w, 200, map[string]bool{"deleted": true})
	return nil
}
func imageType(data []byte) (string, string, error) {
	switch http.DetectContentType(data) {
	case "image/jpeg":
		return "image/jpeg", "jpg", nil
	case "image/png":
		return "image/png", "png", nil
	case "image/webp":
		return "image/webp", "webp", nil
	default:
		return "", "", bad("Разрешены только JPEG, PNG и WebP")
	}
}
func (s *Server) upload(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	r.Body = http.MaxBytesReader(w, r.Body, 5<<20+1024)
	if err = r.ParseMultipartForm(5 << 20); err != nil {
		return bad("Файл слишком большой или некорректен")
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	f, _, err := r.FormFile("file")
	if err != nil {
		return bad("Укажите файл")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 5<<20+1))
	if err != nil {
		return err
	}
	if len(data) > 5<<20 || len(data) == 0 {
		return bad("Максимальный размер файла 5 МБ")
	}
	content, ext, err := imageType(data)
	if err != nil {
		return err
	}
	ctx := r.Context()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)
	p, err := q.LockProduct(ctx, id)
	if err != nil {
		return err
	}
	if p.SellerID != userID(r) {
		return forbidden()
	}
	images, err := q.ProductImages(ctx, id)
	if err != nil {
		return err
	}
	if len(images) >= 5 {
		return conflict("Можно прикрепить не более 5 изображений")
	}
	key := fmt.Sprintf("products/%d/%s.%s", id, uuid.NewString(), ext)
	if err = s.store.Put(ctx, key, data, content); err != nil {
		return err
	}
	imageID, err := q.AddImage(ctx, db.AddImageParams{ProductID: id, ObjectKey: key, ContentType: content})
	if err != nil {
		s.clean(key)
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		s.clean(key)
		return err
	}
	writeJSON(w, 201, map[string]any{"id": imageID, "url": fmt.Sprintf("/api/images/%d", imageID)})
	return nil
}
func (s *Server) deleteImage(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)
	im, err := q.ImageByID(ctx, id)
	if err != nil {
		return err
	}
	p, err := q.LockProduct(ctx, im.ProductID)
	if err != nil {
		return err
	}
	if p.SellerID != userID(r) {
		return forbidden()
	}
	if err = q.DeleteImage(ctx, id); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	s.clean(im.ObjectKey)
	writeJSON(w, 200, map[string]bool{"deleted": true})
	return nil
}
func (s *Server) image(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	im, err := s.q.ImageByID(r.Context(), id)
	if err != nil {
		return err
	}
	obj, err := s.store.Get(r.Context(), im.ObjectKey)
	if err != nil {
		return err
	}
	defer obj.Close()
	w.Header().Set("Content-Type", im.ContentType)
	w.Header().Set("Cache-Control", "public, max-age=300")
	if _, err = io.Copy(w, obj); err != nil {
		s.log.Warn("image stream failed", "error", err)
	}
	return nil
}
