package blog

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	MetaTitle       = "blog_title"
	MetaDescription = "blog_description"
	MetaSiteURL     = "blog_site_url"
	MetaLang        = "blog_lang"
	MetaLogo        = "blog_logo"
	MetaFavicon     = "blog_favicon"

	DefaultLang = "zh-CN"

	maxTitleRunes       = 80
	maxDescriptionRunes = 300
	maxNameRunes        = 40
	maxBrandBytes       = 2 << 20
)

var (
	ErrBadRequest = errors.New("bad request")
	ErrNotFound   = errors.New("not found")
	ErrInUse      = errors.New("in use")

	langPattern = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8}){0,2}$`)
)

// Settings is the editable site copy. Empty logo/favicon filenames mean unset.
type Settings struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	SiteURL     string `json:"siteUrl"`
	Lang        string `json:"lang"`
	LogoFile    string `json:"-"`
	FaviconFile string `json:"-"`
}

// Category is one menu item. There is no parent.
type Category struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	SortOrder int    `json:"sortOrder"`
}

// PublicCategory is a menu item in display order.
type PublicCategory struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// PublicSite is what the blog frontend reads.
type PublicSite struct {
	Title       string           `json:"title"`
	Description string           `json:"description"`
	SiteURL     string           `json:"siteUrl"`
	Lang        string           `json:"lang"`
	LogoURL     string           `json:"logoUrl"`
	FaviconURL  string           `json:"faviconUrl"`
	Categories  []PublicCategory `json:"categories"`
}

// Store keeps blog settings in meta and brand files on disk.
type Store struct {
	db  *sql.DB
	dir string
}

func NewStore(db *sql.DB, dir string) *Store {
	return &Store{db: db, dir: dir}
}

func (s *Store) Settings() (Settings, error) {
	title, err := s.get(MetaTitle)
	if err != nil {
		return Settings{}, err
	}
	description, err := s.get(MetaDescription)
	if err != nil {
		return Settings{}, err
	}
	siteURL, err := s.get(MetaSiteURL)
	if err != nil {
		return Settings{}, err
	}
	lang, err := s.get(MetaLang)
	if err != nil {
		return Settings{}, err
	}
	logo, err := s.get(MetaLogo)
	if err != nil {
		return Settings{}, err
	}
	favicon, err := s.get(MetaFavicon)
	if err != nil {
		return Settings{}, err
	}
	if lang == "" {
		lang = DefaultLang
	}
	return Settings{
		Title:       title,
		Description: description,
		SiteURL:     siteURL,
		Lang:        lang,
		LogoFile:    logo,
		FaviconFile: favicon,
	}, nil
}

func (s *Store) Public() (PublicSite, error) {
	settings, err := s.Settings()
	if err != nil {
		return PublicSite{}, err
	}
	categories, err := s.List()
	if err != nil {
		return PublicSite{}, err
	}
	public := make([]PublicCategory, 0, len(categories))
	for _, category := range categories {
		public = append(public, PublicCategory{ID: category.ID, Name: category.Name})
	}
	site := PublicSite{
		Title:       settings.Title,
		Description: settings.Description,
		SiteURL:     settings.SiteURL,
		Lang:        settings.Lang,
		Categories:  public,
	}
	if settings.LogoFile != "" {
		site.LogoURL = "/api/blog/logo"
	}
	if settings.FaviconFile != "" {
		site.FaviconURL = "/api/blog/favicon"
	}
	return site, nil
}

func (s *Store) SaveText(title, description, siteURL, lang string) (Settings, error) {
	title = strings.TrimSpace(title)
	description = strings.TrimSpace(description)
	siteURL = strings.TrimSpace(siteURL)
	lang = strings.TrimSpace(lang)
	if utf8.RuneCountInString(title) > maxTitleRunes {
		return Settings{}, ErrBadRequest
	}
	if utf8.RuneCountInString(description) > maxDescriptionRunes {
		return Settings{}, ErrBadRequest
	}
	normalized, err := normalizeSiteURL(siteURL)
	if err != nil {
		return Settings{}, err
	}
	if lang == "" {
		lang = DefaultLang
	}
	if !langPattern.MatchString(lang) {
		return Settings{}, ErrBadRequest
	}
	if err := s.put(MetaTitle, title); err != nil {
		return Settings{}, err
	}
	if err := s.put(MetaDescription, description); err != nil {
		return Settings{}, err
	}
	if err := s.put(MetaSiteURL, normalized); err != nil {
		return Settings{}, err
	}
	if err := s.put(MetaLang, lang); err != nil {
		return Settings{}, err
	}
	return s.Settings()
}

func (s *Store) List() ([]Category, error) {
	rows, err := s.db.Query(
		`SELECT id, name, sort_order FROM categories ORDER BY sort_order, id`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []Category{}
	for rows.Next() {
		var category Category
		if err := rows.Scan(&category.ID, &category.Name, &category.SortOrder); err != nil {
			return nil, err
		}
		list = append(list, category)
	}
	return list, rows.Err()
}

func (s *Store) Create(name string, now time.Time) (Category, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > maxNameRunes {
		return Category{}, ErrBadRequest
	}
	stamp := now.UTC().Format(time.RFC3339)
	tx, err := s.db.Begin()
	if err != nil {
		return Category{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var next int
	if err := tx.QueryRow(`SELECT COALESCE(MAX(sort_order), -1) + 1 FROM categories`).Scan(&next); err != nil {
		return Category{}, err
	}
	res, err := tx.Exec(
		`INSERT INTO categories (name, sort_order, created_at, updated_at) VALUES (?, ?, ?, ?)`,
		name, next, stamp, stamp,
	)
	if err != nil {
		return Category{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Category{}, err
	}
	if err := tx.Commit(); err != nil {
		return Category{}, err
	}
	return Category{ID: id, Name: name, SortOrder: next}, nil
}

func (s *Store) Rename(id int64, name string, now time.Time) (Category, error) {
	name = strings.TrimSpace(name)
	if id < 1 || name == "" || utf8.RuneCountInString(name) > maxNameRunes {
		return Category{}, ErrBadRequest
	}
	stamp := now.UTC().Format(time.RFC3339)
	res, err := s.db.Exec(
		`UPDATE categories SET name = ?, updated_at = ? WHERE id = ?`,
		name, stamp, id,
	)
	if err != nil {
		return Category{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return Category{}, err
	}
	if n == 0 {
		return Category{}, ErrNotFound
	}
	var category Category
	err = s.db.QueryRow(
		`SELECT id, name, sort_order FROM categories WHERE id = ?`, id,
	).Scan(&category.ID, &category.Name, &category.SortOrder)
	return category, err
}

func (s *Store) Delete(id int64) error {
	if id < 1 {
		return ErrBadRequest
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var used int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM published_books WHERE category_id = ?`, id).Scan(&used); err != nil {
		return err
	}
	if used > 0 {
		return ErrInUse
	}
	res, err := tx.Exec(`DELETE FROM categories WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

// Reorder rewrites sort_order from 0 for the exact set of existing ids.
func (s *Store) Reorder(ids []int64, now time.Time) ([]Category, error) {
	current, err := s.List()
	if err != nil {
		return nil, err
	}
	if len(ids) != len(current) {
		return nil, ErrBadRequest
	}
	seen := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if id < 1 {
			return nil, ErrBadRequest
		}
		if _, ok := seen[id]; ok {
			return nil, ErrBadRequest
		}
		seen[id] = struct{}{}
	}
	for _, category := range current {
		if _, ok := seen[category.ID]; !ok {
			return nil, ErrBadRequest
		}
	}

	stamp := now.UTC().Format(time.RFC3339)
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	for i, id := range ids {
		if _, err := tx.Exec(
			`UPDATE categories SET sort_order = ?, updated_at = ? WHERE id = ?`,
			i, stamp, id,
		); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.List()
}

func (s *Store) SaveBrand(kind string, body []byte) (string, error) {
	if kind != "logo" && kind != "favicon" {
		return "", ErrBadRequest
	}
	if len(body) == 0 || len(body) > maxBrandBytes {
		return "", ErrBadRequest
	}
	ext, mime, ok := sniffImage(body)
	if !ok {
		return "", ErrBadRequest
	}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return "", err
	}
	if err := s.removeBrandFiles(kind); err != nil {
		return "", err
	}
	name := kind + ext
	path := filepath.Join(s.dir, name)
	if err := os.WriteFile(path, body, 0o644); err != nil {
		return "", err
	}
	key := MetaLogo
	if kind == "favicon" {
		key = MetaFavicon
	}
	if err := s.put(key, name); err != nil {
		return "", err
	}
	return mime, nil
}

func (s *Store) ClearBrand(kind string) error {
	key := MetaLogo
	if kind == "favicon" {
		key = MetaFavicon
	} else if kind != "logo" {
		return ErrBadRequest
	}
	if err := s.removeBrandFiles(kind); err != nil {
		return err
	}
	return s.put(key, "")
}

// OpenBrand returns the stored file and its content type.
func (s *Store) OpenBrand(kind string) ([]byte, string, error) {
	settings, err := s.Settings()
	if err != nil {
		return nil, "", err
	}
	name := settings.LogoFile
	if kind == "favicon" {
		name = settings.FaviconFile
	} else if kind != "logo" {
		return nil, "", ErrBadRequest
	}
	if name == "" {
		return nil, "", ErrNotFound
	}
	body, err := os.ReadFile(filepath.Join(s.dir, filepath.Base(name)))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, "", ErrNotFound
		}
		return nil, "", err
	}
	ext := strings.ToLower(filepath.Ext(name))
	return body, mimeForExt(ext), nil
}

func (s *Store) removeBrandFiles(kind string) error {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	prefix := kind + "."
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), prefix) {
			continue
		}
		if err := os.Remove(filepath.Join(s.dir, entry.Name())); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func (s *Store) get(key string) (string, error) {
	var value string
	err := s.db.QueryRow(`SELECT value FROM meta WHERE key = ?`, key).Scan(&value)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return value, err
}

func (s *Store) put(key, value string) error {
	_, err := s.db.Exec(
		`INSERT INTO meta (key, value) VALUES (?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		key, value,
	)
	return err
}

func normalizeSiteURL(raw string) (string, error) {
	if raw == "" {
		return "", nil
	}
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", ErrBadRequest
	}
	parsed.Fragment = ""
	parsed.RawQuery = ""
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	return parsed.String(), nil
}

func sniffImage(body []byte) (ext, mime string, ok bool) {
	if len(body) >= 4 && body[0] == 0 && body[1] == 0 && body[2] == 1 && body[3] == 0 {
		return ".ico", "image/x-icon", true
	}
	switch http.DetectContentType(body) {
	case "image/png":
		return ".png", "image/png", true
	case "image/jpeg":
		return ".jpg", "image/jpeg", true
	case "image/gif":
		return ".gif", "image/gif", true
	case "image/webp":
		return ".webp", "image/webp", true
	default:
		return "", "", false
	}
}

func mimeForExt(ext string) string {
	switch ext {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".ico":
		return "image/x-icon"
	default:
		return "application/octet-stream"
	}
}

// ReadAllLimit reads up to limit bytes and reports whether the source was longer.
func ReadAllLimit(r io.Reader, limit int) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(r, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if len(body) > limit {
		return nil, fmt.Errorf("%w", ErrBadRequest)
	}
	return body, nil
}
