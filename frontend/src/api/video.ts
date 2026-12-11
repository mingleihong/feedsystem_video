import { postForm, postJson } from './client'
import { normalizeVideoList } from './normalize'
import type { Video } from './types'

export function publishVideo(input: { title: string; description: string; play_url: string; cover_url: string }) {
  return postJson<Video>('/video/publish', input, { authRequired: true })
}

export type UploadResponse = { url: string; play_url?: string; cover_url?: string }

export function uploadVideo(file: File) {
  const fd = new FormData()
  fd.append('file', file)
  return postForm<UploadResponse>('/video/uploadVideo', fd, { authRequired: true })
}

export function uploadCover(file: File) {
  const fd = new FormData()
  fd.append('file', file)
  return postForm<UploadResponse>('/video/uploadCover', fd, { authRequired: true })
}

export async function listByAuthorId(authorId: number) {
  const videos = await postJson<Video[] | null>('/video/listByAuthorID', { author_id: authorId })
  return normalizeVideoList(videos)
}

export function getDetail(id: number) {
  return postJson<Video>('/video/getDetail', { id })
}

type SignedUploadPart = {
  part_number: number
  url: string
  content_md5: string
}

export type ChunkUploadStatus = {
  upload_id: string
  chunk_size: number
  total_chunks: number
  uploaded_parts: number[]
  pending_parts: SignedUploadPart[]
  play_url?: string
}

export function initChunkUpload(input: {
  filename: string
  file_size: number
  file_hash: string
  part_hashes: string[]
}) {
  return postJson<ChunkUploadStatus>('/video/chunk/init', input, { authRequired: true })
}

export async function uploadChunk(part: SignedUploadPart, blob: Blob) {
  let res: Response
  try {
    res = await fetch(part.url, {
      method: 'PUT',
      headers: { 'Content-MD5': part.content_md5 },
      body: blob,
      credentials: 'omit',
      redirect: 'error',
      signal: AbortSignal.timeout(300_000),
    })
  } catch {
    throw new Error('无法上传视频分片，请检查网络或存储桶的跨域配置后重试')
  }
  if (!res.ok) {
    throw new Error(`视频分片 ${part.part_number} 上传失败（HTTP ${res.status}）`)
  }
}

export function chunkStatus(uploadId: string) {
  return postJson<ChunkUploadStatus>(
    '/video/chunk/status',
    { upload_id: uploadId },
    { authRequired: true },
  )
}

export function completeChunkUpload(uploadId: string) {
  return postJson<UploadResponse>('/video/chunk/complete', { upload_id: uploadId }, { authRequired: true })
}
