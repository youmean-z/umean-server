package sync

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

const LibraryNoteID int64 = 1

// Note is the wire snapshot shared with umean-note.
type Note struct {
	ID         int64           `json:"id"`
	Kind       string          `json:"kind"`
	ParentID   *int64          `json:"parentId"`
	Title      string          `json:"title"`
	Content    json.RawMessage `json:"content"`
	Tags       []string        `json:"tags"`
	CitedIn    []int64         `json:"citedIn"`
	ChildOrder []int64         `json:"childOrder"`
	CreatedAt  string          `json:"createdAt"`
	UpdatedAt  string          `json:"updatedAt"`
	Version    int64           `json:"version"`
	DeletedAt  *string         `json:"deletedAt"`
}

// PushItem is one note in a push batch.
type PushItem struct {
	ID          int64  `json:"id"`
	BaseVersion *int64 `json:"baseVersion"`
	Version     int64  `json:"version"`
	Note        Note   `json:"note"`
}

// PushResult is the per-note outcome. Note is the server row after the call.
// Previous is set when a tombstone replaced a live row, so the client can keep that text.
type PushResult struct {
	ID       int64  `json:"id"`
	Status   string `json:"status"`
	Version  int64  `json:"version"`
	Note     *Note  `json:"note,omitempty"`
	Previous *Note  `json:"previous,omitempty"`
}

// Change is one incremental pull row.
type Change struct {
	Seq       int64  `json:"seq"`
	NoteID    int64  `json:"noteId"`
	Version   int64  `json:"version"`
	ChangedAt string `json:"changedAt"`
	Note      Note   `json:"note"`
}

// Service pushes and pulls note snapshots.
type Service struct {
	db *sql.DB
}

func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

// Push applies a batch. Each note commits on its own so a later failure
// does not roll back notes the client can already mark clean.
func (s *Service) Push(items []PushItem, now time.Time) ([]PushResult, error) {
	out := make([]PushResult, 0, len(items))
	for _, item := range items {
		result, err := s.pushOne(item, now)
		if err != nil {
			return nil, err
		}
		out = append(out, result)
	}
	return out, nil
}

func (s *Service) pushOne(item PushItem, now time.Time) (PushResult, error) {
	note := normalizeNote(item.Note)
	if note.ID == 0 {
		note.ID = item.ID
	}
	if note.ID != item.ID {
		return PushResult{}, fmt.Errorf("note id mismatch")
	}
	if item.Version < 1 {
		return PushResult{}, fmt.Errorf("version must be >= 1")
	}
	note.Version = item.Version

	tx, err := s.db.Begin()
	if err != nil {
		return PushResult{}, err
	}
	defer func() { _ = tx.Rollback() }()

	current, err := loadNote(tx, note.ID)
	if err != nil {
		return PushResult{}, err
	}

	if note.ID == LibraryNoteID {
		result, err := pushLibrary(tx, current, note, now)
		if err != nil {
			return PushResult{}, err
		}
		if err := tx.Commit(); err != nil {
			return PushResult{}, err
		}
		return result, nil
	}

	if current == nil {
		if err := insertNote(tx, note, now); err != nil {
			return PushResult{}, err
		}
		if err := tx.Commit(); err != nil {
			return PushResult{}, err
		}
		return PushResult{ID: note.ID, Status: "accepted", Version: note.Version, Note: &note}, nil
	}

	same, err := sameContent(*current, note)
	if err != nil {
		return PushResult{}, err
	}
	if same {
		if err := tx.Commit(); err != nil {
			return PushResult{}, err
		}
		return PushResult{ID: note.ID, Status: "identical", Version: current.Version, Note: current}, nil
	}

	baseOK := item.BaseVersion != nil && *item.BaseVersion == current.Version && item.Version > current.Version
	if baseOK {
		if err := updateNote(tx, note, now); err != nil {
			return PushResult{}, err
		}
		if err := tx.Commit(); err != nil {
			return PushResult{}, err
		}
		return PushResult{ID: note.ID, Status: "accepted", Version: note.Version, Note: &note}, nil
	}

	// A delete wins on the original id even when the base moved.
	// Previous carries the live text so the client can store a conflict copy.
	if note.DeletedAt != nil && current.DeletedAt == nil {
		previous := *current
		if err := updateNote(tx, note, now); err != nil {
			return PushResult{}, err
		}
		if err := tx.Commit(); err != nil {
			return PushResult{}, err
		}
		return PushResult{
			ID:       note.ID,
			Status:   "accepted",
			Version:  note.Version,
			Note:     &note,
			Previous: &previous,
		}, nil
	}

	if err := tx.Commit(); err != nil {
		return PushResult{}, err
	}
	return PushResult{ID: note.ID, Status: "conflict", Version: current.Version, Note: current}, nil
}

