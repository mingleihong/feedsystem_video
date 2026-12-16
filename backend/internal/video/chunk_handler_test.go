package video

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"feedsystem_video_go/internal/config"
	rediscache "feedsystem_video_go/internal/middleware/redis"
	"feedsystem_video_go/internal/storage"

	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
)

const (
	firstMD5 = "c9d4bfa43445068130966f3cd67a3ad0"
	lastMD5  = "0cc175b9c0f1b6a831c399e269772661"
)

type multipartStorageStub struct {
	creates      int
	completes    int
	parts        []storage.Part
	completed    []storage.Part
	missing      bool
	loseResponse bool
	objectSize   int64
	signedSizes  map[int]int64
}

func (r *multipartStorageStub) CreateVideoUpload(context.Context, string) (string, error) {
	r.creates++
	r.missing = false
	return "r2-upload-id", nil
}

func (r *multipartStorageStub) PresignPart(_ context.Context, _, _ string, number int, size int64, _ string) (string, error) {
	r.signedSizes[number] = size
	return "https://s3.example.com/signed", nil
}

func (r *multipartStorageStub) ListParts(context.Context, string, string) ([]storage.Part, error) {
	if r.missing {
		return nil, storage.ErrUploadNotFound
	}
	return r.parts, nil
}

func (r *multipartStorageStub) CompleteUpload(_ context.Context, _, _ string, parts []storage.Part) error {
	r.completes++
	r.missing = true
	r.completed = parts
	for _, part := range parts {
		r.objectSize += part.Size
	}
	if r.loseResponse {
		return errors.New("response lost after completion")
	}
	return nil
}

func (r *multipartStorageStub) ObjectSize(context.Context, string) (int64, error) {
	if r.objectSize == 0 {
		return 0, storage.ErrUploadNotFound
	}
	return r.objectSize, nil
}

func (r *multipartStorageStub) AbortUpload(context.Context, string, string) error {
	return nil
}

func (r *multipartStorageStub) PublicURL(key string) string {
	return "https://media.example.com/" + key
}

func testChunkHandler(t *testing.T) (*ChunkUploadHandler, *multipartStorageStub) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	server := miniredis.RunT(t)
	client := rediscache.NewFromEnv(&config.RedisConfig{Host: server.Host(), Port: server.Server().Addr().Port})
	t.Cleanup(func() { _ = client.Close() })
	r2 := &multipartStorageStub{signedSizes: make(map[int]int64)}
	return &ChunkUploadHandler{cache: client, storage: r2}, r2
}

func uploadReq(t *testing.T, handler gin.HandlerFunc, account uint, input any, expected int) *httptest.ResponseRecorder {
	t.Helper()
	data, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(data))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("accountID", account)
	handler(c)
	if rec.Code != expected {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, expected, rec.Body.String())
	}
	return rec
}

func readUploadStatus(t *testing.T, rec *httptest.ResponseRecorder) chunkUploadStatus {
	t.Helper()
	var status chunkUploadStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	return status
}

func validUploadManifest() InitChunkUploadRequest {
	return InitChunkUploadRequest{
		Filename:   "clip.MP4",
		FileSize:   ChunkSize + 1,
		FileHash:   "686fc96a0279894ecd94b81241892faf",
		PartHashes: []string{firstMD5, lastMD5},
	}
}

