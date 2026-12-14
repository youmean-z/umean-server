package post

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/youmean/umean-server/internal/asset"
)

var (
	ErrBadRequest       = errors.New("bad request")
	ErrNotFound         = errors.New("not found")
	ErrCategoryRequired = errors.New("category required")
	ErrCategoryMismatch = errors.New("category mismatch")
	ErrAssetMissing     = errors.New("asset missing")
)

// Post is one published article without its body.
type Post struct {
	NoteID       int64    `json:"noteId"`
	BookID       int64    `json:"bookId"`
	CategoryID   int64    `json:"categoryId"`
	CategoryName string   `json:"categoryName"`
	Title        string   `json:"title"`
	Excerpt      string   `json:"excerpt"`
	Tags         []string `json:"tags"`
	PublishedAt  string   `json:"publishedAt"`
	UpdatedAt    string   `json:"updatedAt"`
}

// BookPost is the publish state of one note in a book. No title or body.
type BookPost struct {
	NoteID    int64  `json:"noteId"`
	UpdatedAt string `json:"updatedAt"`
}

// Sibling is another published article in the same book.
type Sibling struct {
	NoteID int64  `json:"noteId"`
	Title  string `json:"title"`
}

// Detail is a public article plus same-book order.
type Detail struct {
	Post
	Content   json.RawMessage `json:"content"`
	BookTitle string          `json:"bookTitle"`
	Siblings  []Sibling       `json:"siblings"`
}

// Published is the publish call result.
type Published struct {
	NoteID      int64  `json:"noteId"`
	BookID      int64  `json:"bookId"`
	CategoryID  int64  `json:"categoryId"`
	Title       string `json:"title"`
	PublishedAt string `json:"publishedAt"`
	UpdatedAt   string `json:"updatedAt"`
}

// Store snapshots notes into the public blog tables and data/public.
type Store struct {
	db        *sql.DB
	assets    *asset.Store
	publicDir string
}

func NewStore(db *sql.DB, assets *asset.Store, publicDir string) *Store {
	return &Store{db: db, assets: assets, publicDir: publicDir}
}

type noteHead struct {
	ID         int64
	Kind       string
	ParentID   sql.NullInt64
	Title      string
	Content    string
	Tags       string
	ChildOrder string
	DeletedAt  sql.NullString
}

