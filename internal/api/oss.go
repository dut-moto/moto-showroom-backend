package api

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/aliyun/alibabacloud-oss-go-sdk-v2/oss"
	"github.com/aliyun/alibabacloud-oss-go-sdk-v2/oss/credentials"
	"github.com/gin-gonic/gin"
)

const ossPrefix = "motoshowroom/"
const imageURLLifetime = 6 * time.Hour

type OSSImages struct {
	client         *oss.Client
	bucket         string
	cacheNamespace string
	warnCache      sync.Once
}

var bucketName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,61}[a-z0-9]$`)
var regionID = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)+$`)

func NewOSSImages(bucket, region, id, secret string) (*OSSImages, error) {
	if bucket == "" && region == "" && id == "" && secret == "" {
		return nil, nil
	}
	if !bucketName.MatchString(bucket) || !regionID.MatchString(region) || id == "" || secret == "" {
		return nil, errors.New("set OSS_BUCKET, OSS_REGION, OSS_ACCESS_KEY_ID and OSS_ACCESS_KEY_SECRET together")
	}
	cfg := oss.LoadDefaultConfig().WithRegion(region).
		WithCredentialsProvider(credentials.NewStaticCredentialsProvider(id, secret))
	namespace := sha256.Sum256([]byte(strings.Join([]string{region, bucket, id, secret}, "\x00")))
	return &OSSImages{client: oss.NewClient(cfg), bucket: bucket, cacheNamespace: fmt.Sprintf("%x", namespace)}, nil
}

func (store *OSSImages) put(ctx context.Context, name, contentType string, size int64, source io.Reader) error {
	_, err := store.client.PutObject(ctx, &oss.PutObjectRequest{
		Bucket: &store.bucket, Key: oss.Ptr(ossPrefix + name), Body: source,
		ContentType: &contentType, ContentLength: &size, ForbidOverwrite: oss.Ptr("true"),
	})
	return err
}

// Both Go instances share mediaDir. Publish a complete URL once per image and
// window so clients use the same HTTP cache key regardless of the upstream.
func (store *OSSImages) displayURL(ctx context.Context, mediaDir, name string, now time.Time) (string, error) {
	window := now.UTC().Truncate(imageURLLifetime / 2)
	process := "image/resize,m_lfit,w_1080,h_1080,limit_1"
	if strings.HasSuffix(name, ".jpg") {
		process += "/quality,q_78"
	}
	req := &oss.GetObjectRequest{
		Bucket: &store.bucket, Key: oss.Ptr(ossPrefix + name), Process: &process,
		ResponseCacheControl: oss.Ptr("private"),
		ResponseExpires:      oss.Ptr(window.Add(imageURLLifetime).Format(http.TimeFormat)),
	}
	// Include the transform and credentials so a configuration change takes effect immediately.
	digest := sha256.Sum256([]byte(store.cacheNamespace + "\n" + process + "\n" + name))
	root := filepath.Join(mediaDir, ".oss-display-links")
	dir := filepath.Join(root, window.Format("20060102T150405Z"))
	path := filepath.Join(dir, fmt.Sprintf("%x", digest))
	if mediaDir != "" {
		if link, err := os.ReadFile(path); err == nil {
			return string(link), nil
		}
	}
	result, err := store.client.Presign(ctx, req, oss.PresignExpires(imageURLLifetime))
	if err != nil {
		return "", err
	}
	if mediaDir == "" {
		return result.URL, nil
	}
	link, err := publishImageLink(root, dir, path, result.URL, window)
	if err != nil {
		store.warnCache.Do(func() { log.Printf("OSS display link cache unavailable: %v", err) })
		return result.URL, nil
	}
	return link, nil
}

func publishImageLink(root, dir, path, link string, window time.Time) (string, error) {
	if err := os.MkdirAll(root, 0700); err != nil {
		return "", err
	}
	if err := os.Mkdir(dir, 0700); err == nil {
		dirs, _ := os.ReadDir(root)
		for _, entry := range dirs {
			stamp, err := time.Parse("20060102T150405Z", entry.Name())
			if err == nil && entry.IsDir() && !stamp.Add(imageURLLifetime).After(window) {
				_ = os.RemoveAll(filepath.Join(root, entry.Name()))
			}
		}
	} else if !errors.Is(err, os.ErrExist) {
		return "", err
	}
	f, err := os.CreateTemp(dir, ".pending-")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	_, writeErr := f.WriteString(link)
	closeErr := f.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return "", err
	}
	if err := os.Link(f.Name(), path); err == nil {
		return link, nil
	} else if !errors.Is(err, os.ErrExist) {
		return "", err
	}
	winner, err := os.ReadFile(path)
	return string(winner), err
}

func (s server) signImage(c *gin.Context, path *string) bool {
	if s.ossImages == nil || !localAsset.MatchString(*path) {
		return true
	}
	link, err := s.ossImages.displayURL(c.Request.Context(), s.mediaDir, strings.TrimPrefix(*path, "/media/"), time.Now())
	if err != nil {
		fail(c, http.StatusBadGateway, 500, "图片签名暂不可用")
		return false
	}
	*path = link
	c.Header("Cache-Control", "private, no-store")
	return true
}

func (store *OSSImages) redirectOriginal(c *gin.Context, name string) {
	result, err := store.client.Presign(c.Request.Context(), &oss.GetObjectRequest{Bucket: &store.bucket, Key: oss.Ptr(ossPrefix + name)}, oss.PresignExpires(imageURLLifetime))
	if err != nil {
		fail(c, http.StatusBadGateway, 500, "图片签名暂不可用")
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.Redirect(http.StatusFound, result.URL)
}
