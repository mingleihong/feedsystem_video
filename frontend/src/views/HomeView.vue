<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch, type ComponentPublicInstance } from 'vue'
import { useRoute, useRouter } from 'vue-router'

import AppIcon from '../components/AppIcon.vue'
import AppShell from '../components/AppShell.vue'
import CommentDrawer from '../components/CommentDrawer.vue'
import FeedSlide from '../components/FeedSlide.vue'
import type { FeedVideoItem } from '../api/types'
import { useAuthStore } from '../stores/auth'
import { useSocialStore } from '../stores/social'
import { useLikeFollow } from '../composables/useLikeFollow'
import { useVideoFeed, type TabKey } from '../composables/useVideoFeed'
import { useVideoPlayer } from '../composables/useVideoPlayer'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const social = useSocialStore()

const tabs: { key: TabKey; label: string }[] = [
  { key: 'recommend', label: '推荐' },
  { key: 'following', label: '关注' },
  { key: 'hot', label: '最多点赞' },
]

const { tab, currentState, ensureTabLoaded, loadPage, loadMoreIfNeeded } = useVideoFeed()
const q = computed(() => typeof route.query.q === 'string' ? route.query.q.trim() : '')
const filteredItems = computed(() => {
  const query = q.value.toLowerCase()
  const items = currentState.value.items
  return query ? items.filter((item) => [item.title, item.author.username].some((value) => value.toLowerCase().includes(query))) : items
})
const itemCount = computed(() => filteredItems.value.length)
const scroller = ref<HTMLDivElement | null>(null)
const { activeIndex, onScroll, scrollToIndex, resetPosition } = useVideoPlayer(scroller, itemCount)
const activeItem = computed(() => filteredItems.value[activeIndex.value])
const myAccountId = computed(() => auth.claims?.account_id)
const muted = ref(true)
const drawerVideo = ref<FeedVideoItem | null>(null)
const players = new Map<number, InstanceType<typeof FeedSlide>>()

const needsLogin = computed(() => tab.value === 'following' && !auth.isLoggedIn)
const hasItems = computed(() => itemCount.value > 0)
const atEnd = computed(() => hasItems.value && activeIndex.value === itemCount.value - 1)

function setPlayer(id: number, element: Element | ComponentPublicInstance | null) {
  if (element) players.set(id, element as InstanceType<typeof FeedSlide>)
  else players.delete(id)
}

function needLogin() {
  void router.push({ path: '/account', query: { redirect: route.fullPath } })
}

const { likeBusy, followBusy, toggleLike, toggleFollow, share } = useLikeFollow(needLogin)

watch(tab, () => {
  drawerVideo.value = null
  resetPosition()
  ensureTabLoaded()
}, { immediate: true })

watch(q, () => {
  drawerVideo.value = null
  resetPosition()
})

watch(itemCount, (length) => {
  if (!length) resetPosition()
  else if (activeIndex.value >= length) activeIndex.value = length - 1
})

watch([activeIndex, itemCount, tab, q], () => {
  if (!q.value) loadMoreIfNeeded(activeIndex.value)
})

function onKeydown(event: KeyboardEvent) {
  const target = event.target
  if (drawerVideo.value || event.altKey || event.ctrlKey || event.metaKey) return
  if (target instanceof HTMLElement && target.closest('input, textarea, select, [contenteditable]')) return
  if (event.key === ' ' && target instanceof HTMLElement && target.closest('button, a')) return
  if (!activeItem.value) return

  const player = players.get(activeItem.value.id)
  switch (event.key.toLowerCase()) {
    case 'arrowdown': scrollToIndex(activeIndex.value + 1); break
    case 'arrowup': scrollToIndex(activeIndex.value - 1); break
    case ' ': player?.togglePlayback(); break
    case 'm': player?.toggleMute(); break
    case 'c': drawerVideo.value = activeItem.value; break
    default: return
  }
  event.preventDefault()
}

onMounted(() => window.addEventListener('keydown', onKeydown))
onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown))
</script>

