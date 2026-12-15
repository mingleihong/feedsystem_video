<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'

import { useAuthStore } from '../stores/auth'
import { useNotificationStore } from '../stores/notification'
import { useSocialStore } from '../stores/social'
import AppIcon from './AppIcon.vue'
import Toaster from './Toaster.vue'
import UserAvatar from './UserAvatar.vue'

defineProps<{ full?: boolean }>()

const auth = useAuthStore()
const notifications = useNotificationStore()
const social = useSocialStore()
const router = useRouter()
const route = useRoute()
const search = ref('')

const navigation = computed(() => [
  { to: '/', label: '推荐', icon: 'home' },
  { to: '/hot', label: '热榜', icon: 'flame' },
  { to: '/video', label: '发布', icon: 'plus' },
  ...(auth.isLoggedIn ? [{ to: '/messages', label: '私信', icon: 'message' }] : []),
  { to: '/account', label: '我的', icon: 'user' },
])

const username = computed(() => auth.claims?.username ?? '')
const accountId = computed(() => auth.claims?.account_id)

watch(() => route.query.q, (value) => {
  search.value = typeof value === 'string' ? value : ''
}, { immediate: true })

watch(() => auth.isLoggedIn, (loggedIn) => {
  if (loggedIn) void social.refreshMine()
  else social.clear()
}, { immediate: true })

function onSearch() {
  const q = search.value.trim()
  void router.push({ path: '/', query: q ? { q } : {} })
}

function clearSearch() {
  search.value = ''
  if (route.query.q) onSearch()
}
</script>

<template>
  <div class="app-shell">
    <aside class="sidebar">
      <RouterLink class="brand" to="/">
        <span class="brand-icon"><AppIcon name="play" :size="21" /></span>
        <span>video</span>
      </RouterLink>

      <nav class="sidebar-nav" aria-label="主导航">
        <RouterLink v-for="item in navigation" :key="item.to" class="nav-link" :to="item.to">
          <AppIcon :name="item.icon" :size="21" />{{ item.label }}
        </RouterLink>
      </nav>

      <div class="sidebar-account">
        <RouterLink v-if="auth.isLoggedIn" class="profile-link" to="/settings" title="账号设置">
          <UserAvatar :username="username" :id="accountId" :size="34" />
          <span>{{ username }}</span>
          <AppIcon name="settings" :size="18" />
        </RouterLink>
        <RouterLink v-else class="nav-link" to="/account">
          <AppIcon name="user" :size="20" />登录账号
        </RouterLink>
      </div>
    </aside>

    <header class="topbar">
      <RouterLink class="brand compact" to="/" aria-label="video 首页">
        <span class="brand-icon"><AppIcon name="play" :size="18" /></span>
        <span>video</span>
      </RouterLink>

      <form class="search" role="search" @submit.prevent="onSearch">
        <AppIcon name="search" :size="19" />
        <input v-model="search" type="search" aria-label="搜索视频或创作者" placeholder="搜索视频或创作者" />
        <button v-if="search" class="clear-search" type="button" aria-label="清除搜索" @click="clearSearch">
          <AppIcon name="close" :size="16" />
        </button>
        <button class="submit-search" type="submit"><span>搜索</span><AppIcon name="right" :size="17" /></button>
      </form>

      <div class="top-actions">
        <RouterLink class="publish-link" to="/video"><AppIcon name="plus" :size="18" />发布视频</RouterLink>
        <RouterLink
          v-if="auth.isLoggedIn" class="notification-link" to="/notifications" title="通知"
          :aria-label="notifications.unreadCount ? `通知，${notifications.unreadCount} 条未读` : '通知'"
        >
          <AppIcon name="bell" :size="22" />
          <span v-if="notifications.unreadCount" class="notification-badge" aria-hidden="true">{{ notifications.unreadCount > 99 ? '99+' : notifications.unreadCount }}</span>
        </RouterLink>
        <RouterLink v-if="auth.isLoggedIn" class="top-profile" to="/account" aria-label="我的主页">
          <UserAvatar :username="username" :id="accountId" :size="34" />
        </RouterLink>
        <RouterLink v-else class="login-link" to="/account">登录</RouterLink>
      </div>
    </header>

    <main class="app-content" :class="{ full }">
      <slot v-if="full" />
      <div v-else class="container"><slot /></div>
    </main>

    <nav class="mobile-nav" aria-label="主导航">
      <RouterLink v-for="item in navigation" :key="item.to" class="mobile-link" :class="{ 'mobile-publish': item.to === '/video' }" :to="item.to">
        <AppIcon :name="item.icon" :size="21" />{{ item.label }}
      </RouterLink>
    </nav>

    <Toaster />
  </div>
</template>

<style scoped>
.app-shell {
  height: 100vh;
  height: 100dvh;
  display: grid;
  grid-template-columns: 208px minmax(0, 1fr);
  grid-template-rows: 68px minmax(0, 1fr);
  background: var(--bg);
}

.sidebar {
  grid-row: 1 / -1;
  display: flex;
  flex-direction: column;
  gap: 34px;
  padding: 17px 14px;
  background: var(--bg-soft);
  border-right: 1px solid var(--border);
}

