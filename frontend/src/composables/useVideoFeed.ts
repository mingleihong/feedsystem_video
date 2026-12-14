import { computed, reactive, ref, watch } from 'vue'
import { ApiError } from '../api/client'
import * as feedApi from '../api/feed'
import type { FeedVideoItem } from '../api/types'
import { useAuthStore } from '../stores/auth'

export type TabKey = 'recommend' | 'hot' | 'following'

const PAGE_SIZE = 10
const PREFETCH_DISTANCE = 4

type Cursor = { time?: number; likes?: number; id?: number }
type Page = { items: FeedVideoItem[]; next: Cursor; hasMore: boolean }

const timePage = (response: Awaited<ReturnType<typeof feedApi.listLatest>>): Page => ({
  items: response.video_list,
  next: { time: response.next_time },
  hasMore: response.has_more && response.next_time > 0,
})

const fetchPage: Record<TabKey, (cursor: Cursor) => Promise<Page>> = {
  recommend: async ({ time }) => timePage(await feedApi.listLatest({ limit: PAGE_SIZE, latest_time: time ?? 0 })),
  following: async ({ time }) => timePage(await feedApi.listByFollowing({ limit: PAGE_SIZE, latest_time: time ?? 0 })),
  hot: async ({ likes, id }) => {
    const response = await feedApi.listLikesCount({ limit: PAGE_SIZE, likes_count_before: likes, id_before: id })
    return {
      items: response.video_list,
      next: { likes: response.next_likes_count_before, id: response.next_id_before },
      hasMore: response.has_more && response.next_id_before !== undefined,
    }
  },
}

function newState() {
  return {
    items: [] as FeedVideoItem[],
    cursor: {} as Cursor,
    loading: false,
    loaded: false,
    hasMore: false,
    error: '',
  }
}

export function useVideoFeed() {
  const auth = useAuthStore()
  const tab = ref<TabKey>('recommend')
  const feeds = reactive({ recommend: newState(), following: newState(), hot: newState() })
  const currentState = computed(() => feeds[tab.value])

  async function loadPage() {
    const key = tab.value
    const state = feeds[key]
    if (state.loading || (state.loaded && !state.hasMore)) return
    if (key === 'following' && !auth.isLoggedIn) return

    state.loading = true
    state.error = ''
    try {
      const cursor = state.cursor
      const page = await fetchPage[key](cursor)
      if (state !== feeds[key]) return

      const seen = new Set(state.items.map((item) => item.id))
      for (const item of page.items) {
        if (seen.has(item.id)) continue
        seen.add(item.id)
        state.items.push(item)
      }

      state.loaded = true
      state.cursor = page.next
      state.hasMore = page.hasMore &&
        (page.next.time !== cursor.time || page.next.likes !== cursor.likes || page.next.id !== cursor.id)
    } catch (error) {
      state.error = error instanceof ApiError ? error.message : '加载失败，请重试'
    } finally {
      state.loading = false
    }
  }

  function ensureTabLoaded() {
    if (currentState.value.loaded && !currentState.value.items.length && !currentState.value.hasMore) {
      feeds[tab.value] = newState()
    }
    if (!currentState.value.loaded) void loadPage()
  }

  const viewerId = computed(() => auth.isLoggedIn ? auth.claims?.account_id : undefined)
  watch(viewerId, () => {
    feeds.following = newState()
    if (tab.value === 'following') ensureTabLoaded()
  })

  function loadMoreIfNeeded(activeIndex: number) {
    const { items, error } = currentState.value
    if (!error && items.length && items.length - activeIndex <= PREFETCH_DISTANCE) void loadPage()
  }

  return { tab, currentState, ensureTabLoaded, loadPage, loadMoreIfNeeded }
}
