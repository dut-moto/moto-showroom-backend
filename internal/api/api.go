package api

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type server struct {
	db           *gorm.DB
	contactPhone string
}

type pageQuery struct {
	Page     int    `form:"page,default=1" binding:"min=1,max=1000000"`
	PageSize int    `form:"pageSize,default=10" binding:"min=1,max=100"`
	Keyword  string `form:"keyword" binding:"max=100"`
}

type pageResult[T any] struct {
	List     []T   `json:"list"`
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"pageSize"`
}

func (p pageQuery) offset() int { return (p.Page - 1) * p.PageSize }

func New(db *gorm.DB, contactPhone string) http.Handler {
	s := server{db: db, contactPhone: contactPhone}
	router := gin.New()
	router.Use(gin.Recovery())
	router.HandleMethodNotAllowed = true
	router.NoRoute(func(c *gin.Context) { fail(c, http.StatusNotFound, 404, "接口不存在") })
	router.NoMethod(func(c *gin.Context) { fail(c, http.StatusMethodNotAllowed, 405, "请求方法不支持") })
	router.GET("/healthz", s.health)

	app := router.Group("/api/v1/app")
	app.GET("/home", s.home)
	app.GET("/bikes", s.listBikes)
	app.GET("/bikes/:id", s.getBike)

	admin := router.Group("/api/v1/admin")
	admin.POST("/auth/login", s.adminLogin)
	admin.Use(s.requireAdmin)
	admin.GET("/me", s.adminMe)
	admin.POST("/auth/logout", s.adminLogout)
	admin.GET("/bikes", s.adminListBikes)
	admin.GET("/bikes/:id", s.adminGetBike)
	admin.POST("/bikes", s.createBike)
	admin.PUT("/bikes/:id", s.updateBike)
	admin.DELETE("/bikes/:id", s.deleteBike)
	return router
}

func (s server) health(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), time.Second)
	defer cancel()
	pool, err := s.db.DB()
	if err != nil || pool.PingContext(ctx) != nil {
		fail(c, http.StatusServiceUnavailable, 500, "数据库暂不可用")
		return
	}
	ok(c, gin.H{"status": "ok"})
}

func ok(c *gin.Context, data any) {
	c.JSON(http.StatusOK, gin.H{"code": 0, "message": "ok", "data": data})
}

func fail(c *gin.Context, status, code int, message string) {
	c.AbortWithStatusJSON(status, gin.H{"code": code, "message": message, "data": nil})
}

func invalid(c *gin.Context, message string) {
	fail(c, http.StatusBadRequest, 1001, message)
}

func notFound(c *gin.Context, err error, message string) {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		fail(c, http.StatusNotFound, 404, message)
		return
	}
	internalError(c, err)
}

func internalError(c *gin.Context, err error) {
	log.Printf("%s %s: %v", c.Request.Method, c.FullPath(), err)
	fail(c, http.StatusInternalServerError, 500, "服务暂不可用")
}

func resourceID(c *gin.Context) (uint64, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		invalid(c, "资源 ID 无效")
		return 0, false
	}
	return id, true
}

func bindJSON(c *gin.Context, value any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	if err := c.ShouldBindJSON(value); err != nil {
		invalid(c, "请求参数缺失或格式无效")
		return false
	}
	return true
}

func likePattern(keyword string) string {
	escaped := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(strings.TrimSpace(keyword))
	return "%" + escaped + "%"
}
