package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestOSSImageResponses(t *testing.T) {
	store, err := NewOSSImages("test-bucket", "cn-hongkong", "test-id", "test-secret")
	if err != nil {
		t.Fatal(err)
	}
	original := "/media/" + strings.Repeat("A", 26) + ".jpg"
	s := server{ossImages: store}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, original, nil)
	c.Params = gin.Params{{Key: "name", Value: strings.TrimPrefix(original, "/media/")}}
	s.serveImage(c)
	target, err := url.Parse(w.Header().Get("Location"))
	if err != nil || w.Code != http.StatusFound || target.Scheme != "https" ||
		target.Host != "test-bucket.oss-cn-hongkong.aliyuncs.com" ||
		target.Path != "/motoshowroom/"+strings.TrimPrefix(original, "/media/") ||
		target.Query().Get("x-oss-signature") == "" || w.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("expected a temporary redirect to the signed OSS object")
	}
	for _, item := range []struct {
		server server
		path   string
	}{
		{server{}, original}, {s, "https://example.com/bike.jpg"},
	} {
		path := item.path
		if !item.server.signImage(c, &path) || path != item.path {
			t.Fatal("unexpected change to an unmanaged image reference")
		}
	}
	if _, err := NewOSSImages("", "cn-hongkong", "test-id", "test-secret"); err == nil {
		t.Fatal("partial OSS configuration should fail on startup")
	}
}

func TestSharedDisplayLinks(t *testing.T) {
	root := t.TempDir()
	store, err := NewOSSImages("test-bucket", "cn-hongkong", "id", "secret")
	if err != nil {
		t.Fatal(err)
	}
	name := strings.Repeat("A", 26) + ".jpg"
	now := time.Now().UTC().Truncate(3 * time.Hour)
	first, err := store.displayURL(t.Context(), root, name, now)
	if err != nil {
		t.Fatal(err)
	}
	signed, err := url.Parse(first)
	if err != nil {
		t.Fatal(err)
	}
	q := signed.Query()
	if q.Get("x-oss-process") == "" || q.Get("response-cache-control") != "private" ||
		q.Get("response-expires") != now.Add(imageURLLifetime).Format(http.TimeFormat) {
		t.Fatal("missing display transform or cache policy")
	}
	// Separate stores use the same shared volume, including after a restart.
	other, _ := NewOSSImages("test-bucket", "cn-hongkong", "id", "secret")
	second, err := other.displayURL(t.Context(), root, name, now.Add(2*time.Hour))
	if err != nil || second != first {
		t.Fatal("display URL changed within a window")
	}
	next, err := other.displayURL(t.Context(), root, name, now.Add(3*time.Hour))
	if err != nil || next == first {
		t.Fatal("display URL did not rotate")
	}
}

func TestConcurrentImageLinkPublication(t *testing.T) {
	root := t.TempDir()
	window := time.Now().UTC().Truncate(3 * time.Hour)
	dir := filepath.Join(root, window.Format("20060102T150405Z"))
	path := filepath.Join(dir, "image")
	results := make(chan string, 16)
	for i := 0; i < cap(results); i++ {
		go func() {
			value, err := publishImageLink(root, dir, path, fmt.Sprint(i), window)
			if err != nil {
				t.Errorf("publish: %v", err)
			}
			results <- value
		}()
	}
	winner := <-results
	for i := 1; i < cap(results); i++ {
		if value := <-results; value != winner {
			t.Errorf("read competing link %q", value)
		}
	}
}
