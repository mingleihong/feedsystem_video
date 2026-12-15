<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted } from 'vue'
import type { NotificationItem } from '../api/notification'
import AppIcon from '../components/AppIcon.vue'
import AppShell from '../components/AppShell.vue'
import { useNotificationStore } from '../stores/notification'

const notifications = useNotificationStore()
const canMarkAll = computed(() => Boolean(notifications.unreadCount) || notifications.items.some(item => !item.is_read))
const dateTime = new Intl.DateTimeFormat('zh-CN', { dateStyle: 'medium', timeStyle: 'short' })
const icons: Record<string, string> = { like: 'heart', comment: 'message', mention: 'message', follow: 'user' }

onMounted(() => notifications.setListVisible(true))
onBeforeUnmount(() => notifications.setListVisible(false))

function target(item: NotificationItem) {
  if (!item.target_id) return undefined
  if (item.type === 'follow') return { name: 'user-profile', params: { id: item.target_id } }
  if (['like', 'comment', 'mention'].includes(item.type)) return { name: 'video-detail', params: { id: item.target_id } }
  return undefined
}

function summary(item: NotificationItem) {
  if (item.type === 'mention' && !item.sender_username) return item.content || '有人在评论中提到了你'
  const sender = item.sender_username ? `@${item.sender_username}` : `用户 #${item.sender_id}`
  const action = item.type === 'mention' ? '在评论中提到了你' : item.content
  return action ? `${sender} ${action}` : `${sender} 发来一条通知`
}

function formatTime(value: string | null) {
  if (!value) return ''
  const date = new Date(value)
  return Number.isNaN(date.getTime()) || date.getFullYear() < 1900 ? '' : dateTime.format(date)
}

const rows = computed(() => notifications.items.map(item => ({
  item,
  icon: icons[item.type] ?? 'bell',
  label: summary(item),
  link: target(item),
  time: formatTime(item.created_at),
})))
</script>

<template>
  <AppShell>
    <section class="inbox" aria-labelledby="notification-title">
      <header class="inbox-header">
        <div>
          <h1 id="notification-title">通知</h1>
          <p v-if="notifications.unreadCount !== null" class="unread-summary">{{ notifications.unreadCount }} 条未读</p>
        </div>
        <button class="mark-all" type="button" :disabled="!canMarkAll || notifications.marking" @click="notifications.markRead()">
          <AppIcon name="check" :size="17" />全部标为已读
        </button>
      </header>

      <div v-if="notifications.listError" class="inbox-error" role="status">
        {{ notifications.listError }}
        <button type="button" @click="notifications.refresh()">重试</button>
      </div>
      <p v-if="!notifications.items.length && notifications.loading" class="inbox-empty" role="status">正在加载通知…</p>
      <div v-else-if="!notifications.items.length && !notifications.listError" class="inbox-empty">
        <span class="kind-icon"><AppIcon name="bell" :size="24" /></span>
        <p>暂无通知</p>
      </div>
      <ul v-if="notifications.items.length" class="notification-list" aria-label="最近的通知">
        <li v-for="{ item, icon, label, link, time } in rows" :key="item.id" class="notification-row" :class="{ unread: !item.is_read }">
          <span class="kind-icon"><AppIcon :name="icon" :size="20" /></span>
          <div class="notification-detail">
            <RouterLink
              v-if="link" :to="link" class="notification-title"
              @click="!item.is_read && notifications.markRead(item.id)"
            >{{ label }}</RouterLink>
            <p v-else class="notification-title">{{ label }}</p>
            <time v-if="time" :datetime="item.created_at ?? undefined">{{ time }}</time>
          </div>
          <button
            v-if="!item.is_read" class="mark-one" type="button" title="标为已读"
            :aria-label="`标为已读，${label}`" :disabled="notifications.marking" @click="notifications.markRead(item.id)"
          ><AppIcon name="check" :size="18" /></button>
        </li>
      </ul>
    </section>
  </AppShell>
</template>

<style scoped>
.inbox { max-width: 720px; margin-inline: auto; }
.inbox-header { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 12px; margin-bottom: 20px; }
.inbox-header h1 { margin: 0; font-size: clamp(26px, 4vw, 36px); }
.unread-summary { margin: 4px 0 0; color: var(--muted); font-size: 14px; }
.mark-all { display: inline-flex; align-items: center; gap: 6px; min-height: 40px; color: var(--primary); }
.notification-list { margin: 0; padding: 0; list-style: none; overflow: hidden; border: 1px solid var(--border); border-radius: 14px; background: var(--panel); }
.notification-row { display: grid; grid-template-columns: auto minmax(0, 1fr) auto; align-items: center; gap: 14px; min-height: 76px; padding: 12px 16px; border-left: 3px solid transparent; }
.notification-row + .notification-row { border-top: 1px solid var(--border); }
.notification-row.unread { border-left-color: var(--primary); background: var(--accent-soft); }
.kind-icon { display: grid; place-items: center; width: 40px; height: 40px; border-radius: 12px; background: var(--panel-2); color: var(--primary); }
.notification-title { margin: 0; color: var(--text); font-size: 15px; font-weight: 650; overflow-wrap: anywhere; }
a.notification-title:hover { color: var(--primary); }
.notification-detail time { display: block; margin-top: 3px; font-size: 12px; color: var(--muted); }
.mark-one { display: grid; place-items: center; width: 40px; height: 40px; padding: 0; color: var(--primary); }
.inbox-empty { min-height: 220px; margin: 0; display: grid; justify-items: center; align-content: center; gap: 10px; border: 1px solid var(--border); border-radius: 14px; background: var(--panel); color: var(--muted); }
.inbox-empty p { margin: 0; }
.inbox-error { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin-bottom: 12px; padding: 10px 14px; border: 1px solid var(--border); border-radius: 10px; color: var(--danger); }

@media (max-width: 480px) {
  .notification-row { gap: 10px; padding-inline: 10px; }
  .kind-icon { width: 34px; height: 34px; }
}
</style>
