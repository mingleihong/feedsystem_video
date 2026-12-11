package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"feedsystem_video_go/internal/config"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

type R2 struct {
	client    *s3.Client
	presigner *s3.PresignClient
	bucket    string
	publicURL string
}

type Part struct {
	Number int
	Size   int64
	ETag   string
}

var ErrUploadNotFound = errors.New("multipart upload not found")

func NewR2(cfg config.R2Config) (*R2, error) {
	fields := []struct {
		name  string
		value *string
	}{
		{"R2_ENDPOINT", &cfg.Endpoint},
		{"R2_BUCKET", &cfg.Bucket},
		{"R2_ACCESS_KEY_ID", &cfg.AccessKeyID},
		{"R2_SECRET_ACCESS_KEY", &cfg.SecretAccessKey},
		{"R2_PUBLIC_URL", &cfg.PublicURL},
	}
	var missing []string
	for _, field := range fields {
		*field.value = strings.TrimSpace(*field.value)
		if *field.value == "" {
			missing = append(missing, field.name)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("missing %s", strings.Join(missing, ", "))
	}

	endpoint, err := httpsURL(cfg.Endpoint)
	if err != nil || (endpoint.Path != "" && endpoint.Path != "/") {
		return nil, errors.New("R2_ENDPOINT must be the HTTPS S3 endpoint for the account")
	}
	publicAddress := cfg.PublicURL
	if !strings.Contains(publicAddress, "://") {
		publicAddress = "https://" + publicAddress
	}
	publicURL, err := httpsURL(publicAddress)
	if err != nil {
		return nil, errors.New("R2_PUBLIC_URL must be an HTTPS URL or a hostname")
	}

	credentials := aws.Credentials{
		AccessKeyID:     cfg.AccessKeyID,
		SecretAccessKey: cfg.SecretAccessKey,
		Source:          "R2 configuration",
	}
	client := s3.New(s3.Options{
		Region:                     "auto",
		BaseEndpoint:               aws.String(strings.TrimRight(endpoint.String(), "/")),
		UsePathStyle:               true,
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
		HTTPClient:                 &http.Client{Timeout: 45 * time.Second},
		Credentials: aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
			return credentials, nil
		}),
	})
	return &R2{
		client:    client,
		presigner: s3.NewPresignClient(client),
		bucket:    cfg.Bucket,
		publicURL: strings.TrimRight(publicURL.String(), "/"),
	}, nil
}

func httpsURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, errors.New("invalid HTTPS URL")
	}
	return u, nil
}

func (r *R2) PublicURL(key string) string {
	// Application-generated keys only contain URL-safe characters and slashes.
	return r.publicURL + "/" + key
}

func (r *R2) PutObject(ctx context.Context, key string, body io.Reader, size int64, contentType string) error {
	_, err := r.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(r.bucket),
		Key:           aws.String(key),
		Body:          body,
		ContentLength: aws.Int64(size),
		ContentType:   aws.String(contentType),
	})
	return err
}

func (r *R2) CreateVideoUpload(ctx context.Context, key string) (string, error) {
	result, err := r.client.CreateMultipartUpload(ctx, &s3.CreateMultipartUploadInput{
		Bucket:      aws.String(r.bucket),
		Key:         aws.String(key),
		ContentType: aws.String("video/mp4"),
	}, func(options *s3.Options) {
		// A retry after a lost response could create a second multipart upload.
		options.Retryer = aws.NopRetryer{}
	})
	if err != nil {
		return "", err
	}
	if aws.ToString(result.UploadId) == "" {
		return "", errors.New("R2 did not return an upload ID")
	}
	return *result.UploadId, nil
}

func (r *R2) PresignPart(ctx context.Context, key, uploadID string, number int, size int64, contentMD5 string) (string, error) {
	request, err := r.presigner.PresignUploadPart(ctx, &s3.UploadPartInput{
		Bucket:        aws.String(r.bucket),
		Key:           aws.String(key),
		UploadId:      aws.String(uploadID),
		PartNumber:    aws.Int32(int32(number)),
		ContentLength: aws.Int64(size),
		ContentMD5:    aws.String(contentMD5),
	}, s3.WithPresignExpires(15*time.Minute))
	if err != nil {
		return "", err
	}
	return request.URL, nil
}

func (r *R2) ListParts(ctx context.Context, key, uploadID string) ([]Part, error) {
	pages := s3.NewListPartsPaginator(r.client, &s3.ListPartsInput{
		Bucket:   aws.String(r.bucket),
		Key:      aws.String(key),
		UploadId: aws.String(uploadID),
	})
	var parts []Part
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			var apiErr smithy.APIError
			if errors.As(err, &apiErr) && apiErr.ErrorCode() == "NoSuchUpload" {
				return nil, ErrUploadNotFound
			}
			return nil, err
		}
		for _, part := range page.Parts {
			parts = append(parts, Part{
				Number: int(aws.ToInt32(part.PartNumber)),
				Size:   aws.ToInt64(part.Size),
				ETag:   aws.ToString(part.ETag),
			})
		}
	}
	return parts, nil
}

func (r *R2) CompleteUpload(ctx context.Context, key, uploadID string, parts []Part) error {
	completed := make([]types.CompletedPart, 0, len(parts))
	for _, part := range parts {
		completed = append(completed, types.CompletedPart{
			PartNumber: aws.Int32(int32(part.Number)),
			ETag:       aws.String(part.ETag),
		})
	}
	_, err := r.client.CompleteMultipartUpload(ctx, &s3.CompleteMultipartUploadInput{
		Bucket:          aws.String(r.bucket),
		Key:             aws.String(key),
		UploadId:        aws.String(uploadID),
		MultipartUpload: &types.CompletedMultipartUpload{Parts: completed},
	})
	return err
}

func (r *R2) ObjectSize(ctx context.Context, key string) (int64, error) {
	result, err := r.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(r.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		var responseErr *smithyhttp.ResponseError
		if errors.As(err, &responseErr) && responseErr.HTTPStatusCode() == http.StatusNotFound {
			return 0, ErrUploadNotFound
		}
		return 0, err
	}
	return aws.ToInt64(result.ContentLength), nil
}

func (r *R2) AbortUpload(ctx context.Context, key, uploadID string) error {
	_, err := r.client.AbortMultipartUpload(ctx, &s3.AbortMultipartUploadInput{
		Bucket:   aws.String(r.bucket),
		Key:      aws.String(key),
		UploadId: aws.String(uploadID),
	})
	return err
}
