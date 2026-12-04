package api

import (
	"crypto/rand"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
)

const maxUploadBytes = 5 << 20

var localAsset = regexp.MustCompile(`^/media/[A-Z2-7]{26}\.(jpg|png)$`)

func assetURL(value string) bool {
	return imageURL(value) || localAsset.MatchString(value)
}

func (s server) serveImage(c *gin.Context) {
	path := c.Request.URL.Path
	if !localAsset.MatchString(path) {
		fail(c, http.StatusNotFound, 404, "图片不存在")
		return
	}
	if s.ossImages != nil {
		s.ossImages.redirectOriginal(c, c.Param("name"))
		return
	}
	if s.mediaDir == "" {
		fail(c, http.StatusNotFound, 404, "图片不存在")
		return
	}
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "public, max-age=86400")
	c.File(filepath.Join(s.mediaDir, c.Param("name")))
}

func (s server) uploadImage(c *gin.Context) {
	if s.mediaDir == "" && s.cosImages == nil && s.ossImages == nil {
		fail(c, http.StatusServiceUnavailable, 500, "图片存储尚未配置")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxUploadBytes+(64<<10))
	form, err := c.MultipartForm()
	if err != nil {
		invalid(c, "请上传 5 MB 内的 JPEG 或 PNG 图片")
		return
	}
	defer form.RemoveAll()
	files := form.File["file"]
	if len(files) != 1 || files[0].Size == 0 || files[0].Size > maxUploadBytes {
		invalid(c, "请上传一张 5 MB 内的 JPEG 或 PNG 图片")
		return
	}
	source, err := files[0].Open()
	if err != nil {
		internalError(c, err)
		return
	}
	defer source.Close()
	config, format, err := image.DecodeConfig(source)
	if err != nil || (format != "jpeg" && format != "png") ||
		config.Width < 1 || config.Height < 1 || int64(config.Width)*int64(config.Height) > 24_000_000 {
		invalid(c, "图片格式或尺寸无效，仅支持 JPEG 和 PNG")
		return
	}
	if _, err := source.Seek(0, io.SeekStart); err != nil {
		internalError(c, err)
		return
	}
	if _, _, err := image.Decode(source); err != nil {
		invalid(c, "无法解码图片，请重新选择文件")
		return
	}
	if _, err := source.Seek(0, io.SeekStart); err != nil {
		internalError(c, err)
		return
	}
	name := rand.Text() + "." + strings.ReplaceAll(format, "jpeg", "jpg")
	if s.ossImages != nil {
		if err := s.ossImages.put(c.Request.Context(), name, "image/"+format, files[0].Size, source); err != nil {
			fail(c, http.StatusBadGateway, 500, "对象存储暂不可用")
			return
		}
		ok(c, gin.H{"key": ossPrefix + name, "url": "/media/" + name})
		return
	}
	if s.cosImages != nil {
		url, err := s.cosImages.put(c.Request.Context(), name, "image/"+format, files[0].Size, source)
		if err != nil {
			fail(c, http.StatusBadGateway, 500, "对象存储暂不可用")
			return
		}
		ok(c, gin.H{"key": "motoshowroom/" + name, "url": url})
		return
	}
	if err := os.MkdirAll(s.mediaDir, 0750); err != nil {
		internalError(c, err)
		return
	}
	path := filepath.Join(s.mediaDir, name)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0640)
	if err != nil {
		internalError(c, err)
		return
	}
	_, err = io.Copy(file, source)
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		_ = os.Remove(path)
		internalError(c, fmt.Errorf("write image: %v / %v", err, closeErr))
		return
	}
	ok(c, gin.H{"key": name, "url": "/media/" + name})
}