func pushLibrary(tx *sql.Tx, current *Note, incoming Note, now time.Time) (PushResult, error) {
	if current == nil {
		if err := insertNote(tx, incoming, now); err != nil {
			return PushResult{}, err
		}
		return PushResult{ID: incoming.ID, Status: "accepted", Version: incoming.Version, Note: &incoming}, nil
	}
	merged := *current
	merged.ChildOrder = unionIDs(current.ChildOrder, incoming.ChildOrder)
	same, err := sameContent(*current, merged)
	if err != nil {
		return PushResult{}, err
	}
	if same {
		return PushResult{ID: current.ID, Status: "identical", Version: current.Version, Note: current}, nil
	}
	merged.Version = current.Version + 1
	merged.UpdatedAt = now.UTC().Format(time.RFC3339)
	if err := updateNote(tx, merged, now); err != nil {
		return PushResult{}, err
	}
	return PushResult{ID: merged.ID, Status: "accepted", Version: merged.Version, Note: &merged}, nil
}

// Pull returns note changes with seq > after, in order.
func (s *Service) Pull(after int64, limit int) ([]Change, int64, error) {
	if limit <= 0 || limit > 100 {
		limit = 100
	}
	rows, err := s.db.Query(
		`SELECT seq, note_id, version, payload, changed_at
		 FROM note_changes
		 WHERE seq > ?
		 ORDER BY seq ASC
		 LIMIT ?`,
		after, limit,
	)
	if err != nil {
		return nil, after, err
	}
	defer rows.Close()

	changes := make([]Change, 0)
	cursor := after
	for rows.Next() {
		var change Change
		var payload string
		if err := rows.Scan(&change.Seq, &change.NoteID, &change.Version, &payload, &change.ChangedAt); err != nil {
			return nil, after, err
		}
		if err := json.Unmarshal([]byte(payload), &change.Note); err != nil {
			return nil, after, err
		}
		changes = append(changes, change)
		cursor = change.Seq
	}
	return changes, cursor, rows.Err()
}

func normalizeNote(note Note) Note {
	if note.Content == nil || len(note.Content) == 0 {
		note.Content = json.RawMessage(`{"type":"doc","content":[{"type":"paragraph"}]}`)
	}
	if note.Tags == nil {
		note.Tags = []string{}
	}
	if note.CitedIn == nil {
		note.CitedIn = []int64{}
	}
	if note.ChildOrder == nil {
		note.ChildOrder = []int64{}
	}
	return note
}

