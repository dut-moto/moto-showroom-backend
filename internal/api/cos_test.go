package api

import (
	"context"
	"fmt"
	"hash/crc64"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/tencentyun/cos-go-sdk-v5"
)

type cosTestTransport func(*http.Request) (*http.Response, error)

func (transport cosTestTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func TestCOSUpload(t *testing.T) {
	const name = "image.png"
	const data = "test image content"
	t.Run("configuration", func(t *testing.T) {
		store, err := NewCOSImages("", "", "")
		if store != nil || err != nil {
			t.Fatal("empty configuration should use local storage")
		}
		if _, err := NewCOSImages("http://example.com", "id", "secret"); err == nil {
			t.Fatal("insecure configuration accepted")
		}
	})

	const bucketURL = "https://bucket.example.com"
	endpoint, err := url.Parse(bucketURL)
	if err != nil {
		t.Fatal(err)
	}
	var received bool
	transport := cosTestTransport(func(request *http.Request) (*http.Response, error) {
		defer request.Body.Close()
		body, err := io.ReadAll(request.Body)
		if err != nil || request.Method != "PUT" || request.URL.Path != "/motoshowroom/"+name ||
			request.Header.Get("Content-Type") != "image/png" || string(body) != data ||
			!strings.Contains(request.Header.Get("Authorization"), "q-ak=example-test-id") {
			return nil, fmt.Errorf("unexpected COS upload request")
		}
		received = true
		headers := make(http.Header)
		headers.Set("x-cos-hash-crc64ecma", strconv.FormatUint(crc64.Checksum(body, crc64.MakeTable(crc64.ECMA)), 10))
		return &http.Response{StatusCode: http.StatusOK, Header: headers,
			Body: io.NopCloser(strings.NewReader("")), Request: request}, nil
	})
	store := COSImages{
		client: cos.NewClient(&cos.BaseURL{BucketURL: endpoint}, &http.Client{
			Transport: &cos.AuthorizationTransport{SecretID: "example-test-id", SecretKey: "example-test-key", Transport: transport},
		}),
	}
	imageURL, err := store.put(context.Background(), name, "image/png", int64(len(data)), strings.NewReader(data))
	if err != nil || !received || imageURL != bucketURL+"/motoshowroom/"+name {
		t.Fatalf("unexpected COS result %q: %v", imageURL, err)
	}
}
