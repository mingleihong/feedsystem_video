<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'

import type { FeedVideoItem } from '../api/types'
import AppIcon from './AppIcon.vue'
import UserAvatar from './UserAvatar.vue'

const props = defineProps<{
  item: FeedVideoItem
  active: boolean
  preload?: 'auto' | 'metadata'
  muted: boolean
  following: boolean
  ownVideo: boolean
  likeBusy?: boolean
  followBusy?: boolean
  detail?: boolean
}>()

const emit = defineEmits<{
  'update:muted': [value: boolean]
  like: []
  follow: []
  comments: []
  share: []
}>()

const video = ref<HTMLVideoElement | null>(null)
const frameReady = ref(false)
const paused = ref(false)
const failed = ref(false)
const duration = ref(0)
const elapsed = ref(0)
const progress = computed(() => duration.value ? Math.min(100, elapsed.value / duration.value * 100) : 0)

async function play(element: HTMLVideoElement) {
  try {
    await element.play()
  } catch {
    if (video.value === element && props.active) paused.value = element.paused
  }
}

watch([video, () => props.active], ([element, active]) => {
  if (!element) return
  if (active) {
    element.muted = props.muted
    void play(element)
  } else {
    element.pause()
  }
}, { flush: 'post' })

onBeforeUnmount(() => {
  const element = video.value
  if (!element) return
  element.pause()
  element.removeAttribute('src')
  element.load()
})

function togglePlayback() {
  const element = video.value
  if (!props.active || !element) return
  if (failed.value) {
    failed.value = false
    element.load()
  }
  if (element.paused) void play(element)
  else element.pause()
}

function toggleMute() {
  const muted = !props.muted
  if (video.value) video.value.muted = muted
  emit('update:muted', muted)
}

function syncMediaTime(event: Event) {
  const element = event.currentTarget as HTMLVideoElement
  duration.value = Number.isFinite(element.duration) ? element.duration : 0
  elapsed.value = element.currentTime
}

function seek(event: Event) {
  if (!video.value || !duration.value) return
  video.value.currentTime = Number((event.currentTarget as HTMLInputElement).value)
  elapsed.value = video.value.currentTime
}

function formatTime(seconds: number) {
  const time = Math.floor(seconds)
  const minutes = Math.floor(time / 60)
  return minutes + ':' + String(time % 60).padStart(2, '0')
}

defineExpose({ togglePlayback, toggleMute })
</script>

<template>
  <article class="feed-slide" :inert="!active">
    <div class="player">
      <video
        ref="video" :src="item.play_url" :muted="muted" :preload="preload ?? 'auto'"
        playsinline loop
        @loadeddata="frameReady = true"
        @playing="frameReady = true; paused = false"
        @pause="paused = true"
        @error="failed = true"
        @durationchange="syncMediaTime"
        @timeupdate="syncMediaTime"
      />
      <img v-if="item.cover_url && !frameReady" class="poster" :src="item.cover_url" alt="" />
      <div class="shade" />

      <button
        class="player-hit" type="button" :aria-label="failed ? '重新加载视频' : paused ? '播放视频' : '暂停视频'"
        @click="togglePlayback" @dblclick.prevent="emit('like')"
      >
        <span v-if="failed" class="play-notice"><AppIcon name="alert" :size="23" /> 视频加载失败，点击重试</span>
        <span v-else-if="active && paused" class="play-notice"><AppIcon name="play" :size="28" /></span>
      </button>

      <div class="video-info">
        <div class="creator">
          <RouterLink :to="'/u/' + item.author.id" class="author">
            <UserAvatar :username="item.author.username" :id="item.author.id" :size="32" />
            <span>@{{ item.author.username }}</span>
          </RouterLink>
          <button
            v-if="!ownVideo" type="button" class="follow" :class="{ following }" :disabled="followBusy"
            :aria-pressed="following" @click="emit('follow')"
          >
            <AppIcon :name="following ? 'check' : 'plus'" :size="15" />{{ following ? '已关注' : '关注' }}
          </button>
        </div>
        <h2>{{ item.title }}</h2>
        <p v-if="item.description">{{ item.description }}</p>
      </div>

      <div class="playback">
        <button class="media-control" type="button" :disabled="failed" :aria-label="paused ? '播放' : '暂停'" @click="togglePlayback">
          <AppIcon :name="paused ? 'play' : 'pause'" :size="17" />
        </button>
        <input
          class="seek" type="range" min="0" :max="duration || 1" step="any" :value="elapsed"
          :style="{ '--progress': progress + '%' }" aria-label="播放进度" :disabled="!duration" @input="seek"
        />
        <span v-if="duration" class="time">{{ formatTime(elapsed) }} / {{ formatTime(duration) }}</span>
        <button class="media-control" type="button" :aria-label="muted ? '开启声音' : '静音'" @click="toggleMute">
          <AppIcon :name="muted ? 'mute' : 'volume'" :size="19" />
        </button>
      </div>
    </div>

    <div class="actions">
      <button
        class="action" :class="{ liked: item.is_liked }" type="button" :disabled="likeBusy"
        :aria-pressed="item.is_liked" :aria-label="item.is_liked ? '取消点赞' : '点赞'" @click="emit('like')"
      >
        <span class="action-icon"><AppIcon name="heart" /></span>
        <span>{{ item.likes_count.toLocaleString('zh-CN') }}</span>
      </button>
      <button class="action" type="button" @click="emit('comments')">
        <span class="action-icon"><AppIcon name="message" /></span>
        <span>评论</span>
      </button>
      <button class="action" type="button" @click="emit('share')">
        <span class="action-icon"><AppIcon name="share" /></span>
        <span>分享</span>
      </button>
      <RouterLink v-if="!detail" class="action" :to="'/video/' + item.id">
        <span class="action-icon"><AppIcon name="expand" :size="20" /></span>
        <span>详情</span>
      </RouterLink>
    </div>
  </article>
