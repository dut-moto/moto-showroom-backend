package api

import (
	"embed"
	"io/fs"
	"net/http"

	"github.com/gin-gonic/gin"
)

//go:embed adminweb/*
var adminAssets embed.FS

func mountAdminWeb(router *gin.Engine) {
	assets, err := fs.Sub(adminAssets, "adminweb")
	if err != nil {
		panic(err)
	}
	files := http.StripPrefix("/admin", http.FileServer(http.FS(assets)))
	router.GET("/admin/*path", func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Content-Security-Policy", "default-src 'self'; form-action 'self'; frame-ancestors 'none'")
		files.ServeHTTP(c.Writer, c.Request)
	})
}
