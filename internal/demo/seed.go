package demo

import (
	"context"
	"embed"
	"fmt"

	"eplace/internal/database/db"
	"eplace/internal/storage"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

//go:embed assets/*.svg
var assets embed.FS

type item struct {
	file, title, description string
	price, category          int64
}

var items = []item{
	{"lamp", "Настольная лампа Luna", "Мягкий свет и аккуратный силуэт для уютного рабочего места.", 3490, 1},
	{"headphones", "Наушники Cloud Sound", "Беспроводные наушники с мягкими амбушюрами и чистым звуком.", 5890, 2},
	{"vase", "Керамическая ваза Mellow", "Матовая керамика тёплого оттенка. Подходит для сухоцветов.", 2190, 1},
	{"keyboard", "Клавиатура Pastel Keys", "Компактная клавиатура с приятными пастельными клавишами.", 4290, 2},
	{"chair", "Кресло Soft Chair", "Уютное кресло с тканевой обивкой для отдыха и чтения.", 12900, 1},
	{"speaker", "Колонка Pebble", "Портативная Bluetooth-колонка с насыщенным звучанием.", 3790, 2},
	{"bag", "Сумка Everyday", "Лёгкая повседневная сумка с удобной ручкой.", 2990, 3},
	{"notebook", "Блокнот Linen", "Недатированный блокнот в тканевой обложке на 160 страниц.", 890, 4},
	{"watch", "Часы Aura", "Наручные часы с минималистичным циферблатом и мягким ремешком.", 4990, 3},
	{"plant", "Растение в кашпо", "Декоративное растение в керамическом кашпо для интерьера.", 1590, 1},
	{"mouse", "Мышь Pebble Mouse", "Тихая беспроводная мышь для ноутбука и рабочего стола.", 1890, 2},
	{"cup", "Кружка Morning", "Керамическая кружка с гладкой глазурью, объём 350 мл.", 790, 1},
}

func Seed(ctx context.Context, pool *pgxpool.Pool, store storage.Store) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(73482912)"); err != nil {
		return err
	}
	q := db.New(tx)
	if _, err = q.UserByEmail(ctx, "demo@eplace.test"); err == nil {
		return nil
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("EplaceDemo2026!"), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	u, err := q.CreateUser(ctx, db.CreateUserParams{Email: "demo@eplace.test", PasswordHash: string(hash)})
	if err != nil {
		return err
	}
	var uploaded []string
	success := false
	defer func() {
		if !success {
			for _, key := range uploaded {
				_ = store.Delete(context.Background(), key)
			}
		}
	}()
	for i := len(items) - 1; i >= 0; i-- {
		it := items[i]
		id, err := q.CreateProduct(ctx, db.CreateProductParams{SellerID: u.ID, CategoryID: it.category, Title: it.title, Description: it.description, Price: it.price})
		if err != nil {
			return err
		}
		data, err := assets.ReadFile("assets/" + it.file + ".svg")
		if err != nil {
			return err
		}
		key := fmt.Sprintf("demo/%d-%s.svg", id, it.file)
		if err = store.Put(ctx, key, data, "image/svg+xml"); err != nil {
			return err
		}
		uploaded = append(uploaded, key)
		if _, err = q.AddImage(ctx, db.AddImageParams{ProductID: id, ObjectKey: key, ContentType: "image/svg+xml"}); err != nil {
			return err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	success = true
	return nil
}
