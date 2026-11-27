<template>
  <div class="min-h-screen flex items-center justify-center bg-slate-100 dark:bg-slate-900 px-4">
    <div class="max-w-md w-full glass-panel p-10 space-y-8">
      <div class="text-center">
        <h2 class="text-3xl font-extrabold text-slate-900 dark:text-white">{{ needsSetup ? t('login.setup.title') : t('login.title') }}</h2>
        <p class="mt-2 text-sm text-slate-600 dark:text-slate-400">{{ needsSetup ? t('login.setup.subtitle') : t('login.subtitle') }}</p>
      </div>
      <form class="mt-8 space-y-6" @submit.prevent="handleSubmit">
        <div v-if="error" class="bg-red-50 dark:bg-red-900/20 text-red-600 dark:text-red-400 p-3 rounded-lg text-sm text-center">
          {{ error }}
        </div>
        <div class="space-y-4">
          <div>
            <label for="username" class="sr-only">Username</label>
            <input v-model="username" id="username" name="username" type="text" required class="appearance-none rounded-xl relative block w-full px-4 py-3 border border-slate-300 dark:border-slate-700 bg-white/50 dark:bg-slate-800/50 text-slate-900 dark:text-white focus:outline-none focus:ring-mail-blue-500 focus:border-mail-blue-500 sm:text-sm" :placeholder="needsSetup ? t('login.setup.username_placeholder') : t('login.username')" />
          </div>
          <div>
            <label for="password" class="sr-only">Password</label>
            <input v-model="password" id="password" name="password" type="password" required :minlength="needsSetup ? 8 : undefined" class="appearance-none rounded-xl relative block w-full px-4 py-3 border border-slate-300 dark:border-slate-700 bg-white/50 dark:bg-slate-800/50 text-slate-900 dark:text-white focus:outline-none focus:ring-mail-blue-500 focus:border-mail-blue-500 sm:text-sm" :placeholder="t('login.password')" />
          </div>
          <div v-if="needsSetup">
            <label for="confirmPassword" class="sr-only">Confirm Password</label>
            <input v-model="confirmPassword" id="confirmPassword" name="confirmPassword" type="password" required minlength="8" class="appearance-none rounded-xl relative block w-full px-4 py-3 border border-slate-300 dark:border-slate-700 bg-white/50 dark:bg-slate-800/50 text-slate-900 dark:text-white focus:outline-none focus:ring-mail-blue-500 focus:border-mail-blue-500 sm:text-sm" :placeholder="t('login.setup.confirm_password')" />
          </div>
        </div>

        <div>
          <button :disabled="loading" type="submit" class="group relative w-full flex justify-center py-3 px-4 border border-transparent text-sm font-bold rounded-xl text-white bg-mail-blue-600 hover:bg-mail-blue-700 focus:outline-none focus:ring-2 focus:ring-offset-2 focus:ring-mail-blue-500 transition-all disabled:opacity-50">
            {{ loading ? (needsSetup ? t('login.setup.loading') : t('login.loading')) : (needsSetup ? t('login.setup.button') : t('login.button')) }}
          </button>
        </div>
      </form>
    </div>
  </div>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { useAuthStore } from '@/store/auth'
import { useI18n } from 'vue-i18n'

const router = useRouter()
const authStore = useAuthStore()
const { t } = useI18n()

const username = ref('')
const password = ref('')
const confirmPassword = ref('')
const error = ref('')
const loading = ref(false)
const needsSetup = ref(false)

onMounted(async () => {
  try {
    needsSetup.value = await authStore.checkSetupStatus()
  } catch (err) {
    // При ошибке проверки остаёмся в обычном режиме входа
    needsSetup.value = false
  }
})

const handleSubmit = async () => {
  error.value = ''

  if (needsSetup.value) {
    if (password.value.length < 8) {
      error.value = t('login.setup.errors.password_min')
      return
    }
    if (password.value !== confirmPassword.value) {
      error.value = t('login.setup.errors.password_mismatch')
      return
    }
  }

  loading.value = true

  try {
    if (needsSetup.value) {
      await authStore.setupAdmin(username.value.trim(), password.value)
    } else {
      await authStore.login(username.value.trim(), password.value)
    }
    router.push('/')
  } catch (err) {
    if (needsSetup.value && err.response?.status === 403) {
      needsSetup.value = false
      error.value = t('login.setup.errors.already_configured')
    } else if (err.response?.status === 401) {
      error.value = t('login.errors.invalid')
    } else {
      error.value = t('login.errors.server')
    }
  } finally {
    loading.value = false
  }
}
</script>
