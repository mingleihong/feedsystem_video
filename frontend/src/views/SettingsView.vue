<script setup lang="ts">
import { computed, nextTick, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'

import AppShell from '../components/AppShell.vue'
import UserAvatar from '../components/UserAvatar.vue'
import { ApiError } from '../api/client'
import * as accountApi from '../api/account'
import { useAuthStore } from '../stores/auth'
import { useToastStore } from '../stores/toast'

const router = useRouter()
const auth = useAuthStore()
const toast = useToastStore()

const busy = ref(false)

const me = computed(() => ({
  id: auth.claims?.account_id ?? 0,
  username: auth.claims?.username ?? '',
}))

const rename = reactive({
  open: false,
  newUsername: '',
})

async function openRename() {
  if (!auth.isLoggedIn) return
  rename.open = true
  rename.newUsername = me.value.username
  await nextTick()
}

async function submitRename() {
  if (!auth.isLoggedIn) return
  if (busy.value) return
  const newUsername = rename.newUsername.trim()
  if (!newUsername) {
    toast.error('请输入新用户名')
    return
  }

  busy.value = true
  try {
    const res = await accountApi.rename(newUsername)
    auth.setToken(res.token)
    rename.open = false
    toast.success('用户名已更新')
  } catch (e) {
    const msg = e instanceof ApiError ? e.message : String(e)
    toast.error(msg)
  } finally {
    busy.value = false
  }
}

async function goLogin() {
  await router.push('/account')
}

async function goChangePassword() {
  await router.push('/account/change-password')
}

async function onLogout() {
  if (!auth.isLoggedIn) return
  if (busy.value) return
  if (!window.confirm('确认退出登录？')) return

  busy.value = true
  try {
    await accountApi.logout()
  } catch (e) {
    const msg = e instanceof ApiError ? e.message : String(e)
    toast.error(`登出失败：${msg}`)
  } finally {
    auth.clearTokens()
    rename.open = false
    toast.info('已退出登录')
    busy.value = false
    await router.push('/')
  }
}
</script>

<template>
  <AppShell>
    <div class="settings">
      <h1>账号设置</h1>
      <div v-if="!auth.isLoggedIn" class="card">
        <p>登录后即可管理账号</p>
        <button class="primary" type="button" @click="goLogin">去登录</button>
      </div>
      <template v-else>
        <div class="card">
          <div class="row settings-row">
            <div class="row">
              <UserAvatar :username="me.username" :id="me.id" :size="46" />
              <div>
                <div class="subtle">用户名</div>
                <strong>@{{ me.username }}</strong>
              </div>
            </div>
            <button type="button" :disabled="busy" @click="openRename">修改用户名</button>
          </div>
          <form v-if="rename.open" class="rename" @submit.prevent="submitRename">
            <label for="settings-username">新用户名</label>
            <input id="settings-username" v-model.trim="rename.newUsername" required />
            <div class="row">
              <button type="button" :disabled="busy" @click="rename.open = false">取消</button>
              <button class="primary" type="submit" :disabled="busy">保存</button>
            </div>
          </form>
        </div>
        <div class="card">
          <h2 class="title">账号安全</h2>
          <div class="row">
            <button type="button" :disabled="busy" @click="goChangePassword">修改密码</button>
            <button class="danger" type="button" :disabled="busy" @click="onLogout">退出登录</button>
          </div>
        </div>
      </template>
    </div>
  </AppShell>
</template>

<style scoped>
.settings { max-width: 690px; margin-inline: auto; }
.settings h1 { margin: 0 0 18px; font-size: 25px; }
.settings-row { justify-content: space-between; }
.rename { margin-top: 16px; }
.rename .row { justify-content: end; margin-top: 12px; }
</style>

