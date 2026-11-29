package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type content struct {
	ID      uint64  `json:"id"`
	Title   string  `json:"title" binding:"required,max=120"`
	Image   string  `json:"image" binding:"required,max=500"`
	Summary string  `json:"summary,omitempty" binding:"max=500"`
	BikeID  *uint64 `json:"bikeId"`
	Status  string  `json:"status" binding:"required,oneof=draft published offline"`
	Sort    int     `json:"sort" binding:"min=0,max=1000000"`
}

func (s server) registerContent(admin *gin.RouterGroup, path, table string) {
	columns := "id, title, image, bike_id, status, sort"
	if table == "news" {
		columns += ", summary"
	}
	admin.GET(path, func(c *gin.Context) {
		var paging pageQuery
		if err := c.ShouldBindQuery(&paging); err != nil {
			invalid(c, "分页参数无效")
			return
		}
		query := s.db.WithContext(c.Request.Context()).Table(table)
		if paging.Keyword != "" {
			query = query.Where("title LIKE ? ESCAPE '!'", likePattern(paging.Keyword))
		}
		page, err := loadPage[content](query, paging, columns, "sort ASC, id ASC")
		if err != nil {
			internalError(c, err)
			return
		}
		ok(c, page)
	})
	admin.GET(path+"/:id", func(c *gin.Context) {
		id, valid := resourceID(c)
		if !valid {
			return
		}
		var item content
		if err := s.db.WithContext(c.Request.Context()).Table(table).Select(columns).Where("id = ?", id).Take(&item).Error; err != nil {
			notFound(c, err, "内容不存在")
			return
		}
		ok(c, item)
	})
	admin.POST(path, s.saveContent(table, false))
	admin.PUT(path+"/:id", s.saveContent(table, true))
}

func (s server) saveContent(table string, update bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		var id uint64
		if update {
			var valid bool
			id, valid = resourceID(c)
			if !valid {
				return
			}
		}
		var item content
		if !bindJSON(c, &item) {
			return
		}
		item.ID = id
		item.Title = strings.TrimSpace(item.Title)
		item.Summary = strings.TrimSpace(item.Summary)
		if item.Title == "" || !assetURL(item.Image) || (table == "news" && item.Summary == "") {
			invalid(c, "标题、图片或资讯摘要无效")
			return
		}

		var invalidBike bool
		err := s.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
			if item.BikeID != nil {
				query := tx.Table("bike").Select("id").Where("id = ? AND deleted_at IS NULL", *item.BikeID)
				if item.Status == published {
					query = query.Where("status = ?", published)
				}
				err := query.Clauses(clause.Locking{Strength: "SHARE"}).Take(&bike{}).Error
				if err != nil {
					invalidBike = errors.Is(err, gorm.ErrRecordNotFound)
					return err
				}
			}
			columns := []string{"title", "image", "bike_id", "status", "sort"}
			if table == "news" {
				columns = append(columns, "summary")
			}
			if !update {
				return tx.Table(table).Select(columns).Create(&item).Error
			}
			query := tx.Table(table).Where("id = ?", id)
			if err := query.Session(&gorm.Session{}).Select("id").Take(&content{}).Error; err != nil {
				return err
			}
			return query.Select(columns).Updates(&item).Error
		})
		if invalidBike {
			invalid(c, "关联车型不存在或尚未上架")
			return
		}
		if err != nil {
			notFound(c, err, "内容不存在")
			return
		}
		ok(c, gin.H{"id": item.ID})
	}
}

func requireAdministrator(c *gin.Context) {
	if c.MustGet("adminAccount").(adminAccount).Role != "admin" {
		fail(c, http.StatusForbidden, 403, "仅管理员可执行")
	}
}

func (s server) adminUsers(c *gin.Context) {
	var paging pageQuery
	if err := c.ShouldBindQuery(&paging); err != nil {
		invalid(c, "分页参数无效")
		return
	}
	query := s.db.WithContext(c.Request.Context()).Table("app_user")
	if paging.Keyword != "" {
		pattern := likePattern(paging.Keyword)
		query = query.Where("(nickname LIKE ? ESCAPE '!' OR username LIKE ? ESCAPE '!')", pattern, pattern)
	}
	page, err := loadPage[appUser](query, paging, "id, username, nickname, phone, status", "id DESC")
	if err != nil {
		internalError(c, err)
		return
	}
	items := make([]gin.H, 0, len(page.List))
	for _, user := range page.List {
		item := user.profile()
		item["status"] = user.Status
		items = append(items, item)
	}
	ok(c, pageResult[gin.H]{List: items, Total: page.Total, Page: page.Page, PageSize: page.PageSize})
}