.brand { display: inline-flex; width: fit-content; align-items: center; gap: 11px; padding-inline: 9px; font-size: 23px; font-weight: 850; white-space: nowrap; }
.brand-icon {
  width: 36px;
  height: 36px;
  flex: none;
  display: grid;
  place-items: center;
  border-radius: 11px;
  color: #161127;
  background: linear-gradient(145deg, #d0bfff, #9b7cf5);
}

.brand.compact { display: none; }
.sidebar-nav { display: grid; gap: 5px; }
.nav-link, .profile-link {
  display: flex;
  align-items: center;
  gap: 12px;
  min-height: 46px;
  padding: 8px 12px;
  border-radius: 10px;
  color: var(--muted);
  font-size: 14px;
  font-weight: 650;
}

.nav-link:hover, .profile-link:hover { background: var(--panel-2); color: var(--text); }
.nav-link.router-link-active { color: #d5c7ff; background: var(--accent-soft); }
.sidebar-account { margin-top: auto; border-top: 1px solid var(--border); padding-top: 13px; }
.profile-link { gap: 9px; padding-inline: 6px; }
.profile-link span { flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.profile-link svg { flex: none; }

.topbar {
  grid-column: 2;
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: center;
  gap: 22px;
  padding: 0 clamp(20px, 3vw, 44px);
  border-bottom: 1px solid var(--border);
}

.search {
  min-width: 0;
  width: min(100%, 440px);
  justify-self: center;
  display: flex;
  align-items: center;
  gap: 9px;
  min-height: 40px;
  padding-left: 13px;
  border: 1px solid var(--border);
  border-radius: 10px;
  background: var(--bg-soft);
  color: var(--muted);
}

.search:focus-within { border-color: var(--primary); }
.search > svg, .search button { flex: none; }
.search input { min-width: 0; padding: 7px 0; border: 0; background: transparent; box-shadow: none; font-size: 14px; }
.search input::-webkit-search-cancel-button { appearance: none; }
.search button { display: grid; min-height: 34px; place-items: center; }
.clear-search { padding: 0 2px; border: 0; background: transparent; color: var(--muted); }
.submit-search { margin: 2px; padding: 0 12px; border: 0; background: var(--panel-2); font-size: 13px; }
.submit-search svg { display: none; }
.top-actions { display: flex; align-items: center; gap: 11px; }
.notification-link { position: relative; display: grid; place-items: center; width: 40px; height: 40px; border-radius: 10px; color: var(--muted); }
.notification-link:hover, .notification-link.router-link-active { color: var(--primary); background: var(--accent-soft); }
.notification-badge {
  position: absolute;
  top: 1px;
  right: 0;
  min-width: 17px;
  padding: 0 4px;
  border-radius: 999px;
  background: var(--primary);
  color: var(--on-accent);
  font-size: 10px;
  font-weight: 800;
  line-height: 17px;
  text-align: center;
}
.publish-link, .login-link { display: inline-flex; align-items: center; justify-content: center; gap: 7px; min-height: 40px; padding: 0 14px; border-radius: 9px; font-size: 14px; font-weight: 750; white-space: nowrap; }
.publish-link { background: var(--primary); color: var(--on-accent); }
.publish-link:hover { background: #c9b8ff; color: var(--on-accent); }
.login-link { border: 1px solid var(--border); }
.top-profile { display: flex; align-items: center; }
.app-content { grid-column: 2; min-width: 0; min-height: 0; overflow: auto; }
.app-content.full { overflow: hidden; }
.mobile-nav { display: none; }

@media (max-width: 760px) {
  .app-shell { grid-template-columns: minmax(0, 1fr); grid-template-rows: 54px minmax(0, 1fr) auto; }
  .sidebar { display: none; }
  .topbar { grid-column: 1; grid-template-columns: auto minmax(0, 1fr) auto; gap: 10px; padding: 0 12px; }
  .brand.compact { display: inline-flex; padding: 0; gap: 6px; font-size: 18px; }
  .brand-icon { width: 29px; height: 29px; border-radius: 8px; }
  .search { min-height: 34px; padding-left: 8px; gap: 5px; }
  .search input { font-size: 16px; padding-block: 4px; }
  .search input::placeholder { font-size: 12px; }
  .search button { min-height: 28px; }
  .submit-search { padding: 0 3px; }
  .submit-search span, .publish-link { display: none; }
  .submit-search svg { display: block; }
  .login-link { border: 0; min-height: 34px; padding: 0 3px; }
  .app-content { grid-column: 1; }
  .top-actions { gap: 5px; }
  .notification-link { width: 34px; height: 36px; }
  .mobile-nav {
    grid-row: 3;
    display: flex;
    min-height: 56px;
    padding-bottom: env(safe-area-inset-bottom);
    background: var(--bg-soft);
    border-top: 1px solid var(--border);
  }
  .mobile-link { display: flex; flex: 1; flex-direction: column; align-items: center; justify-content: center; gap: 2px; color: var(--muted); font-size: 11px; }
  .mobile-link.router-link-active { color: var(--primary); }
  .mobile-publish svg { box-sizing: content-box; padding: 2px 7px; border-radius: 7px; background: var(--primary); color: var(--on-accent); }
}
</style>
