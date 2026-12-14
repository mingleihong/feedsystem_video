<script setup lang="ts">
import { onMounted, reactive } from 'vue'
import { useRoute, useRouter } from 'vue-router'

import { ApiError } from '../api/client'
import * as feedApi from '../api/feed'
import type { FeedVideoItem } from '../api/types'
import AppIcon from '../components/AppIcon.vue'
import AppShell from '../components/AppShell.vue'
import FeedVideoCard from '../components/FeedVideoCard.vue'
import { useLikeFollow } from '../composables/useLikeFollow'

const route = useRoute()
const router = useRouter()
const { likeBusy, toggleLike } = useLikeFollow(() => {
  void router.push({ path: '/account', query: { redirect: route.fullPath } })
})

const state = reactive({
  loading: false,
  error: '',
  items: [] as FeedVideoItem[],
  hasMore: false,
  asOf: 0,
  nextOffset: 0,
})

async function loadHot(reset: boolean) {
  if (state.loading) return
  state.loading = true
  state.error = ''
  try {
    const response = await feedApi.listByPopularity({
      limit: 12,
      as_of: reset ? 0 : state.asOf,
      offset: reset ? 0 : state.nextOffset,
    })
    state.hasMore = response.has_more
    state.asOf = response.as_of
    state.nextOffset = response.next_offset
    state.items = reset ? response.video_list : state.items.concat(response.video_list)
  } catch (error) {
    state.error = error instanceof ApiError ? error.message : '加载失败，请重试'
  } finally {
    state.loading = false
  }
}

onMounted(() => loadHot(true))
</script>

<template>
  <AppShell>
    <header class="hot-heading">
      <span class="hot-icon"><AppIcon name="flame" :size="25" /></span>
      <h1>热榜</h1>
    </header>

    <div v-if="!state.items.length" class="card hot-status" role="status">
      <span>{{ state.loading ? '正在加载热榜…' : state.error || '暂无上榜视频' }}</span>
      <button v-if="state.error" type="button" class="primary" @click="loadHot(true)">重试</button>
    </div>

    <template v-else>
      <div class="rank-grid">
        <FeedVideoCard
          v-for="(item, index) in state.items" :key="item.id"
          :item="item" :rank="index + 1" :busy="likeBusy[item.id]" @like="toggleLike(item)"
        />
      </div>
      <div v-if="state.hasMore || state.error" class="hot-status">
        <span v-if="state.error" role="status">{{ state.error }}</span>
        <button type="button" :disabled="state.loading" @click="loadHot(false)">
          {{ state.loading ? '加载中…' : state.error ? '重试' : '加载更多' }}
        </button>
      </div>
    </template>
  </AppShell>
</template>

<style scoped>
.hot-heading { display: flex; align-items: center; gap: 12px; margin-bottom: 24px; }
.hot-heading h1 { margin: 0; font-size: 28px; }
.hot-icon { display: grid; place-items: center; width: 42px; height: 42px; border-radius: 11px; background: var(--accent-soft); color: var(--primary); }
.rank-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 18px; }
.hot-status { display: grid; justify-items: center; gap: 10px; margin-top: 20px; color: var(--muted); text-align: center; }
@media (max-width: 1040px) { .rank-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
@media (max-width: 480px) { .rank-grid { gap: 9px; } }
</style>
