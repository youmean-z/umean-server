package sync

import "testing"

func TestCanonicalJSONMatchesJavaScript(t *testing.T) {
	body := map[string]any{
		"childOrder": []any{},
		"citedIn":    []any{},
		"content":    map[string]any{"type": "doc"},
		"deletedAt":  nil,
		"kind":       "note",
		"parentId":   nil,
		"tags":       []any{},
		"title":      "Hi",
	}
	text, err := CanonicalJSON(body)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"childOrder":[],"citedIn":[],"content":{"type":"doc"},"deletedAt":null,"kind":"note","parentId":null,"tags":[],"title":"Hi"}`
	if text != want {
		t.Fatalf("canonical\n got %s\nwant %s", text, want)
	}
	if len(sha256Hex(text)) != 64 {
		t.Fatal("hash length")
	}
}
