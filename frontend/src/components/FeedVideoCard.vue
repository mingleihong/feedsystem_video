<script setup lang="ts">
import type { FeedVideoItem } from '../api/types'
import AppIcon from './AppIcon.vue'

defineProps<{
  item: FeedVideoItem
  rank: number
  busy?: boolean
}>()

defineEmits<{ like: [] }>()
</script>

<template>
  <article class="video-card">
    <RouterLink class="cover" :to="'/video/' + item.id" :aria-label="'播放 ' + item.title">
      <img v-if="item.cover_url" :src="item.cover_url" alt="" loading="lazy" decoding="async" />
      <AppIcon v-else name="film" :size="32" class="cover-placeholder" />
      <span class="rank" :class="{ top: rank <= 3 }">{{ rank }}</span>
      <span class="play"><AppIcon name="play" :size="19" /></span>
    </RouterLink>

    <div class="card-info">
      <RouterLink class="video-title" :to="'/video/' + item.id">{{ item.title }}</RouterLink>
      <div class="metadata">
        <RouterLink class="creator" :to="'/u/' + item.author.id">@{{ item.author.username }}</RouterLink>
        <button
          class="like" :class="{ liked: item.is_liked }" :disabled="busy" :aria-pressed="item.is_liked"
          :aria-label="item.is_liked ? '取消点赞' : '点赞'" type="button" @click="$emit('like')"
        >
          <AppIcon name="heart" :size="17" />{{ item.likes_count.toLocaleString('zh-CN') }}
        </button>
      </div>
    </div>
  </article>
</template>

<style scoped>
.video-card { min-width: 0; overflow: hidden; border: 1px solid var(--border); border-radius: 13px; background: var(--panel); }
.cover { position: relative; display: grid; place-items: center; aspect-ratio: 16 / 9; overflow: hidden; background: #242131; }
.cover img { width: 100%; height: 100%; object-fit: cover; transition: transform 200ms ease; }
.cover:hover img { transform: scale(1.035); }
.cover-placeholder { color: var(--muted); }
.rank, .play { position: absolute; display: grid; place-items: center; background: rgb(10 9 14 / 80%); color: #fff; }
.rank { top: 9px; left: 9px; min-width: 29px; height: 28px; padding-inline: 6px; border-radius: 7px; font-size: 13px; font-weight: 800; }
.rank.top { background: var(--primary); color: var(--on-accent); }
.play { right: 9px; bottom: 9px; width: 32px; height: 32px; border-radius: 50%; }
.card-info { padding: 10px 12px 11px; }
.video-title, .creator { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.video-title { font-size: 15px; font-weight: 750; }
.metadata { display: flex; align-items: center; justify-content: space-between; gap: 8px; margin-top: 4px; color: var(--muted); }
.creator, .like { font-size: 12px; }
.like { display: inline-flex; align-items: center; gap: 4px; padding: 5px; border: 0; background: transparent; color: inherit; }
.like.liked { color: #ff6a91; }
.like.liked :deep(path) { fill: currentColor; }
</style>
