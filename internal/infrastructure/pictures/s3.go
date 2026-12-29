package pictures

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"github.com/kipit-labs/kipitchat/internal/domain"
)

const (
	// answerTime is how long the bucket may take to start answering, callTime to take a file or remove one.
	answerTime = 15 * time.Second
	callTime   = 2 * time.Minute
)

// S3Config is where the bucket is.
type S3Config struct {
	// Endpoint is the S3 URL, e.g. http://garage:3900 or https://s3.example.com.
	Endpoint, Bucket, AccessKey, SecretKey, Region string
}

// s3 keeps the files in an S3-compatible bucket, private: browsers get them through kipitchat alone. A file is made in
// disk, where it is checked and cleaned, then moved to the bucket. Those disk has, kept before there was a bucket,
// stay there and are still served.
type s3 struct {
	disk   Dir
	cl     *minio.Client
	bucket string
}

// NewS3 is the store in c's bucket, over disk, with path-style URLs so Garage, RustFS and MinIO work without wildcard
// DNS. It doesn't connect: kipitchat starts without its bucket.
func NewS3(c S3Config, disk Dir) (domain.PictureStore, error) {
	u, err := url.Parse(c.Endpoint)
	if err != nil || u.Host == "" || u.User != nil || strings.Trim(u.Path, "/") != "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, errors.New("KIPITCHAT_S3_ENDPOINT must be an http(s) URL without a path")
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.ResponseHeaderTimeout = answerTime
	cl, err := minio.New(u.Host, &minio.Options{Creds: credentials.NewStaticV4(c.AccessKey, c.SecretKey, ""), Transport: tr,
		Secure: u.Scheme == "https", Region: c.Region, BucketLookup: minio.BucketLookupPath, MaxRetries: 3})
	if err != nil {
		return nil, err
	}
	return &s3{disk: disk, cl: cl, bucket: c.Bucket}, nil
}

func key(id string) string { return "pictures/" + id }

func (s *s3) Save(ctx context.Context, id string, r io.Reader) (domain.Picture, error) {
	p, err := s.disk.Save(ctx, id, r)
	if err != nil {
		return p, err
	}
	ctx, cancel := context.WithTimeout(ctx, callTime)
	defer cancel()
	_, err = s.cl.FPutObject(ctx, s.bucket, key(id), s.disk.path(id), minio.PutObjectOptions{ContentType: p.Type})
	return p, errors.Join(err, s.disk.Remove(ctx, id))
}

func (s *s3) Open(ctx context.Context, id string) (io.ReadSeekCloser, error) {
	if f, err := s.disk.Open(ctx, id); !errors.Is(err, domain.ErrNotFound) {
		return f, err
	}
	obj, err := s.cl.GetObject(ctx, s.bucket, key(id), minio.GetObjectOptions{})
	if err != nil {
		return nil, err
	}
	if _, err := obj.Stat(); err != nil { // GetObject itself asks for nothing yet
		_ = obj.Close()
		if minio.ToErrorResponse(err).Code == minio.NoSuchKey {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return obj, nil
}

func (s *s3) Remove(ctx context.Context, id string) error {
	ctx, cancel := context.WithTimeout(ctx, callTime)
	defer cancel()
	return errors.Join(s.disk.Remove(ctx, id), s.cl.RemoveObject(ctx, s.bucket, key(id), minio.RemoveObjectOptions{}))
}
