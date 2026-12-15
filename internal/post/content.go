package post

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/youmean-z/umean-server/internal/asset"
)

const (
	assetPrefix  = "asset:"
	mediaPrefix  = "/media/"
	excerptRunes = 140
)

type copiedAsset struct {
	key  string
	body []byte
	mime string
	sum  string
	size int64
}

func rewriteContent(raw string, blobs *asset.Store) (string, []copiedAsset, string, string, error) {
	var doc any
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		return "", nil, "", "", ErrBadRequest
	}
	seen := map[string]struct{}{}
	copies := []copiedAsset{}
	var cover string
	next, err := rewriteNode(doc, blobs, seen, &copies, &cover)
	if err != nil {
		return "", nil, "", "", err
	}
	body, err := json.Marshal(next)
	if err != nil {
		return "", nil, "", "", err
	}
	return string(body), copies, excerptOf(next), cover, nil
}

func rewriteNode(node any, blobs *asset.Store, seen map[string]struct{}, copies *[]copiedAsset, cover *string) (any, error) {
	obj, ok := node.(map[string]any)
	if !ok {
		return node, nil
	}
	if obj["type"] == "image" {
		attrs, _ := obj["attrs"].(map[string]any)
		src, _ := attrs["src"].(string)
		if strings.HasPrefix(src, assetPrefix) {
			key := strings.TrimPrefix(src, assetPrefix)
			if !asset.ValidKey(key) {
				return nil, ErrAssetMissing
			}
			if _, ok := seen[key]; !ok {
				body, meta, err := blobs.Open(key)
				if err != nil {
					if errors.Is(err, os.ErrNotExist) {
						return nil, ErrAssetMissing
					}
					return nil, err
				}
				sum := sha256.Sum256(body)
				mime := meta.Mime
				if mime == "" {
					mime = "image/jpeg"
				}
				seen[key] = struct{}{}
				*copies = append(*copies, copiedAsset{
					key:  key,
					body: body,
					mime: mime,
					sum:  hex.EncodeToString(sum[:]),
					size: int64(len(body)),
				})
			}
			src = mediaPrefix + key
			attrs["src"] = src
			obj["attrs"] = attrs
		}
		if *cover == "" && src != "" {
			*cover = src
		}
	}
	content, ok := obj["content"].([]any)
	if !ok {
		return obj, nil
	}
	for i, child := range content {
		next, err := rewriteNode(child, blobs, seen, copies, cover)
		if err != nil {
			return nil, err
		}
		content[i] = next
	}
	obj["content"] = content
	return obj, nil
}

func excerptOf(doc any) string {
	obj, ok := doc.(map[string]any)
	if !ok {
		return ""
	}
	content, _ := obj["content"].([]any)
	for _, child := range content {
		block, ok := child.(map[string]any)
		if !ok || block["type"] != "paragraph" {
			continue
		}
		return truncateRunes(strings.TrimSpace(collectText(block)), excerptRunes)
	}
	return ""
}

func collectText(node any) string {
	obj, ok := node.(map[string]any)
	if !ok {
		return ""
	}
	if obj["type"] == "text" {
		text, _ := obj["text"].(string)
		return text
	}
	content, _ := obj["content"].([]any)
	var b strings.Builder
	for _, child := range content {
		b.WriteString(collectText(child))
	}
	return b.String()
}

func truncateRunes(text string, limit int) string {
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	runes := []rune(text)
	return string(runes[:limit])
}
