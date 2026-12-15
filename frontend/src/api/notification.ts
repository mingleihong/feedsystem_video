import { openEventStream, postJson } from './client'

export type NotificationItem = {
  id: number
  sender_id: number
  sender_username?: string
  type: string
  target_id: number
  content: string
  is_read: boolean
  created_at: string | null
}

export async function listNotifications(signal: AbortSignal) {
  const result = await postJson<{ notifications: NotificationItem[] }>('/notification/list', {}, { authRequired: true, signal })
  return result.notifications
}

export async function getUnreadCount(signal: AbortSignal) {
  const result = await postJson<{ count: number }>('/notification/unreadCount', {}, { authRequired: true, signal })
  return result.count
}

export function markNotificationsRead(id: number | undefined, signal: AbortSignal) {
  return postJson('/notification/markRead', { id }, { authRequired: true, signal })
}

export async function listenForNotifications(signal: AbortSignal, onOpen: () => void, onNotification: () => void) {
  const stream = await openEventStream('/notification/stream', signal)
  const reader = stream.getReader()
  const decoder = new TextDecoder()
  let buffer = ''
  let hasData = false

  try {
    onOpen()
    for (;;) {
      const { value, done } = await reader.read()
      if (done) return
      buffer += decoder.decode(value, { stream: true })
      const lines = buffer.split('\n')
      buffer = lines.pop() ?? ''
      for (const line of lines) {
        if (line.startsWith('data:')) {
          hasData = true
        } else if (hasData && (line === '' || line === '\r')) {
          hasData = false
          onNotification()
        }
      }
    }
  } finally {
    await reader.cancel().catch(() => {})
    reader.releaseLock()
  }
}
