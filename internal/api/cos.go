package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/tencentyun/cos-go-sdk-v5"
)

type COSImages struct {
	client *cos.Client
}

func NewCOSImages(bucket, secretID, secretKey string) (*COSImages, error) {
	if bucket == "" && secretID == "" && secretKey == "" {
		return nil, nil
	}
	endpoint, err := url.Parse(bucket)
	if err != nil || !imageURL(bucket) || (endpoint.Path != "" && endpoint.Path != "/") ||
		endpoint.RawQuery != "" || endpoint.Fragment != "" || secretID == "" || secretKey == "" {
		return nil, errors.New("COS_BUCKET_URL must be an HTTPS bucket origin and both COS secrets are required")
	}
	client := cos.NewClient(&cos.BaseURL{BucketURL: endpoint}, &http.Client{
		Timeout: 9 * time.Second,
		Transport: &cos.AuthorizationTransport{
			SecretID: secretID, SecretKey: secretKey,
		},
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	})
	return &COSImages{client: client}, nil
}

func (store *COSImages) put(ctx context.Context, key, contentType string, size int64, source io.Reader) (string, error) {
	key = "motoshowroom/" + key
	options := &cos.ObjectPutOptions{
		ObjectPutHeaderOptions: &cos.ObjectPutHeaderOptions{
			ContentLength: size, ContentType: contentType, CacheControl: "public, max-age=86400",
		},
	}
	if _, err := store.client.Object.Put(ctx, key, source, options); err != nil {
		return "", err
	}
	return store.client.Object.GetObjectURL(key).String(), nil
}
