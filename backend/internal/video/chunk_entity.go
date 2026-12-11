package video

const (
	ChunkSize    = 5 << 20 // R2 requires at least 5 MiB for each non-final part.
	maxVideoSize = 200 << 20
)

type chunkUploadSession struct {
	ObjectKey  string   `json:"object_key"`
	R2UploadID string   `json:"r2_upload_id"`
	FileSize   int64    `json:"file_size"`
	PartHashes []string `json:"part_hashes"`
}

func (s chunkUploadSession) partSize(number int) int64 {
	return min(ChunkSize, s.FileSize-int64(number-1)*ChunkSize)
}

type InitChunkUploadRequest struct {
	Filename   string   `json:"filename" binding:"required,max=255"`
	FileSize   int64    `json:"file_size" binding:"required,min=1"`
	FileHash   string   `json:"file_hash" binding:"required"`
	PartHashes []string `json:"part_hashes" binding:"required"`
}

type chunkUploadRequest struct {
	UploadID string `json:"upload_id" binding:"required"`
}

type signedUploadPart struct {
	Number     int    `json:"part_number"`
	URL        string `json:"url"`
	ContentMD5 string `json:"content_md5"`
}

type chunkUploadStatus struct {
	UploadID      string             `json:"upload_id"`
	ChunkSize     int                `json:"chunk_size"`
	TotalChunks   int                `json:"total_chunks"`
	UploadedParts []int              `json:"uploaded_parts"`
	PendingParts  []signedUploadPart `json:"pending_parts"`
	PlayURL       string             `json:"play_url,omitempty"`
}