</template>

<style scoped>
.feed-slide {
  position: relative;
  display: grid;
  grid-template-columns: minmax(0, 1fr) 58px;
  gap: 14px;
  width: 100%;
  height: 100%;
}

.player {
  position: relative;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
  isolation: isolate;
  border: 1px solid var(--border);
  border-radius: 16px;
  background: #08080b;
}

video, .poster, .shade, .player-hit { position: absolute; inset: 0; width: 100%; height: 100%; }
video, .poster { display: block; object-fit: contain; }
.poster, .shade { pointer-events: none; }
.shade { background: linear-gradient(0deg, rgb(0 0 0 / 89%), rgb(0 0 0 / 48%) 16%, transparent 44%); }
.player-hit, .player-hit:hover { display: grid; place-items: center; border: 0; border-radius: 0; background: transparent; padding: 0; }
.player-hit:focus-visible { outline-offset: -5px; }
.play-notice { display: flex; align-items: center; gap: 8px; border-radius: 30px; padding: 14px; background: rgb(11 10 16 / 78%); color: #fff; font-size: 13px; }

.video-info { position: absolute; inset: auto 22px 56px; max-width: 640px; pointer-events: none; color: #fff; }
.creator { display: flex; align-items: center; gap: 12px; margin-bottom: 9px; }
.author { display: inline-flex; align-items: center; gap: 8px; min-width: 0; font-size: 14px; font-weight: 750; pointer-events: auto; }
.author span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.follow { flex: none; display: inline-flex; align-items: center; gap: 3px; padding: 4px 8px; border-color: transparent; border-radius: 7px; background: var(--primary); color: var(--on-accent); font-size: 12px; font-weight: 750; pointer-events: auto; }
.follow:hover { background: #cfbeff; }
.follow.following { border-color: rgb(255 255 255 / 28%); background: rgb(255 255 255 / 12%); color: #fff; }
.video-info h2 { margin: 0; font-size: clamp(19px, 2.4vw, 28px); font-weight: 790; line-height: 1.25; }
.video-info p { margin: 5px 0 0; color: rgb(255 255 255 / 78%); font-size: 13px; }
.video-info :is(h2, p) { overflow: hidden; display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; overflow-wrap: anywhere; }

.playback { position: absolute; inset: auto 18px 11px; display: flex; align-items: center; gap: 11px; color: #fff; }
.media-control { display: grid; place-items: center; flex: none; width: 32px; height: 32px; padding: 0; border: 0; border-radius: 7px; background: rgb(255 255 255 / 9%); color: inherit; }
.time { flex: none; color: rgb(255 255 255 / 80%); font-size: 11px; font-variant-numeric: tabular-nums; }
.seek {
  appearance: none;
  flex: 1;
  min-width: 0;
  height: 4px;
  padding: 0;
  border: 0;
  border-radius: 8px;
  background: linear-gradient(to right, var(--primary) var(--progress), rgb(255 255 255 / 28%) var(--progress));
  cursor: pointer;
}
.seek:disabled { cursor: default; }
.seek:focus { background: linear-gradient(to right, var(--primary) var(--progress), rgb(255 255 255 / 28%) var(--progress)); }
.seek::-webkit-slider-thumb { appearance: none; width: 11px; height: 11px; border-radius: 50%; background: #fff; }
.seek::-moz-range-thumb { width: 11px; height: 11px; border: 0; border-radius: 50%; background: #fff; }

.actions { align-self: end; justify-self: center; display: grid; gap: 12px; padding-bottom: 10px; }
.action { display: grid; justify-items: center; gap: 4px; padding: 0; border: 0; background: none; color: var(--text); font-size: 11px; font-weight: 650; }
.action:hover { background: none; color: var(--text); }
.action-icon { display: grid; width: 46px; height: 46px; place-items: center; border: 1px solid var(--border); border-radius: 50%; background: var(--panel); }
.action:hover .action-icon { background: var(--panel-2); }
.liked .action-icon { color: #ff6a91; }
.liked :deep(path) { fill: currentColor; }

@media (max-width: 760px) {
  .feed-slide { display: block; }
  .player { width: 100%; height: 100%; border-inline: 0; border-radius: 0; }
  .actions { position: absolute; right: 10px; bottom: 50px; gap: 10px; padding: 0; color: #fff; }
  .action { color: #fff; text-shadow: 0 1px 5px #000; }
  .action-icon { width: 40px; height: 40px; border-color: rgb(255 255 255 / 18%); background: rgb(12 11 18 / 67%); }
  .video-info { inset: auto 62px 54px 13px; }
  .playback { inset: auto 11px 9px; gap: 8px; }
}
</style>