func unionIDs(server, incoming []int64) []int64 {
	seen := make(map[int64]struct{}, len(server)+len(incoming))
	out := make([]int64, 0, len(server)+len(incoming))
	for _, id := range server {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	for _, id := range incoming {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func sameContent(a, b Note) (bool, error) {
	ah, err := contentHash(a)
	if err != nil {
		return false, err
	}
	bh, err := contentHash(b)
	if err != nil {
		return false, err
	}
	return ah == bh, nil
}

func contentHash(note Note) (string, error) {
	content, err := decodeRaw(note.Content)
	if err != nil {
		return "", err
	}
	body := map[string]any{
		"childOrder": int64sToAny(note.ChildOrder),
		"citedIn":    int64sToAny(note.CitedIn),
		"content":    content,
		"deletedAt":  stringPtrToAny(note.DeletedAt),
		"kind":       note.Kind,
		"parentId":   int64PtrToAny(note.ParentID),
		"tags":       stringsToAny(note.Tags),
		"title":      note.Title,
	}
	text, err := CanonicalJSON(body)
	if err != nil {
		return "", err
	}
	return sha256Hex(text), nil
}

func decodeRaw(raw json.RawMessage) (any, error) {
	if len(raw) == 0 {
		return map[string]any{}, nil
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, err
	}
	return normalizeDecoded(value), nil
}

func normalizeDecoded(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(typed))
		for key, item := range typed {
			out[key] = normalizeDecoded(item)
		}
		return out
	case []any:
		out := make([]any, len(typed))
		for i, item := range typed {
			out[i] = normalizeDecoded(item)
		}
		return out
	case float64:
		if typed == float64(int64(typed)) {
			return int64(typed)
		}
		return typed
	case json.Number:
		if i, err := typed.Int64(); err == nil {
			return i
		}
		if f, err := typed.Float64(); err == nil {
			return f
		}
		return typed.String()
	default:
		return value
	}
}

func int64sToAny(values []int64) []any {
	out := make([]any, len(values))
	for i, value := range values {
		out[i] = value
	}
	return out
}

func stringsToAny(values []string) []any {
	out := make([]any, len(values))
	for i, value := range values {
		out[i] = value
	}
	return out
}

func int64PtrToAny(value *int64) any {
	if value == nil {
		return nil
	}
	return *value
}

func stringPtrToAny(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func insertNote(tx *sql.Tx, note Note, now time.Time) error {
	if _, err := tx.Exec(
		`INSERT INTO notes (
			id, kind, parent_id, title, content, tags, cited_in, child_order,
			created_at, updated_at, version, deleted_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		note.ID, note.Kind, note.ParentID, note.Title, string(note.Content),
		mustJSON(note.Tags), mustJSON(note.CitedIn), mustJSON(note.ChildOrder),
		note.CreatedAt, note.UpdatedAt, note.Version, note.DeletedAt,
	); err != nil {
		return err
	}
	return appendChange(tx, note, now)
}

func updateNote(tx *sql.Tx, note Note, now time.Time) error {
	if _, err := tx.Exec(
		`UPDATE notes SET
			kind = ?, parent_id = ?, title = ?, content = ?, tags = ?, cited_in = ?,
			child_order = ?, created_at = ?, updated_at = ?, version = ?, deleted_at = ?
		 WHERE id = ?`,
		note.Kind, note.ParentID, note.Title, string(note.Content),
		mustJSON(note.Tags), mustJSON(note.CitedIn), mustJSON(note.ChildOrder),
		note.CreatedAt, note.UpdatedAt, note.Version, note.DeletedAt, note.ID,
	); err != nil {
		return err
	}
	err := appendChange(tx, note, now)
	if err == nil {
		return nil
	}
	// Retry of the same version is success when the payload matches.
	var existing string
	qerr := tx.QueryRow(
		`SELECT payload FROM note_changes WHERE note_id = ? AND version = ?`,
		note.ID, note.Version,
	).Scan(&existing)
	if qerr != nil {
		return err
	}
	var prev Note
	if uerr := json.Unmarshal([]byte(existing), &prev); uerr != nil {
		return err
	}
	same, herr := sameContent(prev, note)
	if herr != nil {
		return herr
	}
	if !same {
		return err
	}
	return nil
}

func appendChange(tx *sql.Tx, note Note, now time.Time) error {
	payload, err := json.Marshal(note)
	if err != nil {
		return err
	}
	var device any
	if decoded, ok := deviceID(note.ID); ok {
		device = decoded
	}
	_, err = tx.Exec(
		`INSERT INTO note_changes (note_id, version, device_id, payload, changed_at)
		 VALUES (?, ?, ?, ?, ?)`,
		note.ID, note.Version, device, string(payload), now.UTC().Format(time.RFC3339),
	)
	return err
}

func deviceID(id int64) (int, bool) {
	if id <= 1 {
		return 0, false
	}
	return int((id / 128) % 256), true
}

func loadNote(tx *sql.Tx, id int64) (*Note, error) {
	var note Note
	var parent sql.NullInt64
	var content, tags, cited, order, deleted sql.NullString
	err := tx.QueryRow(
		`SELECT id, kind, parent_id, title, content, tags, cited_in, child_order,
		        created_at, updated_at, version, deleted_at
		 FROM notes WHERE id = ?`,
		id,
	).Scan(
		&note.ID, &note.Kind, &parent, &note.Title, &content, &tags, &cited, &order,
		&note.CreatedAt, &note.UpdatedAt, &note.Version, &deleted,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if parent.Valid {
		note.ParentID = &parent.Int64
	}
	note.Content = json.RawMessage(content.String)
	note.Tags = decodeStrings(tags.String)
	note.CitedIn = decodeInt64s(cited.String)
	note.ChildOrder = decodeInt64s(order.String)
	if deleted.Valid {
		note.DeletedAt = &deleted.String
	}
	note = normalizeNote(note)
	return &note, nil
}

func decodeStrings(raw string) []string {
	if raw == "" {
		return []string{}
	}
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err != nil || out == nil {
		return []string{}
	}
	return out
}

func decodeInt64s(raw string) []int64 {
	if raw == "" {
		return []int64{}
	}
	var out []int64
	if err := json.Unmarshal([]byte(raw), &out); err != nil || out == nil {
		return []int64{}
	}
	return out
}

func mustJSON(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return "[]"
	}
	return string(raw)
}
