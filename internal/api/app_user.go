package api

import (
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	errInactiveUser          = errors.New("inactive app user")
	errInvalidAppCredentials = errors.New("invalid app credentials")
	registrationPhone        = regexp.MustCompile(`^1[3-9][0-9]{9}$`)
)

type appUser struct {
	ID           uint64 `json:"id"`
	Username     string `json:"username"`
	Nickname     string `json:"nickname"`
	Phone        string `json:"-"`
	PasswordHash string `json:"-"`
	Status       string `json:"status"`
}

func (user appUser) profile() gin.H {
	return gin.H{"id": user.ID, "username": user.Username, "nickname": user.Nickname,
		"hasPhone": user.Phone != "", "phoneMasked": maskPhone(user.Phone)}
}

func maskPhone(phone string) string {
	if len(phone) < 7 {
		if phone != "" {
			return "****"
		}
		return ""
	}
	return phone[:3] + "****" + phone[len(phone)-4:]
}

type appSession struct {
	UserID      uint64
	TokenDigest string
	ExpiresAt   time.Time
}

// BootstrapDemoUsers is idempotent. Passwords are supplied at runtime.
func BootstrapDemoUsers(db *gorm.DB, passwordA, passwordB string) error {
	if passwordA == "" || passwordB == "" {
		return errors.New("set nonempty DEMO_PASSWORD_A and DEMO_PASSWORD_B together")
	}
	users := []appUser{
		{Username: "demo_a", Nickname: "演示用户 A", Phone: "00000000001", Status: "active", PasswordHash: hashPassword(passwordA)},
		{Username: "demo_b", Nickname: "演示用户 B", Phone: "00000000002", Status: "active", PasswordHash: hashPassword(passwordB)},
	}
	return db.Transaction(func(tx *gorm.DB) error {
		for _, user := range users {
			if err := tx.Table("app_user").Clauses(clause.OnConflict{DoNothing: true}).Create(&user).Error; err != nil {
				return fmt.Errorf("create demo account: %w", err)
			}
		}
		return nil
	})
}

func (s server) appRegister(c *gin.Context) {
	var input struct {
		Username string `json:"username" binding:"required,max=80"`
		Phone    string `json:"phone" binding:"required"`
		Password string `json:"password" binding:"required"`
	}
	if !bindJSON(c, &input) {
		return
	}
	username, phone := strings.TrimSpace(input.Username), strings.TrimSpace(input.Phone)
	if username == "" || !registrationPhone.MatchString(phone) {
		invalid(c, "请填写用户名和有效的 11 位手机号")
		return
	}
	user := appUser{Username: username, Nickname: username, Phone: phone, PasswordHash: hashPassword(input.Password), Status: "active"}
	var session gin.H
	err := s.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Table("app_user").Create(&user).Error; err != nil {
			return err
		}
		var err error
		session, err = createAppSession(tx, user)
		return err
	})
	switch {
	case errors.Is(err, gorm.ErrDuplicatedKey):
		conflict(c, 1010, "用户名已被使用")
	case err != nil:
		internalError(c, err)
	default:
		c.Header("Cache-Control", "no-store")
		ok(c, session)
	}
}

func (s server) appLogin(c *gin.Context) {
	var input struct {
		Username string `json:"username" binding:"required,max=80"`
		Password string `json:"password" binding:"required"`
	}
	if !bindJSON(c, &input) {
		return
	}
	db := s.db.WithContext(c.Request.Context())
	var user appUser
	err := db.Table("app_user").Where("username = ?", strings.TrimSpace(input.Username)).Take(&user).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		internalError(c, err)
		return
	}
	hash := user.PasswordHash
	if hash == "" {
		hash = passwordFallbackHash
	}
	valid := matchesPassword(hash, input.Password)
	if err != nil || !valid || user.PasswordHash == "" {
		fail(c, http.StatusUnauthorized, 401, "账号或密码错误")
		return
	}
	var session gin.H
	err = db.Transaction(func(tx *gorm.DB) error {
		current, err := lockActiveUser(tx, user.ID)
		if err != nil && !errors.Is(err, errInactiveUser) {
			return err
		}
		// The locked row must still have the hash that was verified before revealing its status.
		if current.PasswordHash != user.PasswordHash {
			return errInvalidAppCredentials
		}
		if err != nil {
			return err
		}
		session, err = createAppSession(tx, current)
		return err
	})
	switch {
	case errors.Is(err, errInvalidAppCredentials):
		fail(c, http.StatusUnauthorized, 401, "账号或密码错误")
	case errors.Is(err, errInactiveUser):
		fail(c, http.StatusForbidden, 1011, "账号已被停用，请联系管理员")
	case err != nil:
		internalError(c, err)
	default:
		c.Header("Cache-Control", "no-store")
		ok(c, session)
	}
}

func createAppSession(tx *gorm.DB, user appUser) (gin.H, error) {
	token := rand.Text()
	expiresAt := time.Now().UTC().Truncate(time.Millisecond).Add(8 * time.Hour)
	session := appSession{UserID: user.ID, TokenDigest: tokenDigest(token), ExpiresAt: expiresAt}
	if err := tx.Table("app_session").Create(&session).Error; err != nil {
		return nil, err
	}
	return gin.H{"token": token, "expiresAt": expiresAt, "user": user.profile()}, nil
}

func bearerToken(c *gin.Context) string {
	auth := strings.Fields(c.GetHeader("Authorization"))
	if len(auth) != 2 || !strings.EqualFold(auth[0], "Bearer") || len(auth[1]) > 128 {
		return ""
	}
	return auth[1]
}

func (s server) appAuth(required bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		token := bearerToken(c)
		if token == "" {
			if required {
				fail(c, http.StatusUnauthorized, 401, "请先登录")
			}
			return
		}
		digest := tokenDigest(token)
		var user appUser
		err := s.db.WithContext(c.Request.Context()).Table("app_user AS u").
			Select("u.id, u.username, u.nickname, u.phone, u.status").
			Joins("JOIN app_session AS a ON a.user_id = u.id").
			Where("a.token_digest = ? AND a.expires_at > ? AND u.status = ?", digest, time.Now().UTC(), "active").
			Take(&user).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			if required {
				fail(c, http.StatusUnauthorized, 401, "会话已失效，请重新登录")
			}
			return
		}
		if err != nil {
			internalError(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.Set("appUser", user)
		c.Set("appTokenDigest", digest)
	}
}

func currentAppUser(c *gin.Context) appUser {
	user, _ := c.Get("appUser")
	account, _ := user.(appUser)
	return account
}

func lockActiveUser(tx *gorm.DB, id uint64) (appUser, error) {
	var user appUser
	err := tx.Table("app_user").Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).Take(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && user.Status != "active") {
		return user, errInactiveUser
	}
	return user, err
}

func appWriteError(c *gin.Context, err error, missing string) {
	if errors.Is(err, errInactiveUser) {
		fail(c, http.StatusUnauthorized, 401, "会话已失效，请重新登录")
		return
	}
	notFound(c, err, missing)
}

func (s server) appMe(c *gin.Context) {
	ok(c, currentAppUser(c).profile())
}

func (s server) appLogout(c *gin.Context) {
	err := s.db.WithContext(c.Request.Context()).Table("app_session").
		Where("token_digest = ?", c.GetString("appTokenDigest")).Delete(&appSession{}).Error
	if err != nil {
		internalError(c, err)
		return
	}
	ok(c, nil)
}
