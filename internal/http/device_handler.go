package httpapi

import (
	"net/http"
	"time"
	"unicode"

	"github.com/gin-gonic/gin"
	"github.com/youmean-z/umean-server/internal/device"
)

type DeviceHandler struct {
	store *device.Store
}

func NewDeviceHandler(store *device.Store) *DeviceHandler {
	return &DeviceHandler{store: store}
}

type claimBody struct {
	InstallID    string   `json:"installId"`
	DeviceIDs    []int    `json:"deviceIds"`
	AllocateKeys []string `json:"allocateKeys"`
}

func (h *DeviceHandler) Claim(c *gin.Context) {
	var body claimBody
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid json"})
		return
	}
	if !validInstallID(body.InstallID) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid install id"})
		return
	}
	oldIDs, ok := uniqueDeviceIDs(body.DeviceIDs)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid device id"})
		return
	}
	keys, ok := validAllocateKeys(body.AllocateKeys)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid allocate key"})
		return
	}
	result, err := h.store.Claim(body.InstallID, oldIDs, keys, time.Now())
	if err == device.ErrPoolExhausted {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "device id pool exhausted"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "claim failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"mapping":   intMapToJSON(result.Mapping),
		"allocated": result.Allocated,
	})
}

type retireBody struct {
	InstallID string `json:"installId"`
	DeviceIDs []int  `json:"deviceIds"`
}

func (h *DeviceHandler) Retire(c *gin.Context) {
	var body retireBody
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid json"})
		return
	}
	if !validInstallID(body.InstallID) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid install id"})
		return
	}
	ids, ok := uniqueDeviceIDs(body.DeviceIDs)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid device id"})
		return
	}
	retired, err := h.store.Retire(body.InstallID, ids, time.Now())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "retire failed"})
		return
	}
	if retired == nil {
		retired = []int{}
	}
	c.JSON(http.StatusOK, gin.H{"retired": retired})
}

func validInstallID(value string) bool {
	if len(value) < 8 || len(value) > 128 {
		return false
	}
	for _, r := range value {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' {
			continue
		}
		return false
	}
	return true
}

func uniqueDeviceIDs(ids []int) ([]int, bool) {
	if len(ids) > 256 {
		return nil, false
	}
	seen := make(map[int]struct{}, len(ids))
	out := make([]int, 0, len(ids))
	for _, id := range ids {
		if id < 0 || id > 255 {
			return nil, false
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out, true
}

func validAllocateKeys(keys []string) ([]string, bool) {
	if len(keys) > 8 {
		return nil, false
	}
	seen := make(map[string]struct{}, len(keys))
	out := make([]string, 0, len(keys))
	for _, key := range keys {
		if len(key) < 1 || len(key) > 64 {
			return nil, false
		}
		for _, r := range key {
			if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' {
				continue
			}
			return nil, false
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, key)
	}
	return out, true
}

func intMapToJSON(values map[int]int) map[string]int {
	out := make(map[string]int, len(values))
	for key, value := range values {
		out[itoa(key)] = value
	}
	return out
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	var buf [4]byte
	i := len(buf)
	for value > 0 {
		i--
		buf[i] = byte('0' + value%10)
		value /= 10
	}
	return string(buf[i:])
}
