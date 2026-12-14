package post

import (
	"encoding/json"
	"strings"
)

// normalizeTags matches the note client: trim, drop blanks, keep the first spelling and order.
func normalizeTags(raw []string) []string {
	seen := map[string]struct{}{}
	out := []string{}
	for _, item := range raw {
		tag := strings.TrimSpace(item)
		if tag == "" {
			continue
		}
		if _, ok := seen[tag]; ok {
			continue
		}
		seen[tag] = struct{}{}
		out = append(out, tag)
	}
	return out
}

func decodeTags(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return []string{}
	}
	var tags []string
	if err := json.Unmarshal([]byte(raw), &tags); err != nil {
		return []string{}
	}
	return normalizeTags(tags)
}

func encodeTags(tags []string) (string, error) {
	body, err := json.Marshal(tags)
	if err != nil {
		return "", err
	}
	return string(body), nil
}
