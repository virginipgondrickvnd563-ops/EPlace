-- name: CreateUser :one
INSERT INTO users(email, password_hash) VALUES ($1, $2) RETURNING id, email, password_hash, created_at;
-- name: UserByEmail :one
SELECT * FROM users WHERE email = $1;
-- name: UserByID :one
SELECT * FROM users WHERE id = $1;
-- name: Points :one
SELECT coalesce(sum(points), 0)::bigint FROM purchases WHERE buyer_id = $1;
-- name: Categories :many
SELECT * FROM categories ORDER BY id;
-- name: CategoryExists :one
SELECT EXISTS(SELECT 1 FROM categories WHERE id = $1);
-- name: CreateProduct :one
INSERT INTO products(seller_id, category_id, title, description, price) VALUES ($1,$2,$3,$4,$5) RETURNING id;
-- name: ProductByID :one
SELECT p.id, p.seller_id, p.category_id, p.title, p.description, p.price, p.created_at,
 c.name AS category, u.email AS seller,
 EXISTS(SELECT 1 FROM purchases b WHERE b.product_id=p.id) AS sold
FROM products p JOIN categories c ON c.id=p.category_id JOIN users u ON u.id=p.seller_id
WHERE p.id=$1 AND p.deleted_at IS NULL;
-- name: ListProducts :many
SELECT p.id, p.seller_id, p.category_id, p.title, p.description, p.price, p.created_at,
 c.name AS category, u.email AS seller,
 EXISTS(SELECT 1 FROM purchases b WHERE b.product_id=p.id) AS sold
FROM products p JOIN categories c ON c.id=p.category_id JOIN users u ON u.id=p.seller_id
WHERE p.deleted_at IS NULL
 AND ($1::text = '' OR p.title ILIKE '%' || $1 || '%' ESCAPE '!')
 AND ($2::bigint = 0 OR p.category_id=$2)
 AND ($3::bigint = 0 OR p.price >= $3)
 AND ($4::bigint = 0 OR p.price <= $4)
 AND ($5::bigint = 0 OR p.seller_id=$5)
ORDER BY p.created_at DESC, p.id DESC LIMIT $6 OFFSET $7;
-- name: CountProducts :one
SELECT count(*) FROM products p WHERE p.deleted_at IS NULL
 AND ($1::text = '' OR p.title ILIKE '%' || $1 || '%' ESCAPE '!')
 AND ($2::bigint = 0 OR p.category_id=$2)
 AND ($3::bigint = 0 OR p.price >= $3)
 AND ($4::bigint = 0 OR p.price <= $4)
 AND ($5::bigint = 0 OR p.seller_id=$5);
-- name: UpdateProduct :execrows
UPDATE products SET category_id=$3,title=$4,description=$5,price=$6
WHERE id=$1 AND seller_id=$2 AND deleted_at IS NULL;
-- name: DeleteProduct :execrows
UPDATE products SET deleted_at=now() WHERE id=$1 AND seller_id=$2 AND deleted_at IS NULL;
-- name: AddImage :one
INSERT INTO images(product_id,object_key,content_type) VALUES($1,$2,$3) RETURNING id;
-- name: ProductImages :many
SELECT * FROM images WHERE product_id=$1 ORDER BY id;
-- name: ImageByID :one
SELECT * FROM images WHERE id=$1;
-- name: DeleteImage :exec
DELETE FROM images WHERE id=$1;
-- name: ClearImages :exec
DELETE FROM images WHERE product_id=$1;
-- name: WeeklyTop :one
SELECT c.id, c.name FROM categories c
LEFT JOIN products p ON p.category_id=c.id
LEFT JOIN purchases b ON b.product_id=p.id AND b.created_at >= date_trunc('week', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC'
GROUP BY c.id,c.name ORDER BY count(b.id) DESC, count(p.id) FILTER (WHERE p.deleted_at IS NULL) DESC, c.id LIMIT 1;
-- name: LockProduct :one
SELECT * FROM products WHERE id=$1 AND deleted_at IS NULL FOR UPDATE;
-- name: IsSold :one
SELECT EXISTS(SELECT 1 FROM purchases WHERE product_id=$1);
-- name: CreatePurchase :one
INSERT INTO purchases(product_id,buyer_id,points) VALUES($1,$2,$3) RETURNING id;
-- name: PurchaseHistory :many
SELECT b.id,b.product_id,p.title,b.points,b.created_at FROM purchases b
JOIN products p ON p.id=b.product_id WHERE b.buyer_id=$1 ORDER BY b.created_at DESC;
