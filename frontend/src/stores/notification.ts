import { defineStore } from 'pinia'
import { onScopeDispose, ref, watch } from 'vue'
import * as notificationApi from '../api/notification'
import { useAuthStore } from './auth'
import { useToastStore } from './toast'

type NotificationSession = {
  accountId: number
  controller: AbortController
  pending: boolean
  refreshing: boolean
  readVersion: number
}

export const useNotificationStore = defineStore('notification', () => {
  const auth = useAuthStore()
  const toast = useToastStore()
  const items = ref<notificationApi.NotificationItem[]>([])
  const unreadCount = ref<number | null>(null)
  const loading = ref(false)
  const listError = ref('')
  const marking = ref(false)
  let session: NotificationSession | undefined
  let listVisible = false

  async function refreshSession(current: NotificationSession) {
    const signal = current.controller.signal
    current.refreshing = true
    while (current.pending && !signal.aborted) {
      current.pending = false
      const loadList = listVisible
      const readVersion = current.readVersion
      if (loadList) loading.value = true
      const [count, list] = await Promise.allSettled([
        notificationApi.getUnreadCount(signal),
        loadList ? notificationApi.listNotifications(signal) : Promise.resolve(null),
      ])
      if (signal.aborted) break
      if (current.readVersion === readVersion) {
        if (count.status === 'fulfilled') unreadCount.value = count.value
        if (list.status === 'fulfilled' && list.value) {
          items.value = list.value
          listError.value = ''
        } else if (list.status === 'rejected') {
          listError.value = '通知加载失败'
        }
      }
      if (loadList) loading.value = false
    }
    current.refreshing = false
  }

  function refresh() {
    if (!session) return
    session.pending = true
    if (!session.refreshing) void refreshSession(session)
  }

  function setListVisible(visible: boolean) {
    listVisible = visible
    if (visible) refresh()
  }

  async function markRead(id?: number) {
    if (!session || marking.value) return
    const current = session
    const signal = current.controller.signal
    marking.value = true
    try {
      await notificationApi.markNotificationsRead(id, signal)
      if (signal.aborted) return
      current.readVersion++
      const wasUnread = items.value.some(item => item.id === id && !item.is_read)
      items.value = items.value.map(item => id === undefined || item.id === id ? { ...item, is_read: true } : item)
      if (id === undefined) unreadCount.value = 0
      else if (wasUnread && unreadCount.value !== null) unreadCount.value = Math.max(0, unreadCount.value - 1)
    } catch {
      if (!signal.aborted) toast.error('标记已读失败，请重试')
    } finally {
      if (!signal.aborted) {
        marking.value = false
        refresh()
      }
    }
  }

  watch(() => auth.token, (token, _previous, onCleanup) => {
    const accountId = token ? auth.claims?.account_id : undefined
    if (session?.accountId !== accountId) {
      session?.controller.abort()
      session = accountId ? { accountId, controller: new AbortController(), pending: false, refreshing: false, readVersion: 0 } : undefined
      items.value = []
      unreadCount.value = null
      listError.value = ''
      loading.value = false
      marking.value = false
      refresh()
    }
    if (!session) return

    const connection = new AbortController()
    let retry: number | undefined
    let retryDelay = 1000
    async function connect() {
      try {
        await notificationApi.listenForNotifications(connection.signal, () => {
          retryDelay = 1000
          refresh()
        }, refresh)
      } catch {
        // The connection loop retries network failures until this session ends.
      }
      if (!connection.signal.aborted) {
        retry = window.setTimeout(connect, retryDelay)
        retryDelay = Math.min(retryDelay * 2, 30_000)
      }
    }

    onCleanup(() => {
      connection.abort()
      window.clearTimeout(retry)
    })
    void connect()
  }, { immediate: true })

  function refreshOnReturn() {
    if (document.visibilityState === 'visible') refresh()
  }

  document.addEventListener('visibilitychange', refreshOnReturn)
  onScopeDispose(() => {
    session?.controller.abort()
    document.removeEventListener('visibilitychange', refreshOnReturn)
  })

  return { items, unreadCount, loading, listError, marking, refresh, markRead, setListVisible }
})