// Publish copies a note snapshot. categoryID is required only for a book's first article.
func (s *Store) Publish(noteID, bookID int64, categoryID *int64, now time.Time) (Published, error) {
	if noteID < 1 || bookID < 1 {
		return Published{}, ErrBadRequest
	}
	note, err := loadNote(s.db, noteID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Published{}, ErrBadRequest
		}
		return Published{}, err
	}
	if note.DeletedAt.Valid || note.Kind != "note" || !note.ParentID.Valid || note.ParentID.Int64 != bookID {
		return Published{}, ErrBadRequest
	}
	book, err := loadNote(s.db, bookID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Published{}, ErrBadRequest
		}
		return Published{}, err
	}
	if book.DeletedAt.Valid || book.Kind != "book" {
		return Published{}, ErrBadRequest
	}

	content, copies, excerpt, err := rewriteContent(note.Content, s.assets)
	if err != nil {
		return Published{}, err
	}

	tx, err := s.db.Begin()
	if err != nil {
		return Published{}, err
	}
	defer func() { _ = tx.Rollback() }()

	for _, copy := range copies {
		var live int
		if err := tx.QueryRow(
			`SELECT COUNT(*) FROM assets WHERE storage_key = ? AND deleted_at IS NULL`,
			copy.key,
		).Scan(&live); err != nil {
			return Published{}, err
		}
		if live == 0 {
			return Published{}, ErrAssetMissing
		}
	}

	category, freshBook, err := resolveCategory(tx, bookID, categoryID)
	if err != nil {
		return Published{}, err
	}

	tags := decodeTags(note.Tags)
	tagsJSON, err := encodeTags(tags)
	if err != nil {
		return Published{}, err
	}

	stamp := now.UTC().Format(time.RFC3339)
	var publishedAt string
	var oldBook sql.NullInt64
	err = tx.QueryRow(`SELECT published_at, book_id FROM posts WHERE note_id = ?`, noteID).Scan(&publishedAt, &oldBook)
	if errors.Is(err, sql.ErrNoRows) {
		publishedAt = stamp
		_, err = tx.Exec(
			`INSERT INTO posts (note_id, book_id, title, content, excerpt, tags, status, published_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, 'published', ?, ?)`,
			noteID, bookID, note.Title, content, excerpt, tagsJSON, publishedAt, stamp,
		)
	} else if err != nil {
		return Published{}, err
	} else {
		_, err = tx.Exec(
			`UPDATE posts SET book_id = ?, title = ?, content = ?, excerpt = ?, tags = ?, status = 'published', updated_at = ?
			 WHERE note_id = ?`,
			bookID, note.Title, content, excerpt, tagsJSON, stamp, noteID,
		)
	}
	if err != nil {
		return Published{}, err
	}
	if err := replacePostTags(tx, noteID, tags); err != nil {
		return Published{}, err
	}

	if freshBook {
		_, err = tx.Exec(
			`INSERT INTO published_books (book_id, category_id, created_at, updated_at) VALUES (?, ?, ?, ?)`,
			bookID, category, stamp, stamp,
		)
	} else {
		_, err = tx.Exec(`UPDATE published_books SET updated_at = ? WHERE book_id = ?`, stamp, bookID)
	}
	if err != nil {
		return Published{}, err
	}

	if oldBook.Valid && oldBook.Int64 != bookID {
		if err := clearBookIfEmpty(tx, oldBook.Int64); err != nil {
			return Published{}, err
		}
	}

	previous, err := assetCreated(tx, noteID)
	if err != nil {
		return Published{}, err
	}
	if _, err := tx.Exec(`DELETE FROM published_assets WHERE note_id = ?`, noteID); err != nil {
		return Published{}, err
	}
	nextKeys := make(map[string]struct{}, len(copies))
	for _, copy := range copies {
		created := stamp
		if prev, ok := previous[copy.key]; ok {
			created = prev
		}
		if _, err := tx.Exec(
			`INSERT INTO published_assets (note_id, storage_key, mime, size, sha256, created_at)
			 VALUES (?, ?, ?, ?, ?, ?)`,
			noteID, copy.key, copy.mime, copy.size, copy.sum, created,
		); err != nil {
			return Published{}, err
		}
		nextKeys[copy.key] = struct{}{}
	}

	if err := s.writePublic(copies); err != nil {
		_ = tx.Rollback()
		s.dropUnreferenced(keysOf(copies))
		return Published{}, err
	}
	if err := tx.Commit(); err != nil {
		s.dropUnreferenced(keysOf(copies))
		return Published{}, err
	}

	removed := make([]string, 0)
	for key := range previous {
		if _, ok := nextKeys[key]; !ok {
			removed = append(removed, key)
		}
	}
	s.dropUnreferenced(removed)

	return Published{
		NoteID:      noteID,
		BookID:      bookID,
		CategoryID:  category,
		Title:       note.Title,
		PublishedAt: publishedAt,
		UpdatedAt:   stamp,
	}, nil
}

