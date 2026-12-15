package post

import (
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/youmean-z/umean-server/internal/asset"
)

const (
	DefaultPageSize = 20
	MaxPageSize     = 50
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
	Cover        string   `json:"cover"`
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

// ListPage is one page of the public article index.
type ListPage struct {
	Posts    []Post
	Page     int
	PageSize int
	Total    int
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

	content, copies, excerpt, cover, err := rewriteContent(note.Content, s.assets)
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
			`INSERT INTO posts (note_id, book_id, title, content, excerpt, tags, cover, status, published_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, 'published', ?, ?)`,
			noteID, bookID, note.Title, content, excerpt, tagsJSON, cover, publishedAt, stamp,
		)
	} else if err != nil {
		return Published{}, err
	} else {
		_, err = tx.Exec(
			`UPDATE posts SET book_id = ?, title = ?, content = ?, excerpt = ?, tags = ?, cover = ?, status = 'published', updated_at = ?
			 WHERE note_id = ?`,
			bookID, note.Title, content, excerpt, tagsJSON, cover, stamp, noteID,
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
			`INSERT INTO published_books (book_id, category_id, title, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
			bookID, category, book.Title, stamp, stamp,
		)
	} else {
		_, err = tx.Exec(
			`UPDATE published_books SET title = ?, updated_at = ? WHERE book_id = ?`,
			book.Title, stamp, bookID,
		)
	}
	if err != nil {
		return Published{}, err
	}
	if err := rewriteArticleOrder(tx, bookID); err != nil {
		return Published{}, err
	}
	if oldBook.Valid && oldBook.Int64 != bookID {
		if err := rewriteArticleOrder(tx, oldBook.Int64); err != nil {
			return Published{}, err
		}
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
	if err := rewriteArticleOrder(tx, bookID); err != nil {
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

// List returns one page of published articles, most recently updated first.
// categoryID 0 lists every category. query and tag are optional filters and apply to the total.
// A page past the end has an empty Posts slice.
func (s *Store) List(categoryID int64, page, pageSize int, query, tag string) (ListPage, error) {
	if page < 1 || pageSize < 1 || pageSize > MaxPageSize {
		return ListPage{}, ErrBadRequest
	}
	where, args := listWhere(categoryID, query, tag)
	var total int
	if err := s.db.QueryRow(`SELECT COUNT(*) `+postFrom+where, args...).Scan(&total); err != nil {
		return ListPage{}, err
	}
	out := ListPage{Posts: []Post{}, Page: page, PageSize: pageSize, Total: total}
	if page-1 > math.MaxInt/pageSize {
		return out, nil
	}
	offset := (page - 1) * pageSize
	if offset >= total {
		return out, nil
	}
	listQuery := postSelect + where + ` ORDER BY p.updated_at DESC, p.note_id DESC LIMIT ? OFFSET ?`
	rows, err := s.db.Query(listQuery, append(append([]any{}, args...), pageSize, offset)...)
	if err != nil {
		return ListPage{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var post Post
		var tags string
		if err := rows.Scan(
			&post.NoteID, &post.BookID, &post.CategoryID, &post.CategoryName,
			&post.Title, &post.Excerpt, &tags, &post.PublishedAt, &post.UpdatedAt, &post.Cover,
		); err != nil {
			return ListPage{}, err
		}
		post.Tags = decodeTags(tags)
		out.Posts = append(out.Posts, post)
	}
	return out, rows.Err()
}

// HotTags returns the most used tags, up to limit. categoryID 0 counts every category.
func (s *Store) HotTags(categoryID int64, limit int) ([]string, error) {
	if limit < 1 {
		return nil, ErrBadRequest
	}
	query := `
		SELECT t.tag
		FROM post_tags t
		JOIN posts p ON p.note_id = t.note_id
		JOIN published_books b ON b.book_id = p.book_id`
	args := []any{}
	if categoryID > 0 {
		query += ` WHERE b.category_id = ?`
		args = append(args, categoryID)
	}
	query += ` GROUP BY t.tag ORDER BY COUNT(*) DESC, t.tag ASC LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tags := []string{}
	for rows.Next() {
		var tag string
		if err := rows.Scan(&tag); err != nil {
			return nil, err
		}
		tags = append(tags, tag)
	}
	return tags, rows.Err()
}

func listWhere(categoryID int64, query, tag string) (string, []any) {
	conds := []string{}
	args := []any{}
	if categoryID > 0 {
		conds = append(conds, `b.category_id = ?`)
		args = append(args, categoryID)
	}
	if tag != "" {
		conds = append(conds, `EXISTS (SELECT 1 FROM post_tags t WHERE t.note_id = p.note_id AND t.tag = ?)`)
		args = append(args, tag)
	}
	if query != "" {
		pattern := "%" + escapeLike(query) + "%"
		conds = append(conds, `(p.title LIKE ? ESCAPE '\' OR COALESCE(p.excerpt, '') LIKE ? ESCAPE '\')`)
		args = append(args, pattern, pattern)
	}
	if len(conds) == 0 {
		return "", args
	}
	return ` WHERE ` + strings.Join(conds, ` AND `), args
}

func escapeLike(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if r == '\\' || r == '%' || r == '_' {
			b.WriteRune('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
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

// Get returns one published article. Siblings and the book title come from published_books.
func (s *Store) Get(noteID int64) (Detail, error) {
	if noteID < 1 {
		return Detail{}, ErrBadRequest
	}
	var detail Detail
	var content, tags string
	err := s.db.QueryRow(postSelectDetail+` WHERE p.note_id = ?`, noteID).Scan(
		&detail.NoteID, &detail.BookID, &detail.CategoryID, &detail.CategoryName,
		&detail.Title, &detail.Excerpt, &tags, &detail.PublishedAt, &detail.UpdatedAt, &detail.Cover,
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

	var raw string
	err = s.db.QueryRow(
		`SELECT COALESCE(title, ''), article_order FROM published_books WHERE book_id = ?`,
		detail.BookID,
	).Scan(&detail.BookTitle, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return detail, nil
	}
	if err != nil {
		return Detail{}, err
	}
	titles, err := titlesByBook(s.db, detail.BookID)
	if err != nil {
		return Detail{}, err
	}
	detail.Siblings = siblingsFromOrder(parseIDs(raw), titles, detail.NoteID, detail.Title)
	return detail, nil
}

// SyncBookOrder rewrites one published book's article order from its live child_order.
// A missing, deleted, or unpublished book leaves the stored order untouched.
func (s *Store) SyncBookOrder(bookID int64) error {
	if bookID < 1 {
		return nil
	}
	note, err := loadNote(s.db, bookID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (note.DeletedAt.Valid || note.Kind != "book")) {
		return nil
	}
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := rewriteArticleOrder(tx, bookID); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE published_books SET title = ? WHERE book_id = ?`, note.Title, bookID); err != nil {
		return err
	}
	return tx.Commit()
}

// BackfillArticleOrder fills empty article_order values from the live book note.
// A book that is already gone keeps an empty order.
func (s *Store) BackfillArticleOrder() error {
	if err := s.backfillBookTitles(); err != nil {
		return err
	}
	rows, err := s.db.Query(`SELECT book_id FROM published_books WHERE article_order IS NULL OR article_order = '' OR article_order = '[]'`)
	if err != nil {
		return err
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		note, err := loadNote(s.db, id)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && (note.DeletedAt.Valid || note.Kind != "book")) {
			continue
		}
		if err != nil {
			return err
		}
		if err := s.SyncBookOrder(id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) backfillBookTitles() error {
	rows, err := s.db.Query(`SELECT book_id FROM published_books WHERE title = ''`)
	if err != nil {
		return err
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		note, err := loadNote(s.db, id)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && (note.DeletedAt.Valid || note.Kind != "book")) {
			continue
		}
		if err != nil {
			return err
		}
		if _, err := s.db.Exec(`UPDATE published_books SET title = ? WHERE book_id = ? AND title = ''`, note.Title, id); err != nil {
			return err
		}
	}
	return nil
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

const postFrom = `
	FROM posts p
	JOIN published_books b ON b.book_id = p.book_id
	JOIN categories c ON c.id = b.category_id`

const postSelect = `
	SELECT p.note_id, p.book_id, b.category_id, c.name, p.title, COALESCE(p.excerpt, ''), COALESCE(p.tags, '[]'), p.published_at, p.updated_at, COALESCE(p.cover, '')
` + postFrom

const postSelectDetail = `
	SELECT p.note_id, p.book_id, b.category_id, c.name, p.title, COALESCE(p.excerpt, ''), COALESCE(p.tags, '[]'), p.published_at, p.updated_at, COALESCE(p.cover, ''), p.content
` + postFrom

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

type rowQuery interface {
	QueryRow(query string, args ...any) *sql.Row
}

func loadNote(db rowQuery, id int64) (noteHead, error) {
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

func rewriteArticleOrder(tx *sql.Tx, bookID int64) error {
	var current string
	err := tx.QueryRow(`SELECT article_order FROM published_books WHERE book_id = ?`, bookID).Scan(&current)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	published, err := publishedNoteIDs(tx, bookID)
	if err != nil {
		return err
	}
	child := parseIDs(current)
	note, err := loadNote(tx, bookID)
	if err == nil && !note.DeletedAt.Valid && note.Kind == "book" {
		child = parseIDs(note.ChildOrder)
	} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	raw, err := encodeIDs(buildArticleOrder(child, published))
	if err != nil {
		return err
	}
	_, err = tx.Exec(`UPDATE published_books SET article_order = ? WHERE book_id = ?`, raw, bookID)
	return err
}

func publishedNoteIDs(tx *sql.Tx, bookID int64) ([]int64, error) {
	rows, err := tx.Query(`SELECT note_id FROM posts WHERE book_id = ? ORDER BY note_id`, bookID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func buildArticleOrder(child, published []int64) []int64 {
	live := make(map[int64]struct{}, len(published))
	for _, id := range published {
		if id > 0 {
			live[id] = struct{}{}
		}
	}
	seen := make(map[int64]struct{}, len(live))
	out := make([]int64, 0, len(live))
	for _, id := range child {
		if _, ok := live[id]; !ok {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	for _, id := range published {
		if _, ok := seen[id]; ok {
			continue
		}
		if _, ok := live[id]; !ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func siblingsFromOrder(order []int64, titles map[int64]string, noteID int64, title string) []Sibling {
	siblings := make([]Sibling, 0, len(order)+1)
	seen := map[int64]struct{}{}
	for _, id := range order {
		itemTitle, ok := titles[id]
		if !ok {
			continue
		}
		siblings = append(siblings, Sibling{NoteID: id, Title: itemTitle})
		seen[id] = struct{}{}
	}
	if _, ok := seen[noteID]; !ok {
		siblings = append(siblings, Sibling{NoteID: noteID, Title: title})
	}
	if len(siblings) == 0 {
		return []Sibling{{NoteID: noteID, Title: title}}
	}
	return siblings
}

func encodeIDs(ids []int64) (string, error) {
	if ids == nil {
		ids = []int64{}
	}
	raw, err := json.Marshal(ids)
	if err != nil {
		return "", err
	}
	return string(raw), nil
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
