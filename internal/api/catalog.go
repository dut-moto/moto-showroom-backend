package api

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const published = "published"

type bike struct {
	ID     uint64          `json:"id"`
	Name   string          `json:"name"`
	Series string          `json:"series"`
	Price  int64           `json:"price"`
	Params json.RawMessage `json:"params" gorm:"type:json"`
	Cover  string          `json:"cover"`
	Status string          `json:"status"`
	Sort   int             `json:"sort"`
}

type BikeSummary struct {
	ID     uint64 `json:"id"`
	Name   string `json:"name"`
	Series string `json:"series"`
	Price  int64  `json:"price"`
	Cover  string `json:"cover"`
}

type bikeImage struct {
	ID     uint64 `json:"id"`
	BikeID uint64 `json:"-"`
	URL    string `json:"url"`
	Type   string `json:"type"`
	Sort   int    `json:"sort"`
}

type bikeFilter struct {
	pageQuery
	MinPrice *int64 `form:"minPrice" binding:"omitempty,min=0"`
	MaxPrice *int64 `form:"maxPrice" binding:"omitempty,min=0"`
	Series   string `form:"series" binding:"max=80"`
	Status   string `form:"status" binding:"omitempty,oneof=draft published offline"`
}

type bikeInput struct {
	Name   string            `json:"name" binding:"required,max=120"`
	Series string            `json:"series" binding:"required,max=80"`
	Price  *int64            `json:"price" binding:"required,min=0,max=99999999999"`
	Params map[string]string `json:"params" binding:"required,min=1,max=30"`
	Cover  string            `json:"cover" binding:"required,max=500"`
	Status string            `json:"status" binding:"required,oneof=draft published offline"`
	Sort   int               `json:"sort" binding:"min=0,max=1000000"`
	Images []imageInput      `json:"images" binding:"max=20,dive"`
}

type imageInput struct {
	URL  string `json:"url" binding:"required,max=500"`
	Type string `json:"type" binding:"required,oneof=cover detail"`
	Sort int    `json:"sort" binding:"min=0,max=1000000"`
}

func (s server) listBikes(c *gin.Context)      { s.bikeList(c, false) }
func (s server) adminListBikes(c *gin.Context) { s.bikeList(c, true) }
func (s server) getBike(c *gin.Context)        { s.bikeDetail(c, false) }
func (s server) adminGetBike(c *gin.Context)   { s.bikeDetail(c, true) }

func (s server) bikeList(c *gin.Context, admin bool) {
	var filter bikeFilter
	if err := c.ShouldBindQuery(&filter); err != nil {
		invalid(c, "分页或车型筛选参数无效")
		return
	}
	if filter.MinPrice != nil && filter.MaxPrice != nil && *filter.MinPrice > *filter.MaxPrice {
		invalid(c, "最低价不能高于最高价")
		return
	}
	query := s.db.WithContext(c.Request.Context()).Table("bike").Where("deleted_at IS NULL")
	if !admin {
		query = query.Where("status = ?", published)
	} else if filter.Status != "" {
		query = query.Where("status = ?", filter.Status)
	}
	if strings.TrimSpace(filter.Keyword) != "" {
		query = query.Where("name LIKE ? ESCAPE '!'", likePattern(filter.Keyword))
	}
	if filter.Series != "" {
		query = query.Where("series = ?", filter.Series)
	}
	if filter.MinPrice != nil {
		query = query.Where("price >= ?", *filter.MinPrice)
	}
	if filter.MaxPrice != nil {
		query = query.Where("price <= ?", *filter.MaxPrice)
	}
	if admin {
		page, err := loadPage[bike](query, filter.pageQuery, "id, name, series, price, params, cover, status, sort", "sort ASC, id ASC")
		if err != nil {
			internalError(c, err)
			return
		}
		ok(c, page)
		return
	}
	page, err := loadPage[BikeSummary](query, filter.pageQuery, "id, name, series, price, cover", "sort ASC, id ASC")
	if err != nil {
		internalError(c, err)
		return
	}
	for i := range page.List {
		if !s.signImage(c, &page.List[i].Cover) {
			return
		}
	}
	ok(c, page)
}

func (s server) bikeDetail(c *gin.Context, admin bool) {
	id, valid := resourceID(c)
	if !valid {
		return
	}
	db := s.db.WithContext(c.Request.Context())
	query := db.Table("bike").Where("id = ? AND deleted_at IS NULL", id)
	if !admin {
		query = query.Where("status = ?", published)
	}
	var item bike
	var images = make([]bikeImage, 0)
	if err := query.Take(&item).Error; err != nil {
		notFound(c, err, "车型不存在或已下架")
		return
	}
	if err := db.Table("bike_image").Where("bike_id = ?", id).Order("sort ASC, id ASC").Find(&images).Error; err != nil {
		internalError(c, err)
		return
	}
	if admin {
		ok(c, struct {
			bike
			Images []bikeImage `json:"images"`
		}{item, images})
		return
	}
	if !s.signImage(c, &item.Cover) {
		return
	}
	for i := range images {
		if !s.signImage(c, &images[i].URL) {
			return
		}
	}
	var isFavorited bool
	if user := currentAppUser(c); user.ID != 0 {
		var count int64
		if err := db.Table("favorite").Where("user_id = ? AND bike_id = ?", user.ID, id).Count(&count).Error; err != nil {
			internalError(c, err)
			return
		}
		isFavorited = count != 0
	}
	ok(c, struct {
		BikeSummary
		Params       json.RawMessage `json:"params"`
		Images       []bikeImage     `json:"images"`
		ContactPhone string          `json:"contactPhone"`
		IsFavorited  bool            `json:"isFavorited"`
	}{BikeSummary{ID: item.ID, Name: item.Name, Series: item.Series, Price: item.Price, Cover: item.Cover},
		item.Params, images, s.contactPhone, isFavorited})
}

