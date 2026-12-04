package api

import (
	"encoding/csv"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Activity struct {
	ID          uint64    `json:"id"`
	Title       string    `json:"title" binding:"required,max=120"`
	Cover       string    `json:"cover" binding:"required,max=500"`
	Description string    `json:"description" binding:"required,max=8000"`
	Location    string    `json:"location" binding:"required,max=200"`
	StartAt     time.Time `json:"startAt" binding:"required"`
	EndAt       time.Time `json:"endAt" binding:"required"`
	Quota       int64     `json:"quota" binding:"min=1,max=1000000"`
	Status      string    `json:"status" binding:"required,oneof=draft published offline"`
}

type activityView struct {
	Activity
	SignupCount  int64  `json:"signupCount"`
	SignupStatus string `json:"signupStatus"`
	IsSignedUp   bool   `json:"isSignedUp"`
}

const (
	signupConfirmed = "confirmed"
	signupCancelled = "cancelled"
	activityColumns = "a.*, (SELECT COUNT(*) FROM signup WHERE activity_id = a.id AND status = '" + signupConfirmed + "') AS signup_count"
)

func (item *activityView) phase(now time.Time) {
	switch {
	case item.Status != published:
		item.SignupStatus = "unavailable"
	case !now.Before(item.EndAt):
		item.SignupStatus = "ended"
	case !now.Before(item.StartAt):
		item.SignupStatus = "unavailable"
	case item.SignupCount >= item.Quota:
		item.SignupStatus = "full"
	default:
		item.SignupStatus = "open"
	}
}

func (s server) activityQuery(c *gin.Context, admin bool) (*gorm.DB, string) {
	query := s.db.WithContext(c.Request.Context()).Table("activity AS a")
	columns := activityColumns
	if !admin {
		query = query.Where("a.status = ?", published)
	}
	if user := currentAppUser(c); user.ID != 0 {
		query = query.Joins("LEFT JOIN signup AS viewer ON viewer.activity_id = a.id AND viewer.user_id = ? AND viewer.status = ?", user.ID, signupConfirmed)
		columns += ", (viewer.id IS NOT NULL) AS is_signed_up"
	}
	return query, columns
}

func (s server) activities(admin bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		var paging pageQuery
		if err := c.ShouldBindQuery(&paging); err != nil {
			invalid(c, "分页参数无效")
			return
		}
		query, columns := s.activityQuery(c, admin)
		if paging.Keyword != "" {
			query = query.Where("a.title LIKE ? ESCAPE '!'", likePattern(paging.Keyword))
		}
		page, err := loadPage[activityView](query, paging, columns, "a.start_at DESC, a.id DESC")
		if err != nil {
			internalError(c, err)
			return
		}
		now := time.Now().UTC()
		for index := range page.List {
			page.List[index].phase(now)
			if !admin && !s.signImage(c, &page.List[index].Cover) {
				return
			}
		}
		ok(c, page)
	}
}

func (s server) activityDetail(admin bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, valid := resourceID(c)
		if !valid {
			return
		}
		query, columns := s.activityQuery(c, admin)
		var item activityView
		if err := query.Select(columns).Where("a.id = ?", id).Take(&item).Error; err != nil {
			notFound(c, err, "活动不存在或已下架")
			return
		}
		if !admin && !s.signImage(c, &item.Cover) {
			return
		}
		item.phase(time.Now().UTC())
		ok(c, item)
	}
}

var (
	errActivityClosed = errors.New("activity unavailable")
	errActivityFull   = errors.New("activity full")
	errAlreadySigned  = errors.New("already signed up")
	errPhoneMissing   = errors.New("contact phone required")
)

type Signup struct {
	ID          uint64     `json:"signupId"`
	ActivityID  uint64     `json:"activityId"`
	UserID      uint64     `json:"userId,omitempty"`
	Phone       string     `json:"-"`
	CreatedAt   time.Time  `json:"createdAt"`
	Status      string     `json:"status"`
	CancelledAt *time.Time `json:"cancelledAt,omitempty"`
}

func lockActivity(tx *gorm.DB, id uint64) (Activity, error) {
	var item Activity
	err := tx.Table("activity").Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).Take(&item).Error
	return item, err
}

func confirmedSignups(tx *gorm.DB, id uint64) *gorm.DB {
	return tx.Table("signup").Where("activity_id = ? AND status = ?", id, signupConfirmed)
}