// Unpublish removes the snapshot. The book's category goes away with its last article.
func (s *Store) Unpublish(noteID int64) error {
	if noteID < 1 {
		return ErrBadRequest
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var bookID int64
	err = tx.QueryRow(`SELECT book_id FROM posts WHERE note_id = ?`, noteID).Scan(&bookID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	keys, err := assetKeys(tx, noteID)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM published_assets WHERE note_id = ?`, noteID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM post_tags WHERE note_id = ?`, noteID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM posts WHERE note_id = ?`, noteID); err != nil {
		return err
	}
	if err := clearBookIfEmpty(tx, bookID); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.dropUnreferenced(keys)
	return nil
}

// List returns published articles, newest first. categoryID 0 lists every category.
func (s *Store) List(categoryID int64) ([]Post, error) {
	query := postSelect + ` ORDER BY p.published_at DESC, p.note_id DESC`
	args := []any{}
	if categoryID > 0 {
		query = postSelect + ` WHERE b.category_id = ? ORDER BY p.published_at DESC, p.note_id DESC`
		args = append(args, categoryID)
	}
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Post{}
	for rows.Next() {
		var post Post
		var tags string
		if err := rows.Scan(
			&post.NoteID, &post.BookID, &post.CategoryID, &post.CategoryName,
			&post.Title, &post.Excerpt, &tags, &post.PublishedAt, &post.UpdatedAt,
		); err != nil {
			return nil, err
		}
		post.Tags = decodeTags(tags)
		list = append(list, post)
	}
	return list, rows.Err()
}

// ListBook returns published notes in one book, without titles or bodies.
func (s *Store) ListBook(bookID int64) ([]BookPost, error) {
	if bookID < 1 {
		return nil, ErrBadRequest
	}
	rows, err := s.db.Query(
		`SELECT note_id, updated_at FROM posts WHERE book_id = ? ORDER BY note_id`,
		bookID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []BookPost{}
	for rows.Next() {
		var post BookPost
		if err := rows.Scan(&post.NoteID, &post.UpdatedAt); err != nil {
			return nil, err
		}
		list = append(list, post)
	}
	return list, rows.Err()
}

// Get returns one published article and its siblings in the book's current order.
func (s *Store) Get(noteID int64) (Detail, error) {
	if noteID < 1 {
		return Detail{}, ErrBadRequest
	}
	var detail Detail
	var content, tags string
	err := s.db.QueryRow(postSelectDetail+` WHERE p.note_id = ?`, noteID).Scan(
		&detail.NoteID, &detail.BookID, &detail.CategoryID, &detail.CategoryName,
		&detail.Title, &detail.Excerpt, &tags, &detail.PublishedAt, &detail.UpdatedAt,
		&content,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Detail{}, ErrNotFound
	}
	if err != nil {
		return Detail{}, err
	}
	detail.Tags = decodeTags(tags)
	detail.Content = json.RawMessage(content)
	detail.Siblings = []Sibling{{NoteID: detail.NoteID, Title: detail.Title}}

	book, err := loadNote(s.db, detail.BookID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (book.DeletedAt.Valid || book.Kind != "book")) {
		return detail, nil
	}
	if err != nil {
		return Detail{}, err
	}
	detail.BookTitle = book.Title
	order := parseIDs(book.ChildOrder)
	if len(order) == 0 {
		return detail, nil
	}
	titles, err := titlesByBook(s.db, detail.BookID)
	if err != nil {
		return Detail{}, err
	}
	siblings := make([]Sibling, 0, len(order))
	seen := map[int64]struct{}{}
	for _, id := range order {
		title, ok := titles[id]
		if !ok {
			continue
		}
		siblings = append(siblings, Sibling{NoteID: id, Title: title})
		seen[id] = struct{}{}
	}
	if _, ok := seen[detail.NoteID]; !ok {
		siblings = append(siblings, Sibling{NoteID: detail.NoteID, Title: detail.Title})
	}
	if len(siblings) == 0 {
		siblings = []Sibling{{NoteID: detail.NoteID, Title: detail.Title}}
	}
	detail.Siblings = siblings
	return detail, nil
}

// MediaPath is the public file for a published asset key.
func (s *Store) MediaPath(key string) (string, error) {
	path, err := s.publicPath(key)
	if err != nil {
		return "", ErrNotFound
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return "", ErrNotFound
	}
	return path, nil
}

const postSelect = `
	SELECT p.note_id, p.book_id, b.category_id, c.name, p.title, COALESCE(p.excerpt, ''), COALESCE(p.tags, '[]'), p.published_at, p.updated_at
	FROM posts p
	JOIN published_books b ON b.book_id = p.book_id
	JOIN categories c ON c.id = b.category_id`

const postSelectDetail = `
	SELECT p.note_id, p.book_id, b.category_id, c.name, p.title, COALESCE(p.excerpt, ''), COALESCE(p.tags, '[]'), p.published_at, p.updated_at, p.content
	FROM posts p
	JOIN published_books b ON b.book_id = p.book_id
	JOIN categories c ON c.id = b.category_id`

func resolveCategory(tx *sql.Tx, bookID int64, categoryID *int64) (int64, bool, error) {
	var existing int64
	err := tx.QueryRow(`SELECT category_id FROM published_books WHERE book_id = ?`, bookID).Scan(&existing)
	if errors.Is(err, sql.ErrNoRows) {
		if categoryID == nil || *categoryID < 1 {
			return 0, false, ErrCategoryRequired
		}
		var name string
		err = tx.QueryRow(`SELECT name FROM categories WHERE id = ?`, *categoryID).Scan(&name)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, false, ErrBadRequest
		}
		if err != nil {
			return 0, false, err
		}
		return *categoryID, true, nil
	}
	if err != nil {
		return 0, false, err
	}
	if categoryID != nil && *categoryID != existing {
		return 0, false, ErrCategoryMismatch
	}
	return existing, false, nil
}

func clearBookIfEmpty(tx *sql.Tx, bookID int64) error {
	var n int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM posts WHERE book_id = ?`, bookID).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	_, err := tx.Exec(`DELETE FROM published_books WHERE book_id = ?`, bookID)
	return err
}

func assetCreated(tx *sql.Tx, noteID int64) (map[string]string, error) {
	rows, err := tx.Query(`SELECT storage_key, created_at FROM published_assets WHERE note_id = ?`, noteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var key, created string
		if err := rows.Scan(&key, &created); err != nil {
			return nil, err
		}
		out[key] = created
	}
	return out, rows.Err()
}

func assetKeys(tx *sql.Tx, noteID int64) ([]string, error) {
	created, err := assetCreated(tx, noteID)
	if err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(created))
	for key := range created {
		keys = append(keys, key)
	}
	return keys, nil
}

