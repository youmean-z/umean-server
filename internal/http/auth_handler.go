package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/youmean-z/umean-server/internal/auth"
)

type AuthHandler struct {
	sessions *auth.Session
	account  *auth.Account
}

func NewAuthHandler(sessions *auth.Session, account *auth.Account) *AuthHandler {
	return &AuthHandler{sessions: sessions, account: account}
}

func (h *AuthHandler) Login(c *gin.Context) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
		return
	}
	if err := h.account.Authenticate(body.Username, body.Password); err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
		return
	}
	h.sessions.SetCookie(c.Writer, time.Now())
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *AuthHandler) Logout(c *gin.Context) {
	h.sessions.ClearCookie(c.Writer)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *AuthHandler) Me(c *gin.Context) {
	user, err := h.account.Username()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "account unavailable"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "username": user})
}

func (h *AuthHandler) UpdateAccount(c *gin.Context) {
	var body struct {
		Username        string `json:"username"`
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
		ConfirmPassword string `json:"confirmPassword"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
		return
	}
	err := h.account.Update(auth.UpdateAccountInput{
		Username:        body.Username,
		CurrentPassword: body.CurrentPassword,
		NewPassword:     body.NewPassword,
		ConfirmPassword: body.ConfirmPassword,
	})
	if errors.Is(err, auth.ErrBadRequest) {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if errors.Is(err, auth.ErrInvalidCredentials) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid current password"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "update failed"})
		return
	}
	user, _ := h.account.Username()
	c.JSON(http.StatusOK, gin.H{"ok": true, "username": user})
}