<template>
  <AppShell full>
    <div class="feed-page">
      <header class="feed-toolbar">
        <nav class="feed-tabs" aria-label="视频分类">
          <button
            v-for="option in tabs" :key="option.key" class="feed-tab" :class="{ selected: tab === option.key }"
            type="button" :aria-pressed="tab === option.key" @click="tab = option.key"
          >{{ option.label }}</button>
        </nav>
        <div class="feed-navigation">
          <button type="button" class="step" title="上一条（↑）" aria-label="上一条" :disabled="activeIndex === 0" @click="scrollToIndex(activeIndex - 1)">
            <AppIcon name="up" :size="20" />
          </button>
          <button type="button" class="step" title="下一条（↓）" aria-label="下一条" :disabled="!hasItems || atEnd" @click="scrollToIndex(activeIndex + 1)">
            <AppIcon name="down" :size="20" />
          </button>
        </div>
      </header>

      <div class="feed-window">
        <div ref="scroller" class="feed-scroller" aria-label="视频流" @scroll.passive="onScroll">
          <section v-for="(item, index) in filteredItems" :key="tab + '-' + item.id" class="slide">
            <FeedSlide
              v-if="Math.abs(index - activeIndex) <= 1"
              :ref="(element) => setPlayer(item.id, element)"
              v-model:muted="muted"
              :item="item" :active="index === activeIndex" :preload="index < activeIndex ? 'metadata' : 'auto'"
              :own-video="myAccountId === item.author.id" :following="social.isFollowing(item.author.id)"
              :like-busy="likeBusy[item.id]" :follow-busy="followBusy[item.author.id]"
              @like="toggleLike(item)" @follow="toggleFollow(item.author.id)"
              @comments="drawerVideo = item" @share="share(item)"
            />
          </section>
        </div>

        <div v-if="!hasItems" class="feed-empty">
          <div v-if="currentState.loading" class="empty-copy" role="status">
            <span class="spinner" />
            <p>正在加载视频</p>
          </div>
          <div v-else-if="needsLogin" class="empty-copy">
            <span class="empty-icon"><AppIcon name="user" :size="30" /></span>
            <h1>登录后查看关注</h1>
            <p>在这里观看你关注的创作者发布的视频</p>
            <button class="primary" type="button" @click="needLogin">登录</button>
          </div>
          <div v-else-if="currentState.error" class="empty-copy">
            <span class="empty-icon"><AppIcon name="alert" :size="30" /></span>
            <h1>视频加载失败</h1>
            <p>{{ currentState.error }}</p>
            <button class="primary" type="button" @click="loadPage">重试</button>
          </div>
          <div v-else class="empty-copy">
            <span class="empty-icon"><AppIcon :name="q ? 'search' : 'film'" :size="29" /></span>
            <h1>{{ q ? '没有找到相关视频' : tab === 'following' ? '关注动态还是空的' : '还没有视频' }}</h1>
            <p v-if="q">“{{ q }}”</p>
            <button v-if="currentState.hasMore" class="primary" type="button" @click="loadPage">{{ q ? '继续查找' : '加载更多' }}</button>
            <RouterLink v-else-if="q" class="pill" to="/">清除搜索</RouterLink>
            <button v-else-if="tab !== 'recommend'" type="button" @click="tab = 'recommend'">浏览推荐</button>
            <RouterLink v-else class="pill" to="/video">发布视频</RouterLink>
          </div>
        </div>
      </div>

      <div class="feed-status" aria-live="polite">
        <template v-if="hasItems">
          <button v-if="currentState.error" type="button" @click="loadPage">加载失败，点击重试</button>
          <span v-else-if="currentState.loading && atEnd">正在加载更多视频…</span>
          <button v-else-if="atEnd && currentState.hasMore" type="button" @click="loadPage">{{ q ? '继续查找' : '加载更多' }}</button>
          <span v-else-if="atEnd && !currentState.hasMore">已看完</span>
        </template>
      </div>

      <CommentDrawer v-if="drawerVideo" :video="drawerVideo" @close="drawerVideo = null" />
    </div>
  </AppShell>
</template>

<style scoped>
.feed-page {
  --feed-gutter: clamp(20px, 3vw, 44px);
  --feed-width: 1160px;
  height: 100%;
  display: grid;
  grid-template-rows: 61px minmax(0, 1fr) 37px;
}

.feed-toolbar {
  width: min(var(--feed-width), 100% - 2 * var(--feed-gutter));
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-inline: auto;
}

.feed-tabs, .feed-navigation { display: flex; align-items: center; gap: 8px; }
.feed-tab {
  padding: 7px 13px;
  border: 1px solid transparent;
  background: transparent;
  color: var(--muted);
  font-size: 14px;
  font-weight: 700;
  white-space: nowrap;
}
.feed-tab:hover { color: var(--text); }
.feed-tab.selected { border-color: var(--accent-border); background: var(--accent-soft); color: #dacdff; }
.step { width: 34px; height: 34px; display: grid; place-items: center; padding: 0; background: var(--panel); }

.feed-window { position: relative; min-height: 0; }
.feed-scroller {
  height: 100%;
  overflow: hidden auto;
  overflow-anchor: none;
  overscroll-behavior-y: contain;
  scroll-snap-type: y mandatory;
  scrollbar-width: none;
}
.feed-scroller::-webkit-scrollbar { display: none; }

/* Every loaded item keeps its snap position even when its player is unmounted. */
.slide {
  height: 100%;
  width: min(var(--feed-width), 100% - 2 * var(--feed-gutter));
  margin-inline: auto;
  padding-block: 3px;
  scroll-snap-align: start;
  scroll-snap-stop: always;
}

.feed-empty {
  position: absolute;
  inset: 3px 0;
  width: min(var(--feed-width), 100% - 2 * var(--feed-gutter));
  margin-inline: auto;
  display: grid;
  place-items: center;
  border: 1px solid var(--border);
  border-radius: 16px;
  background: radial-gradient(ellipse at 50% 35%, #222035 0%, #13131b 50%, #101016 100%);
}
.empty-copy { display: grid; justify-items: center; gap: 13px; padding: 20px; text-align: center; }
.empty-icon { display: grid; place-items: center; width: 61px; height: 61px; border: 1px solid var(--accent-border); border-radius: 17px; background: var(--accent-soft); color: var(--primary); }
.empty-copy h1 { margin: 0; font-size: 22px; }
.empty-copy p { max-width: 100%; margin: 0; color: var(--muted); font-size: 14px; overflow-wrap: anywhere; }
.spinner { width: 26px; height: 26px; border: 2px solid var(--border); border-top-color: var(--primary); border-radius: 50%; animation: spin 900ms linear infinite; }
@keyframes spin { to { transform: rotate(360deg); } }

.feed-status { display: flex; align-items: center; justify-content: center; color: var(--muted); font-size: 12px; }
.feed-status button { padding: 2px 9px; font-size: inherit; }

@media (max-width: 760px) {
  .feed-page { --feed-gutter: 0px; grid-template-rows: 46px minmax(0, 1fr) 25px; }
  .feed-toolbar { padding-inline: 11px; }
  .feed-tab { padding: 5px 8px; font-size: 13px; }
  .step { width: 30px; height: 29px; }
  .slide { padding-block: 0; }
  .feed-empty { inset-block: 0; border-inline: 0; border-radius: 0; }
}

@media (prefers-reduced-motion: reduce) {
  .spinner { animation: none; }
}
</style>