func (s server) createBike(c *gin.Context) { s.saveBike(c, 0) }

func (s server) updateBike(c *gin.Context) {
	if id, valid := resourceID(c); valid {
		s.saveBike(c, id)
	}
}

func (s server) saveBike(c *gin.Context, id uint64) {
	var input bikeInput
	if !bindJSON(c, &input) {
		return
	}
	if !input.valid() {
		invalid(c, "车型名称、车系、参数或图片地址无效")
		return
	}
	params, err := json.Marshal(input.Params)
	if err != nil {
		internalError(c, err)
		return
	}
	item := bike{
		ID: id, Name: strings.TrimSpace(input.Name), Series: strings.TrimSpace(input.Series),
		Price: *input.Price, Params: params, Cover: input.Cover, Status: input.Status, Sort: input.Sort,
	}
	err = s.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if id == 0 {
			if err := tx.Table("bike").Create(&item).Error; err != nil {
				return err
			}
		} else {
			var current bike
			record := tx.Table("bike").Where("id = ? AND deleted_at IS NULL", id)
			if err := record.Session(&gorm.Session{}).Clauses(clause.Locking{Strength: "UPDATE"}).Take(&current).Error; err != nil {
				return err
			}
			if err := record.Select("name", "series", "price", "params", "cover", "status", "sort").Updates(&item).Error; err != nil {
				return err
			}
			if err := tx.Table("bike_image").Where("bike_id = ?", id).Delete(&bikeImage{}).Error; err != nil {
				return err
			}
		}
		images := make([]bikeImage, 0, len(input.Images))
		for _, image := range input.Images {
			images = append(images, bikeImage{BikeID: item.ID, URL: image.URL, Type: image.Type, Sort: image.Sort})
		}
		if len(images) > 0 {
			return tx.Table("bike_image").Create(&images).Error
		}
		return nil
	})
	if err != nil {
		notFound(c, err, "车型不存在")
		return
	}
	ok(c, gin.H{"id": item.ID})
}

func (input bikeInput) valid() bool {
	if strings.TrimSpace(input.Name) == "" || strings.TrimSpace(input.Series) == "" || !assetURL(input.Cover) {
		return false
	}
	for key, value := range input.Params {
		if strings.TrimSpace(key) == "" || strings.TrimSpace(value) == "" || len(key) > 150 || len(value) > 600 {
			return false
		}
	}
	for _, image := range input.Images {
		if !assetURL(image.URL) {
			return false
		}
	}
	return true
}

func imageURL(raw string) bool {
	parsed, err := url.Parse(raw)
	return err == nil && parsed.Scheme == "https" && parsed.Hostname() != "" && parsed.User == nil
}

func (s server) deleteBike(c *gin.Context) {
	id, valid := resourceID(c)
	if !valid {
		return
	}
	result := s.db.WithContext(c.Request.Context()).Table("bike").
		Where("id = ? AND deleted_at IS NULL", id).
		Updates(map[string]any{"deleted_at": gorm.Expr("CURRENT_TIMESTAMP(3)"), "status": "offline"})
	if result.Error != nil {
		internalError(c, result.Error)
		return
	}
	if result.RowsAffected == 0 {
		fail(c, http.StatusNotFound, 404, "车型不存在")
		return
	}
	ok(c, gin.H{"id": id})
}

type homeItem struct {
	ID      uint64  `json:"id"`
	Title   string  `json:"title"`
	Image   string  `json:"image"`
	Summary string  `json:"summary,omitempty"`
	BikeID  *uint64 `json:"bikeId,omitempty"`
}

func (s server) home(c *gin.Context) {
	db := s.db.WithContext(c.Request.Context())
	banners := make([]homeItem, 0)
	news := make([]homeItem, 0)
	for _, query := range []struct {
		table   string
		columns string
		result  *[]homeItem
	}{
		{"banner", "item.id, item.title, item.image, bike.id AS bike_id", &banners},
		{"news", "item.id, item.title, item.image, item.summary, bike.id AS bike_id", &news},
	} {
		err := db.Table(query.table+" AS item").Select(query.columns).
			Joins("LEFT JOIN bike ON bike.id = item.bike_id AND bike.status = ? AND bike.deleted_at IS NULL", published).
			Where("item.status = ? AND (item.bike_id IS NULL OR bike.id IS NOT NULL)", published).
			Order("item.sort ASC, item.id ASC").Find(query.result).Error
		if err != nil {
			internalError(c, err)
			return
		}
		for i := range *query.result {
			if !s.signImage(c, &(*query.result)[i].Image) {
				return
			}
		}
	}
	ok(c, gin.H{"banners": banners, "news": news})
}