func titlesByBook(db *sql.DB, bookID int64) (map[int64]string, error) {
	rows, err := db.Query(`SELECT note_id, title FROM posts WHERE book_id = ?`, bookID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var id int64
		var title string
		if err := rows.Scan(&id, &title); err != nil {
			return nil, err
		}
		out[id] = title
	}
	return out, rows.Err()
}

func loadNote(db *sql.DB, id int64) (noteHead, error) {
	var note noteHead
	err := db.QueryRow(
		`SELECT id, kind, parent_id, title, content, tags, child_order, deleted_at FROM notes WHERE id = ?`,
		id,
	).Scan(&note.ID, &note.Kind, &note.ParentID, &note.Title, &note.Content, &note.Tags, &note.ChildOrder, &note.DeletedAt)
	return note, err
}

func replacePostTags(tx *sql.Tx, noteID int64, tags []string) error {
	if _, err := tx.Exec(`DELETE FROM post_tags WHERE note_id = ?`, noteID); err != nil {
		return err
	}
	for _, tag := range tags {
		if _, err := tx.Exec(`INSERT INTO post_tags (note_id, tag) VALUES (?, ?)`, noteID, tag); err != nil {
			return err
		}
	}
	return nil
}

func parseIDs(raw string) []int64 {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var ids []int64
	if err := json.Unmarshal([]byte(raw), &ids); err != nil {
		return nil
	}
	return ids
}

func (s *Store) writePublic(copies []copiedAsset) error {
	for _, copy := range copies {
		path, err := s.publicPath(copy.key)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, copy.body, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) dropUnreferenced(keys []string) {
	for _, key := range keys {
		var n int
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM published_assets WHERE storage_key = ?`, key).Scan(&n); err != nil || n > 0 {
			continue
		}
		path, err := s.publicPath(key)
		if err != nil {
			continue
		}
		_ = os.Remove(path)
	}
}

func (s *Store) publicPath(key string) (string, error) {
	if !asset.ValidKey(key) {
		return "", ErrNotFound
	}
	root, err := filepath.Abs(s.publicDir)
	if err != nil {
		return "", err
	}
	full := filepath.Join(root, filepath.FromSlash(key))
	abs, err := filepath.Abs(full)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil || strings.HasPrefix(rel, "..") {
		return "", ErrNotFound
	}
	return abs, nil
}

func keysOf(copies []copiedAsset) []string {
	keys := make([]string, len(copies))
	for i, copy := range copies {
		keys[i] = copy.key
	}
	return keys
}