func signupResponse(c *gin.Context, record Signup) {
	data := gin.H{"signupId": record.ID, "activityId": record.ActivityID, "status": record.Status, "createdAt": record.CreatedAt}
	if record.CancelledAt != nil {
		data["cancelledAt"] = record.CancelledAt
	}
	ok(c, data)
}

func (s server) signUp(c *gin.Context) {
	id, valid := resourceID(c)
	if !valid {
		return
	}
	var record Signup
	err := s.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		user, err := lockActiveUser(tx, currentAppUser(c).ID)
		if err != nil {
			return err
		}
		activity, err := lockActivity(tx, id)
		if err != nil {
			return err
		}
		if err := tx.Table("signup").Where("activity_id = ? AND user_id = ?", id, user.ID).Find(&record).Error; err != nil {
			return err
		}
		if record.Status == signupConfirmed {
			return errAlreadySigned
		}
		now := time.Now().UTC().Truncate(time.Millisecond)
		item := activityView{Activity: activity}
		item.phase(now)
		if item.SignupStatus != "open" {
			return errActivityClosed
		}
		if user.Phone == "" {
			return errPhoneMissing
		}
		if err := confirmedSignups(tx, id).Count(&item.SignupCount).Error; err != nil {
			return err
		}
		if item.SignupCount >= item.Quota {
			return errActivityFull
		}
		record = Signup{
			ID: record.ID, ActivityID: id, UserID: user.ID, Phone: user.Phone, CreatedAt: now, Status: signupConfirmed,
		}
		if record.ID == 0 {
			return tx.Table("signup").Create(&record).Error
		}
		return tx.Table("signup").Where("id = ?", record.ID).
			Select("phone", "created_at", "status", "cancelled_at").Updates(&record).Error
	})
	switch {
	case errors.Is(err, errAlreadySigned), errors.Is(err, gorm.ErrDuplicatedKey):
		conflict(c, 1002, "已报名")
	case errors.Is(err, errActivityFull):
		conflict(c, 1003, "该活动名额已满")
	case errors.Is(err, errActivityClosed):
		conflict(c, 1004, "当前不可报名")
	case errors.Is(err, errPhoneMissing):
		conflict(c, 1005, "需要报名联系方式")
	case err != nil:
		appWriteError(c, err, "活动不存在")
	default:
		signupResponse(c, record)
	}
}

func (s server) cancelSignup(c *gin.Context) {
	id, valid := resourceID(c)
	if !valid {
		return
	}
	var record Signup
	err := s.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		user, err := lockActiveUser(tx, currentAppUser(c).ID)
		if err != nil {
			return err
		}
		activity, err := lockActivity(tx, id)
		if err != nil {
			return err
		}
		if err := tx.Table("signup").Where("activity_id = ? AND user_id = ?", id, user.ID).Take(&record).Error; err != nil {
			return err
		}
		if record.Status == signupCancelled {
			return nil
		}
		now := time.Now().UTC().Truncate(time.Millisecond)
		if !now.Before(activity.StartAt) {
			return errActivityClosed
		}
		record.Status = signupCancelled
		record.CancelledAt = &now
		return tx.Table("signup").Where("id = ?", record.ID).
			Select("status", "cancelled_at").Updates(&record).Error
	})
	switch {
	case errors.Is(err, errActivityClosed):
		conflict(c, 1004, "活动已开始，无法取消报名")
	case err != nil:
		appWriteError(c, err, "活动或报名记录不存在")
	default:
		signupResponse(c, record)
	}
}

type signupItem struct {
	Signup
	Title           string    `json:"title"`
	ActivityStatus  string    `json:"activityStatus"`
	ActivityStartAt time.Time `json:"activityStartAt"`
	Username        string    `json:"username,omitempty"`
	Nickname        string    `json:"nickname,omitempty"`
	PhoneMasked     string    `json:"phoneMasked,omitempty"`
}

func signupQuery(db *gorm.DB) *gorm.DB {
	return db.Table("signup AS s").Joins("JOIN activity AS a ON a.id = s.activity_id").
		Joins("JOIN app_user AS u ON u.id = s.user_id")
}

const signupColumns = "s.id, s.activity_id, s.created_at, s.status, s.cancelled_at, a.title, a.status AS activity_status, a.start_at AS activity_start_at"

func (s server) mySignups(c *gin.Context) {
	var paging pageQuery
	if err := c.ShouldBindQuery(&paging); err != nil {
		invalid(c, "分页参数无效")
		return
	}
	query := signupQuery(s.db.WithContext(c.Request.Context())).Where("s.user_id = ?", currentAppUser(c).ID)
	if paging.Keyword != "" {
		query = query.Where("a.title LIKE ? ESCAPE '!'", likePattern(paging.Keyword))
	}
	result, err := loadPage[signupItem](query, paging, signupColumns, "s.created_at DESC, s.id DESC")
	if err != nil {
		internalError(c, err)
		return
	}
	ok(c, result)
}

