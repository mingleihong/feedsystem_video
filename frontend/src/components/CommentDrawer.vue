<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useRoute } from 'vue-router'

import { ApiError } from '../api/client'
import * as commentApi from '../api/comment'
import type { Comment, FeedVideoItem } from '../api/types'
import { useAuthStore } from '../stores/auth'
import { useToastStore } from '../stores/toast'
import AppIcon from './AppIcon.vue'
import UserAvatar from './UserAvatar.vue'

const props = defineProps<{ video: FeedVideoItem }>()
const emit = defineEmits<{ close: [] }>()
const dialog = ref<HTMLDialogElement | null>(null)
const route = useRoute()
const auth = useAuthStore()
const toast = useToastStore()

const state = reactive({
  loading: false,
  error: '',
  comments: [] as Comment[],
  content: '',
})

async function loadComments() {
  state.loading = true
  state.error = ''
  try {
    state.comments = await commentApi.listAll(props.video.id)
  } catch (error) {
    state.error = error instanceof ApiError ? error.message : '评论加载失败'
  } finally {
    state.loading = false
  }
}

async function publishComment() {
  const content = state.content.trim()
  if (!auth.isLoggedIn || !content || state.loading) return
  state.loading = true
  try {
    await commentApi.publish(props.video.id, content)
    state.content = ''
    await loadComments()
    toast.success('评论已发布')
  } catch (error) {
    toast.error(error instanceof ApiError ? error.message : '评论发布失败')
  } finally {
    state.loading = false
  }
}

async function deleteComment(commentId: number) {
  if (state.loading || !window.confirm('确认删除这条评论？')) return
  state.loading = true
  try {
    await commentApi.remove(commentId)
    await loadComments()
    toast.info('评论已删除')
  } catch (error) {
    toast.error(error instanceof ApiError ? error.message : '删除评论失败')
  } finally {
    state.loading = false
  }
}

function close() {
  dialog.value?.close()
  emit('close')
}

onMounted(() => {
  dialog.value?.showModal()
  void loadComments()
})
</script>

<template>
  <dialog ref="dialog" class="drawer" aria-labelledby="comments-heading" @cancel.prevent="close" @click.self="close">
    <div class="drawer-panel">
      <header class="drawer-head">
        <div>
          <h2 id="comments-heading">评论</h2>
          <p>{{ video.title }}</p>
        </div>
        <button class="drawer-x" type="button" aria-label="关闭评论" @click="close"><AppIcon name="close" :size="19" /></button>
      </header>
      <div class="drawer-body">
        <div v-if="state.loading && !state.comments.length" class="drawer-hint" role="status">正在加载评论…</div>
        <div v-else-if="state.error" class="drawer-hint" role="status">
          <p>{{ state.error }}</p>
          <button type="button" @click="loadComments">重试</button>
        </div>
        <div v-else-if="!state.comments.length" class="drawer-hint">还没有评论</div>

        <article v-for="comment in state.comments" :key="comment.id" class="comment">
          <UserAvatar :username="comment.username" :id="comment.author_id" :size="34" />
          <div>
            <RouterLink class="comment-user" :to="'/u/' + comment.author_id" @click="close">@{{ comment.username }}</RouterLink>
            <p class="comment-content">{{ comment.content }}</p>
            <div class="comment-meta">
              <time :datetime="comment.created_at">{{ new Date(comment.created_at).toLocaleString('zh-CN') }}</time>
              <button v-if="auth.claims?.account_id === comment.author_id" type="button" :disabled="state.loading" @click="deleteComment(comment.id)">删除</button>
            </div>
          </div>
        </article>
      </div>

      <form v-if="auth.isLoggedIn" class="drawer-foot" @submit.prevent="publishComment">
        <textarea v-model="state.content" aria-label="发表评论" placeholder="说点什么…" />
        <button class="primary" type="submit" :disabled="state.loading || !state.content.trim()">发送</button>
      </form>
      <div v-else class="drawer-foot guest">
        <RouterLink class="pill primary-link" :to="{ path: '/account', query: { redirect: route.fullPath } }">登录后发表评论</RouterLink>
      </div>
    </div>
  </dialog>
</template>

<style scoped>
.drawer {
  position: fixed;
  inset: 0 0 0 auto;
  width: 100%;
  height: 100%;
  max-width: none;
  max-height: none;
  margin: 0;
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--text);
  overflow: hidden;
}
.drawer::backdrop { background: rgb(0 0 0 / 52%); }
.drawer-panel { width: min(100%, 418px); height: 100%; margin-left: auto; display: grid; grid-template-rows: auto minmax(0, 1fr) auto; background: var(--panel); border-left: 1px solid var(--border); }
.drawer-head { display: flex; align-items: start; justify-content: space-between; gap: 14px; padding: 18px 17px; border-bottom: 1px solid var(--border); }
.drawer-head > div { min-width: 0; }
.drawer-head h2 { margin: 0; font-size: 19px; }
.drawer-head p { margin: 4px 0 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--muted); font-size: 13px; }
.drawer-x { flex: none; display: grid; place-items: center; width: 35px; height: 35px; padding: 0; }
.drawer-body { overflow: auto; overscroll-behavior: contain; padding: 0 16px; }
.drawer-hint { padding: 26px 0; text-align: center; color: var(--muted); font-size: 14px; }
.comment { display: grid; grid-template-columns: auto minmax(0, 1fr); gap: 10px; padding-block: 14px; border-bottom: 1px solid var(--border); }
.comment-user { font-size: 13px; font-weight: 750; }
.comment-content { margin: 4px 0; white-space: pre-wrap; overflow-wrap: anywhere; font-size: 14px; }
.comment-meta { display: flex; justify-content: space-between; align-items: center; color: var(--muted); font-size: 11px; }
.comment-meta button { padding: 3px 6px; border: 0; background: none; color: var(--muted); font-size: 12px; }
.drawer-foot { display: flex; align-items: end; gap: 8px; padding: 12px 16px; border-top: 1px solid var(--border); }
.drawer-foot textarea { min-width: 0; min-height: 52px; resize: vertical; }
.drawer-foot button { flex: none; }
.guest { justify-content: center; }
@media (max-width: 760px) {
  .drawer-panel { position: absolute; inset: auto 0 0; width: 100%; height: min(75dvh, 580px); border: 1px solid var(--border); border-radius: 16px 16px 0 0; }
}
</style>
