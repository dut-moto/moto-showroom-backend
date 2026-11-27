package api

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type adminAccount struct {
	ID           uint64 `json:"id"`
	Username     string `json:"username"`
	PasswordHash string `json:"-"`
	Role         string `json:"role"`
	Status       string `json:"status"`
}

type adminSession struct {
	AdminID     uint64
	TokenDigest string
	ExpiresAt   time.Time
}

func BootstrapAdmin(db *gorm.DB, username, password string) error {
	username = strings.TrimSpace(username)
	if username == "" || len(username) > 80 || len(password) < 12 || len(password) > 72 {
		return errors.New("ADMIN_USERNAME and ADMIN_PASSWORD are required together; password must be 12–72 bytes")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	account := adminAccount{Username: username, PasswordHash: string(hash), Role: "admin", Status: "active"}
	return db.Table("admin_user").Clauses(clause.OnConflict{DoNothing: true}).Create(&account).Error
}

func (s server) adminLogin(c *gin.Context) {
	var input struct {
		Username string `json:"username" binding:"required,max=80"`
		Password string `json:"password" binding:"required,max=72"`
	}
	if !bindJSON(c, &input) {
		return
	}
	db := s.db.WithContext(c.Request.Context())
	var account adminAccount
	err := db.Table("admin_user").Where("username = ?", strings.TrimSpace(input.Username)).Take(&account).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		internalError(c, err)
		return
	}
	hash := account.PasswordHash
	if errors.Is(err, gorm.ErrRecordNotFound) {
		hash = "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"
	}
	validPassword := bcrypt.CompareHashAndPassword([]byte(hash), []byte(input.Password)) == nil
	if err != nil || !validPassword || account.Status != "active" {
		fail(c, http.StatusUnauthorized, 401, "账号或密码错误")
		return
	}
	token := rand.Text()
	expiresAt := time.Now().UTC().Add(8 * time.Hour)
	session := adminSession{AdminID: account.ID, TokenDigest: tokenDigest(token), ExpiresAt: expiresAt}
	if err := db.Table("admin_session").Create(&session).Error; err != nil {
		internalError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	ok(c, gin.H{"token": token, "expiresAt": expiresAt, "user": account})
}

func tokenDigest(token string) string {
	digest := sha256.Sum256([]byte(token))
	return hex.EncodeToString(digest[:])
}

func (s server) requireAdmin(c *gin.Context) {
	auth := strings.Fields(c.GetHeader("Authorization"))
	if len(auth) != 2 || !strings.EqualFold(auth[0], "Bearer") || len(auth[1]) > 128 {
		fail(c, http.StatusUnauthorized, 401, "请先登录")
		return
	}
	digest := tokenDigest(auth[1])
	var account adminAccount
	err := s.db.WithContext(c.Request.Context()).Table("admin_session AS session").
		Select("account.id, account.username, account.role, account.status").
		Joins("JOIN admin_user AS account ON account.id = session.admin_id").
		Where("session.token_digest = ? AND session.expires_at > ? AND account.status = ?", digest, time.Now().UTC(), "active").
		Take(&account).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		fail(c, http.StatusUnauthorized, 401, "会话已失效，请重新登录")
		return
	}
	if err != nil {
		internalError(c, err)
		return
	}
	if account.Role != "admin" && account.Role != "operator" {
		fail(c, http.StatusForbidden, 403, "当前账号无权访问")
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Set("adminAccount", account)
	c.Set("adminTokenDigest", digest)
	c.Next()
}

func (s server) adminMe(c *gin.Context) {
	ok(c, c.MustGet("adminAccount"))
}

func (s server) adminLogout(c *gin.Context) {
	result := s.db.WithContext(c.Request.Context()).Table("admin_session").
		Where("token_digest = ?", c.GetString("adminTokenDigest")).Delete(&adminSession{})
	if result.Error != nil {
		internalError(c, result.Error)
		return
	}
	ok(c, nil)
}
