package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type favorite struct {
	UserID uint64
	BikeID uint64
}

type favoriteItem struct {
	BikeSummary
	Available bool `json:"available"`
}

func (s server) addFavorite(c *gin.Context) {
	var input struct {
		BikeID uint64 `json:"bikeId" binding:"required"`
	}
	if !bindJSON(c, &input) {
		return
	}
	user := currentAppUser(c)
	err := s.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if _, err := lockActiveUser(tx, user.ID); err != nil {
			return err
		}
		var item bike
		if err := tx.Table("bike").Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND deleted_at IS NULL AND status = ?", input.BikeID, published).
			Select("id").Take(&item).Error; err != nil {
			return err
		}
		return tx.Table("favorite").Clauses(clause.OnConflict{DoNothing: true}).
			Create(&favorite{UserID: user.ID, BikeID: input.BikeID}).Error
	})
	if err != nil {
		appWriteError(c, err, "车型不存在或已下架")
		return
	}
	ok(c, gin.H{"bikeId": input.BikeID, "isFavorited": true})
}

func (s server) removeFavorite(c *gin.Context) {
	id, valid := resourceID(c)
	if !valid {
		return
	}
	user := currentAppUser(c)
	err := s.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if _, err := lockActiveUser(tx, user.ID); err != nil {
			return err
		}
		return tx.Table("favorite").Where("user_id = ? AND bike_id = ?", user.ID, id).Delete(&favorite{}).Error
	})
	if err != nil {
		appWriteError(c, err, "收藏不存在")
		return
	}
	ok(c, gin.H{"bikeId": id, "isFavorited": false})
}

func (s server) listFavorites(c *gin.Context) {
	var paging pageQuery
	if err := c.ShouldBindQuery(&paging); err != nil {
		invalid(c, "分页参数无效")
		return
	}
	db := s.db.WithContext(c.Request.Context()).Table("favorite AS f").
		Joins("JOIN bike AS b ON b.id = f.bike_id").Where("f.user_id = ?", currentAppUser(c).ID)
	if paging.Keyword != "" {
		db = db.Where("b.name LIKE ? ESCAPE '!'", likePattern(paging.Keyword))
	}
	result, err := loadPage[favoriteItem](db, paging,
		"b.id, b.name, b.series, b.price, b.cover, (b.status = 'published' AND b.deleted_at IS NULL) AS available", "f.created_at DESC, f.id DESC")
	if err != nil {
		internalError(c, err)
		return
	}
	for i := range result.List {
		if !s.signImage(c, &result.List[i].Cover) {
			return
		}
	}
	ok(c, result)
}

func loadPage[T any](db *gorm.DB, paging pageQuery, columns, order string) (pageResult[T], error) {
	page := pageResult[T]{List: make([]T, 0), Page: paging.Page, PageSize: paging.PageSize}
	if err := db.Session(&gorm.Session{}).Count(&page.Total).Error; err != nil {
		return page, err
	}
	err := db.Select(columns).Order(order).Offset(paging.offset()).Limit(paging.PageSize).Find(&page.List).Error
	return page, err
}

func conflict(c *gin.Context, code int, message string) {
	fail(c, http.StatusConflict, code, message)
}