func (s server) setUserStatus(c *gin.Context) {
	id, valid := resourceID(c)
	if !valid {
		return
	}
	var input struct {
		Status string `json:"status" binding:"required,oneof=active disabled"`
	}
	if !bindJSON(c, &input) {
		return
	}
	err := s.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		var user appUser
		if err := tx.Table("app_user").Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).Take(&user).Error; err != nil {
			return err
		}
		if err := tx.Table("app_user").Where("id = ?", id).Update("status", input.Status).Error; err != nil {
			return err
		}
		if input.Status == "disabled" {
			return tx.Table("app_session").Where("user_id = ?", id).Delete(&appSession{}).Error
		}
		return nil
	})
	if err != nil {
		notFound(c, err, "用户不存在")
		return
	}
	ok(c, gin.H{"id": id, "status": input.Status})
}

func (s server) adminAccounts(c *gin.Context) {
	var paging pageQuery
	if err := c.ShouldBindQuery(&paging); err != nil {
		invalid(c, "分页参数无效")
		return
	}
	query := s.db.WithContext(c.Request.Context()).Table("admin_user")
	if paging.Keyword != "" {
		query = query.Where("username LIKE ? ESCAPE '!'", likePattern(paging.Keyword))
	}
	result, err := loadPage[adminAccount](query, paging, "id, username, role, status", "id DESC")
	if err != nil {
		internalError(c, err)
		return
	}
	ok(c, result)
}

func (s server) adminAccountDetail(c *gin.Context) {
	id, valid := resourceID(c)
	if !valid {
		return
	}
	var account adminAccount
	err := s.db.WithContext(c.Request.Context()).Table("admin_user").
		Select("id, username, role, status").Where("id = ?", id).Take(&account).Error
	if err != nil {
		notFound(c, err, "后台账号不存在")
		return
	}
	ok(c, account)
}

func (s server) saveAdminAccount(update bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		var id uint64
		if update {
			var valid bool
			id, valid = resourceID(c)
			if !valid {
				return
			}
		}
		var input struct {
			Username string `json:"username" binding:"required,max=80"`
			Password string `json:"password"`
			Role     string `json:"role" binding:"required,oneof=admin operator"`
			Status   string `json:"status" binding:"required,oneof=active disabled"`
		}
		if !bindJSON(c, &input) {
			return
		}
		input.Username = strings.TrimSpace(input.Username)
		if input.Username == "" || (!update && input.Password == "") {
			invalid(c, "用户名不能为空，新建账号时密码不能为空")
			return
		}
		if id == c.MustGet("adminAccount").(adminAccount).ID &&
			(input.Role != "admin" || input.Status != "active") {
			invalid(c, "不能降级或禁用当前管理员账号")
			return
		}
		account := adminAccount{ID: id, Username: input.Username, Role: input.Role, Status: input.Status}
		if input.Password != "" {
			account.PasswordHash = hashPassword(input.Password)
		}
		db := s.db.WithContext(c.Request.Context())
		err := db.Transaction(func(tx *gorm.DB) error {
			if !update {
				return tx.Table("admin_user").Create(&account).Error
			}
			var current adminAccount
			if err := tx.Table("admin_user").Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("id = ?", id).Take(&current).Error; err != nil {
				return err
			}
			columns := []string{"username", "role", "status"}
			if account.PasswordHash != "" {
				columns = append(columns, "password_hash")
			}
			if err := tx.Table("admin_user").Where("id = ?", id).Select(columns).Updates(&account).Error; err != nil {
				return err
			}
			if account.Status == "disabled" || account.PasswordHash != "" || account.Role != current.Role {
				return tx.Table("admin_session").Where("admin_id = ?", id).Delete(&adminSession{}).Error
			}
			return nil
		})
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			invalid(c, "用户名已存在")
			return
		}
		if err != nil {
			notFound(c, err, "后台账号不存在")
			return
		}
		ok(c, account)
	}
}