func TestR2MultipartUploadResumesAndCompletes(t *testing.T) {
	h, r2 := testChunkHandler(t)
	manifest := validUploadManifest()

	initial := readUploadStatus(t, uploadReq(t, h.InitChunkUpload, 1, manifest, http.StatusOK))
	if initial.ChunkSize != ChunkSize || initial.TotalChunks != 2 || len(initial.PendingParts) != 2 ||
		r2.signedSizes[1] != ChunkSize || r2.signedSizes[2] != 1 ||
		initial.PendingParts[1].ContentMD5 != "DMF1ucDxtqgxw5niaXcmYQ==" {
		t.Fatalf("unexpected initial status: %+v, sizes: %v", initial, r2.signedSizes)
	}

	part1 := storage.Part{Number: 1, Size: ChunkSize, ETag: `"` + firstMD5 + `"`}
	part2 := storage.Part{Number: 2, Size: 1, ETag: `"` + lastMD5 + `"`}
	r2.parts = []storage.Part{part1}
	resumed := readUploadStatus(t, uploadReq(t, h.InitChunkUpload, 1, manifest, http.StatusOK))
	if r2.creates != 1 || resumed.UploadID != initial.UploadID || len(resumed.UploadedParts) != 1 ||
		resumed.UploadedParts[0] != 1 || len(resumed.PendingParts) != 1 || resumed.PendingParts[0].Number != 2 {
		t.Fatalf("unexpected resumed status: %+v", resumed)
	}

	req := chunkUploadRequest{UploadID: initial.UploadID}
	uploadReq(t, h.ChunkStatus, 2, req, http.StatusNotFound)
	uploadReq(t, h.CompleteChunkUpload, 2, req, http.StatusNotFound)
	uploadReq(t, h.CompleteChunkUpload, 1, req, http.StatusConflict)

	// R2 returns the ETags and sizes. Invalid parts must be uploaded again.
	r2.parts = []storage.Part{part1, {Number: 2, Size: 2, ETag: part2.ETag}}
	status := readUploadStatus(t, uploadReq(t, h.ChunkStatus, 1, req, http.StatusOK))
	if len(status.PendingParts) != 1 || status.PendingParts[0].Number != 2 {
		t.Fatalf("wrong-sized part was trusted: %+v", status)
	}
	r2.parts = []storage.Part{part1, {Number: 2, Size: 1, ETag: part1.ETag}}
	uploadReq(t, h.CompleteChunkUpload, 1, req, http.StatusConflict)

	r2.parts = []storage.Part{part2, part1}
	r2.loseResponse = true
	complete := uploadReq(t, h.CompleteChunkUpload, 1, req, http.StatusOK)
	if r2.completes != 1 || len(r2.completed) != 2 || r2.completed[0] != part1 || r2.completed[1] != part2 ||
		!strings.Contains(complete.Body.String(), "https://media.example.com/videos/1/") {
		t.Fatalf("unexpected completion: %s, ordered parts: %v", complete.Body, r2.completed)
	}
	retry := uploadReq(t, h.CompleteChunkUpload, 1, req, http.StatusOK)
	if r2.completes != 1 || retry.Body.String() != complete.Body.String() {
		t.Fatalf("unexpected completion retry: %s", retry.Body)
	}
	status = readUploadStatus(t, uploadReq(t, h.ChunkStatus, 1, req, http.StatusOK))
	if len(status.UploadedParts) != 2 || len(status.PendingParts) != 0 || status.PlayURL == "" {
		t.Fatalf("unexpected completed status: %+v", status)
	}
}

func TestR2UploadRestartsWhenStorageSessionExpires(t *testing.T) {
	h, r2 := testChunkHandler(t)
	manifest := validUploadManifest()
	initial := readUploadStatus(t, uploadReq(t, h.InitChunkUpload, 1, manifest, http.StatusOK))
	r2.missing = true
	uploadReq(t, h.ChunkStatus, 1, chunkUploadRequest{UploadID: initial.UploadID}, http.StatusNotFound)
	restarted := readUploadStatus(t, uploadReq(t, h.InitChunkUpload, 1, manifest, http.StatusOK))
	if r2.creates != 2 || len(restarted.PendingParts) != 2 {
		t.Fatalf("expected a replacement R2 upload: %+v", restarted)
	}
}

func TestR2UploadValidatesManifest(t *testing.T) {
	h, r2 := testChunkHandler(t)
	manifest := validUploadManifest()
	manifest.FileSize = maxVideoSize + 1
	uploadReq(t, h.InitChunkUpload, 1, manifest, http.StatusBadRequest)
	manifest = validUploadManifest()
	manifest.Filename = "clip.webm"
	uploadReq(t, h.InitChunkUpload, 1, manifest, http.StatusBadRequest)
	manifest = validUploadManifest()
	manifest.PartHashes = []string{firstMD5}
	uploadReq(t, h.InitChunkUpload, 1, manifest, http.StatusBadRequest)
	manifest = validUploadManifest()
	manifest.PartHashes[0] = "not-a-md5"
	uploadReq(t, h.InitChunkUpload, 1, manifest, http.StatusBadRequest)
	if r2.creates != 0 {
		t.Fatalf("invalid requests created %d uploads", r2.creates)
	}

	manifest = validUploadManifest()
	manifest.FileSize = 1
	manifest.FileHash = lastMD5
	manifest.PartHashes = []string{lastMD5}
	status := readUploadStatus(t, uploadReq(t, h.InitChunkUpload, 1, manifest, http.StatusOK))
	if status.TotalChunks != 1 || r2.signedSizes[1] != 1 {
		t.Fatalf("expected a one-byte final part: %+v", status)
	}
	manifest.PartHashes[0] = firstMD5
	uploadReq(t, h.InitChunkUpload, 1, manifest, http.StatusConflict)
}
