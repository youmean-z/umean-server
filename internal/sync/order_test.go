package sync

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/youmean-z/umean-server/internal/store"
)

func TestMergeChildOrder(t *testing.T) {
	if got := mergeChildOrder([]int64{20, 21}, []int64{20, 21}, []int64{21, 20}); !sameIDs(got, []int64{21, 20}) {
		t.Fatalf("reorder: %#v", got)
	}
	if got := mergeChildOrder([]int64{20, 21}, []int64{20, 21, 22}, []int64{20}); !sameIDs(got, []int64{20, 22}) {
		t.Fatalf("delete and add: %#v", got)
	}
	if got := mergeChildOrder(nil, []int64{20, 22}, []int64{21, 20}); !sameIDs(got, []int64{21, 20, 22}) {
		t.Fatalf("unknown base keeps local order: %#v", got)
	}
	if got := mergeChildOrder([]int64{20, 21}, []int64{22, 20}, []int64{20}); !sameIDs(got, []int64{22, 20}) {
		t.Fatalf("insert before neighbor: %#v", got)
	}
}

func TestPushLibraryReorderAndDelete(t *testing.T) {
	svc, now := openSync(t)

	first := pushOne(t, svc, libraryItem(1, nil, []int64{20, 21}), now)
	if first.Status != "accepted" || !sameIDs(first.Note.ChildOrder, []int64{20, 21}) {
		t.Fatalf("seed: %#v", first)
	}

	reordered := pushOne(t, svc, libraryItem(2, int64ptr(1), []int64{21, 20}), now)
	if reordered.Status != "accepted" || !sameIDs(reordered.Note.ChildOrder, []int64{21, 20}) {
		t.Fatalf("reorder: %#v order %#v", reordered.Status, reordered.Note.ChildOrder)
	}

	withNew := pushOne(t, svc, libraryItem(3, int64ptr(2), []int64{21, 20, 22}), now)
	if withNew.Status != "accepted" || !sameIDs(withNew.Note.ChildOrder, []int64{21, 20, 22}) {
		t.Fatalf("add: %#v %#v", withNew.Status, withNew.Note.ChildOrder)
	}

	deleted := pushOne(t, svc, libraryItem(4, int64ptr(1), []int64{20}), now)
	if deleted.Status != "accepted" || !sameIDs(deleted.Note.ChildOrder, []int64{20, 22}) {
		t.Fatalf("merged delete: status %s order %#v", deleted.Status, deleted.Note.ChildOrder)
	}
}

func TestPushDropsTombstonedChild(t *testing.T) {
	svc, now := openSync(t)
	pushOne(t, svc, libraryItem(1, nil, []int64{20, 21}), now)
	pushOne(t, svc, libraryItem(2, int64ptr(1), []int64{20, 21, 22}), now)

	dead := sampleNote(21, "note", "gone")
	stamp := "2020-01-03T00:00:00Z"
	dead.DeletedAt = &stamp
	dead.Version = 1
	pushed, err := svc.Push([]PushItem{{ID: dead.ID, Version: 1, Note: dead}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if pushed[0].Status != "accepted" {
		t.Fatalf("tombstone: %#v", pushed[0])
	}

	merged := pushOne(t, svc, libraryItem(3, int64ptr(1), []int64{21, 20}), now)
	if merged.Status != "accepted" || !sameIDs(merged.Note.ChildOrder, []int64{20, 22}) {
		t.Fatalf("tombstone merge: status %s order %#v", merged.Status, merged.Note.ChildOrder)
	}
}

func TestPushBookConflictKeepsServerTitle(t *testing.T) {
	svc, now := openSync(t)
	book := sampleNote(10, "book", "本地")
	book.ChildOrder = []int64{20, 21}
	book.Version = 1
	pushOneItem(t, svc, PushItem{ID: book.ID, Version: 1, Note: book}, now)

	renamed := book
	renamed.Title = "服务器"
	renamed.ChildOrder = []int64{20, 21, 22}
	renamed.Version = 2
	pushOneItem(t, svc, PushItem{ID: book.ID, BaseVersion: int64ptr(1), Version: 2, Note: renamed}, now)

	incoming := book
	incoming.Title = "又改了"
	incoming.ChildOrder = []int64{21, 20}
	incoming.Version = 4
	got := pushOneItem(t, svc, PushItem{ID: book.ID, BaseVersion: int64ptr(1), Version: 4, Note: incoming}, now)
	if got.Status != "accepted" {
		t.Fatalf("status: %s", got.Status)
	}
	if got.Note.Title != "服务器" || !sameIDs(got.Note.ChildOrder, []int64{21, 22, 20}) {
		t.Fatalf("book merge: title %q order %#v", got.Note.Title, got.Note.ChildOrder)
	}
}

func openSync(t *testing.T) (*Service, time.Time) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	return NewService(db), time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
}

func libraryItem(version int64, base *int64, order []int64) PushItem {
	note := sampleNote(LibraryNoteID, "library", "Library")
	note.Version = version
	note.ChildOrder = order
	return PushItem{ID: LibraryNoteID, BaseVersion: base, Version: version, Note: note}
}

func sampleNote(id int64, kind, title string) Note {
	return Note{
		ID:         id,
		Kind:       kind,
		Title:      title,
		Content:    []byte(`{"type":"doc","content":[{"type":"paragraph"}]}`),
		Tags:       []string{},
		CitedIn:    []int64{},
		ChildOrder: []int64{},
		CreatedAt:  "2020-01-01T00:00:00Z",
		UpdatedAt:  "2020-01-01T00:00:00Z",
		Version:    1,
	}
}

func pushOne(t *testing.T, svc *Service, item PushItem, now time.Time) PushResult {
	t.Helper()
	return pushOneItem(t, svc, item, now)
}

func pushOneItem(t *testing.T, svc *Service, item PushItem, now time.Time) PushResult {
	t.Helper()
	got, err := svc.Push([]PushItem{item}, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Note == nil {
		t.Fatalf("push: %#v", got)
	}
	return got[0]
}

func int64ptr(v int64) *int64 {
	return &v
}

func sameIDs(got, want []int64) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range want {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}
