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
const form = reactive({ username: '', password: '' })

async function submit() {
  if (busy.value) return
  const username = form.username.trim()
  const password = form.password.trim()
  if (!username || !password) {
    toast.error('请输入用户名和密码')
    return
  }

  busy.value = true
  try {
    await accountApi.register(username, password)
    toast.success('注册成功，请登录')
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
      <h1>注册账号</h1>
      <form @submit.prevent="submit">
        <div>
          <label for="register-username">用户名</label>
          <input id="register-username" v-model.trim="form.username" autocomplete="username" required />
        </div>
        <div>
          <label for="register-password">密码</label>
          <input id="register-password" v-model.trim="form.password" type="password" autocomplete="new-password" required />
        </div>
        <button class="primary" type="submit" :disabled="busy">{{ busy ? '注册中…' : '注册' }}</button>
      </form>
      <div class="form-links"><RouterLink to="/account">返回登录</RouterLink></div>
    </div>
  </AppShell>
</template>

