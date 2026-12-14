<script setup lang="ts">
import { reactive, ref } from 'vue'
import { useRouter } from 'vue-router'

import AppShell from '../components/AppShell.vue'
import { ApiError } from '../api/client'
import * as accountApi from '../api/account'
import { useToastStore } from '../stores/toast'

const router = useRouter()
const toast = useToastStore()

const busy = ref(false)
const form = reactive({ username: '', oldPassword: '', newPassword: '' })

async function submit() {
  if (busy.value) return
  const username = form.username.trim()
  const oldPassword = form.oldPassword.trim()
  const newPassword = form.newPassword.trim()
  if (!username || !oldPassword || !newPassword) {
    toast.error('请把信息填完整')
    return
  }

  busy.value = true
  try {
    await accountApi.changePassword(username, oldPassword, newPassword)
    toast.success('密码已修改，请重新登录')
    await router.push('/account')
  } catch (e) {
    const msg = e instanceof ApiError ? e.message : String(e)
    toast.error(msg)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <AppShell>
    <div class="card account-form">
      <h1>修改密码</h1>
      <form @submit.prevent="submit">
        <div>
          <label for="password-username">用户名</label>
          <input id="password-username" v-model.trim="form.username" autocomplete="username" required />
        </div>
        <div>
          <label for="old-password">当前密码</label>
          <input id="old-password" v-model.trim="form.oldPassword" type="password" autocomplete="current-password" required />
        </div>
        <div>
          <label for="new-password">新密码</label>
          <input id="new-password" v-model.trim="form.newPassword" type="password" autocomplete="new-password" required />
        </div>
        <button class="primary" type="submit" :disabled="busy">{{ busy ? '保存中…' : '保存新密码' }}</button>
      </form>
      <div class="form-links"><RouterLink to="/account">返回账号</RouterLink></div>
    </div>
  </AppShell>
</template>

