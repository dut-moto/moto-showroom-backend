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
	db            *gorm.DB
	contactPhone  string
	mediaDir      string
	cosImages     *COSImages
	ossImages     *OSSImages
	analysis      AnalysisConfig
	advisor       AdvisorConfig
	advisorLimits *advisorLimiter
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

type Options struct {
	MediaDir  string
	COSImages *COSImages
	OSSImages *OSSImages
	Analysis  AnalysisConfig
	Advisor   AdvisorConfig
}

func New(db *gorm.DB, contactPhone string, options ...Options) http.Handler {
	s := server{db: db, contactPhone: contactPhone, advisorLimits: &advisorLimiter{}}
	if len(options) > 0 {
		s.mediaDir = options[0].MediaDir
		s.cosImages = options[0].COSImages
		s.ossImages = options[0].OSSImages
		s.analysis = options[0].Analysis
		s.advisor = options[0].Advisor
	}
	router := gin.New()
	router.Use(gin.Recovery())
	router.HandleMethodNotAllowed = true
	router.NoRoute(func(c *gin.Context) { fail(c, http.StatusNotFound, 404, "接口不存在") })
	router.NoMethod(func(c *gin.Context) { fail(c, http.StatusMethodNotAllowed, 405, "请求方法不支持") })
	router.GET("/healthz", s.health)
	router.GET("/media/:name", s.serveImage)
	mountAdminWeb(router)

	app := router.Group("/api/v1/app")
	app.GET("/home", s.home)
	app.GET("/bikes", s.listBikes)
	app.GET("/bikes/:id", s.appAuth(false), s.getBike)
	app.GET("/activities", s.appAuth(false), s.activities(false))
	app.GET("/activities/:id", s.appAuth(false), s.activityDetail(false))
	app.POST("/auth/register", s.appRegister)
	app.POST("/auth/login", s.appLogin)
	appAuth := app.Group("", s.appAuth(true))
	appAuth.GET("/me", s.appMe)
	appAuth.POST("/advisor/chat", s.advisorChat)
	appAuth.POST("/auth/logout", s.appLogout)
	appAuth.POST("/favorites", s.addFavorite)
	appAuth.DELETE("/favorites/:id", s.removeFavorite)
	appAuth.GET("/me/favorites", s.listFavorites)
	appAuth.POST("/activities/:id/signups", s.signUp)
	appAuth.DELETE("/activities/:id/signups", s.cancelSignup)
	appAuth.GET("/me/signups", s.mySignups)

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
	s.registerContent(admin, "/banners", "banner")
	s.registerContent(admin, "/news", "news")
	admin.GET("/activities", s.activities(true))
	admin.POST("/activities", s.saveActivity(false))
	admin.GET("/activities/:id", s.activityDetail(true))
	admin.PUT("/activities/:id", s.saveActivity(true))
	admin.GET("/activities/:id/signups", s.adminSignups(false))
	admin.GET("/activities/:id/signups/export", requireAdministrator, s.adminSignups(true))
	admin.POST("/media/images", s.uploadImage)
	admin.GET("/analytics/overview", s.analyticsOverview)
	admin.POST("/analytics/insights", s.analyticsInsights)

	privileged := admin.Group("", requireAdministrator)
	privileged.GET("/users", s.adminUsers)
	privileged.PUT("/users/:id/status", s.setUserStatus)
	privileged.GET("/accounts", s.adminAccounts)
	privileged.GET("/accounts/:id", s.adminAccountDetail)
	privileged.POST("/accounts", s.saveAdminAccount(false))
	privileged.PUT("/accounts/:id", s.saveAdminAccount(true))
	privileged.GET("/roles", func(c *gin.Context) { ok(c, []string{"admin", "operator"}) })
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