func (s server) saveActivity(update bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		var id uint64
		if update {
			var valid bool
			id, valid = resourceID(c)
			if !valid {
				return
			}
		}
		var item Activity
		if !bindJSON(c, &item) {
			return
		}
		item.ID = id
		item.StartAt = item.StartAt.UTC().Truncate(time.Millisecond)
		item.EndAt = item.EndAt.UTC().Truncate(time.Millisecond)
		item.Title = strings.TrimSpace(item.Title)
		item.Location = strings.TrimSpace(item.Location)
		if item.Title == "" || item.Location == "" || strings.TrimSpace(item.Description) == "" ||
			!assetURL(item.Cover) || !item.StartAt.Before(item.EndAt) || item.StartAt.Year() < 1000 || item.EndAt.Year() > 9999 {
			invalid(c, "活动字段、图片地址或时间范围无效")
			return
		}
		db := s.db.WithContext(c.Request.Context())
		err := db.Transaction(func(tx *gorm.DB) error {
			if !update {
				return tx.Table("activity").Create(&item).Error
			}
			if _, err := lockActivity(tx, id); err != nil {
				return err
			}
			var count int64
			if err := confirmedSignups(tx, id).Count(&count).Error; err != nil {
				return err
			}
			if item.Quota < count {
				return errActivityFull
			}
			return tx.Table("activity").Where("id = ?", id).
				Select("title", "cover", "description", "location", "start_at", "end_at", "quota", "status").Updates(&item).Error
		})
		if errors.Is(err, errActivityFull) {
			conflict(c, 1003, "名额不能少于已报名人数")
			return
		}
		if err != nil {
			notFound(c, err, "活动不存在")
			return
		}
		ok(c, gin.H{"id": item.ID})
	}
}

func (s server) adminSignups(export bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, valid := resourceID(c)
		if !valid {
			return
		}
		db := s.db.WithContext(c.Request.Context())
		var item Activity
		if err := db.Table("activity").Select("id").Where("id = ?", id).Take(&item).Error; err != nil {
			notFound(c, err, "活动不存在")
			return
		}
		query := signupQuery(db).Where("s.activity_id = ? AND s.status = ?", id, signupConfirmed)
		columns := signupColumns + ", s.user_id, s.phone, COALESCE(u.username, '') AS username, u.nickname"
		if export {
			rows, err := query.Select(columns).Order("s.id ASC").Rows()
			if err != nil {
				internalError(c, err)
				return
			}
			defer rows.Close()
			c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=activity-%d-signups.csv", id))
			c.Header("Content-Type", "text/csv; charset=utf-8")
			_, _ = c.Writer.WriteString("\ufeff")
			writer := csv.NewWriter(c.Writer)
			_ = writer.Write([]string{"报名编号", "昵称", "联系方式", "报名时间"})
			for rows.Next() {
				var record signupItem
				if err := db.ScanRows(rows, &record); err != nil {
					c.Error(err)
					break
				}
				_ = writer.Write([]string{strconv.FormatUint(record.ID, 10), csvField(record.Nickname), csvField(record.Phone), record.CreatedAt.Format(time.RFC3339)})
			}
			writer.Flush()
			return
		}
		var paging pageQuery
		if err := c.ShouldBindQuery(&paging); err != nil {
			invalid(c, "分页参数无效")
			return
		}
		if paging.Keyword != "" {
			pattern := likePattern(paging.Keyword)
			query = query.Where("(u.nickname LIKE ? ESCAPE '!' OR u.username LIKE ? ESCAPE '!')", pattern, pattern)
		}
		page, err := loadPage[signupItem](query, paging, columns, "s.created_at DESC, s.id DESC")
		if err != nil {
			internalError(c, err)
			return
		}
		for index := range page.List {
			page.List[index].PhoneMasked = maskPhone(page.List[index].Phone)
		}
		ok(c, page)
	}
}

func csvField(value string) string {
	trimmed := strings.TrimLeft(value, " \t\r\n")
	if strings.HasPrefix(value, "\t") || strings.HasPrefix(value, "\r") || strings.HasPrefix(value, "\n") ||
		(trimmed != "" && strings.ContainsRune("=+-@", rune(trimmed[0]))) {
		return "'" + value
	}
	return value
}
