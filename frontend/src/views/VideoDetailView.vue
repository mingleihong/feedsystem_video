<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'

import { ApiError } from '../api/client'
import * as likeApi from '../api/like'
import type { FeedVideoItem } from '../api/types'
import * as videoApi from '../api/video'
import AppIcon from '../components/AppIcon.vue'
import AppShell from '../components/AppShell.vue'
import CommentDrawer from '../components/CommentDrawer.vue'
import FeedSlide from '../components/FeedSlide.vue'
import { useLikeFollow } from '../composables/useLikeFollow'
import { useAuthStore } from '../stores/auth'
import { useSocialStore } from '../stores/social'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const social = useSocialStore()
const id = computed(() => Number(route.params.id))
const item = ref<FeedVideoItem | null>(null)
const loading = ref(false)
const error = ref('')
const muted = ref(true)
const commentsOpen = ref(false)

const { likeBusy, followBusy, toggleLike, toggleFollow, share } = useLikeFollow(() => {
  void router.push({ path: '/account', query: { redirect: route.fullPath } })
})

let request = 0
async function loadVideo() {
  const current = ++request
  const videoId = id.value
  item.value = null
  commentsOpen.value = false
  error.value = ''
  if (!Number.isSafeInteger(videoId) || videoId <= 0) {
    loading.value = false
    error.value = '找不到这个视频'
    return
  }

  loading.value = true
  try {
    const video = await videoApi.getDetail(videoId)
    if (current !== request) return
    item.value = {
      ...video,
      author: { id: video.author_id, username: video.username },
      create_time: new Date(video.create_time).getTime() / 1000,
      is_liked: false,
    }
  } catch (cause) {
    if (current === request) error.value = cause instanceof ApiError ? cause.message : '视频信息加载失败'
  } finally {
    if (current === request) loading.value = false
  }
}

watch(id, loadVideo, { immediate: true })

watch([item, () => auth.isLoggedIn], async ([video, loggedIn], _, onCleanup) => {
  if (!video) return
  if (!loggedIn) {
    video.is_liked = false
    return
  }
  let stale = false
  onCleanup(() => { stale = true })
  try {
    const result = await likeApi.isLiked(video.id)
    if (!stale && !likeBusy[video.id]) video.is_liked = result.is_liked
  } catch {
    // The video and its other actions remain available.
  }
})
</script>

<template>
  <AppShell full>
    <div class="detail-page">
      <header>
        <RouterLink class="back" to="/"><AppIcon name="back" :size="19" />返回推荐</RouterLink>
      </header>
      <div v-if="loading" class="detail-status" role="status">正在加载视频…</div>
      <div v-else-if="error" class="detail-status" role="status">
        <p>{{ error }}</p>
        <button v-if="Number.isSafeInteger(id) && id > 0" type="button" @click="loadVideo">重试</button>
      </div>
      <FeedSlide
        v-else-if="item" :key="item.id" v-model:muted="muted" :item="item" active detail
        :own-video="auth.claims?.account_id === item.author.id" :following="social.isFollowing(item.author.id)"
        :like-busy="likeBusy[item.id]" :follow-busy="followBusy[item.author.id]"
        @like="toggleLike(item)" @follow="toggleFollow(item.author.id)" @share="share(item)" @comments="commentsOpen = true"
      />
      <CommentDrawer v-if="item && commentsOpen" :video="item" @close="commentsOpen = false" />
    </div>
  </AppShell>
</template>

<style scoped>
.detail-page { width: min(1160px, 100% - clamp(40px, 6vw, 88px)); height: 100%; margin: auto; display: grid; grid-template-rows: 61px minmax(0, 1fr); padding-bottom: 20px; }
.detail-page header { display: flex; align-items: center; }
.back { display: inline-flex; align-items: center; gap: 8px; color: var(--muted); font-size: 14px; }
.detail-status { display: grid; align-content: center; justify-items: center; color: var(--muted); }
@media (max-width: 760px) {
  .detail-page { width: 100%; grid-template-rows: 46px minmax(0, 1fr); padding-bottom: 0; }
  .detail-page header { padding-inline: 12px; }
}
</style>
