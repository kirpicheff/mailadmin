<template>
  <div class="fixed inset-0 bg-slate-950/60 backdrop-blur-md flex items-center justify-center p-4 z-[100]">
    <div class="bg-white dark:bg-slate-900 rounded-[32px] w-full max-w-2xl shadow-2xl border border-white/10 dark:border-slate-800/50 animate-in zoom-in duration-300 overflow-hidden flex flex-col max-h-[90vh]">
      <!-- Заголовок -->
      <div class="px-8 py-6 flex justify-between items-center bg-slate-50/50 dark:bg-slate-800/30 border-b border-slate-100 dark:border-slate-800/50 flex-shrink-0">
        <div class="flex items-center gap-3">
          <div class="w-11 h-11 rounded-2xl bg-amber-500 text-white flex items-center justify-center shadow-lg shadow-amber-500/20">
            <svg class="w-6 h-6" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M15 7a2 2 0 012 2m4 0a6 6 0 01-7.743 5.743L11 17H9v2H7v2H4a1 1 0 01-1-1v-2.586a1 1 0 01.293-.707l5.964-5.964A6 6 0 1121 9z" />
            </svg>
          </div>
          <div>
            <h3 class="text-xl font-extrabold text-slate-900 dark:text-white tracking-tight">
              {{ t('app_password.title') }}
            </h3>
            <p class="text-[11px] font-bold text-slate-400 break-all">{{ username }}</p>
          </div>
        </div>
        <button @click="$emit('close')" class="text-slate-400 hover:text-slate-600 dark:hover:text-white transition-all bg-white dark:bg-slate-800 p-2 rounded-xl shadow-sm border border-slate-100 dark:border-slate-700 hover:scale-110 active:scale-95">
          <svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2.5" d="M6 18L18 6M6 6l12 12" /></svg>
        </button>
      </div>

      <!-- Содержимое -->
      <div class="overflow-y-auto flex-1 p-8 space-y-6">
        <!-- Загрузка -->
        <div v-if="loadingList" class="py-10 text-center">
          <div class="inline-flex items-center gap-3 px-6 py-3 rounded-2xl bg-slate-100 dark:bg-slate-800 text-mail-blue-600 font-bold text-xs uppercase tracking-widest">
            <svg class="animate-spin h-4 w-4" xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 24 24">
              <circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4"></circle>
              <path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"></path>
            </svg>
            <span>{{ t('common.loading') }}</span>
          </div>
        </div>

        <template v-else>
          <!-- Сообщения об успехе или ошибке -->
          <div v-if="successMessage" class="p-3.5 rounded-2xl bg-emerald-500/10 border border-emerald-500/20 text-emerald-700 dark:text-emerald-300 text-xs font-bold">
            {{ successMessage }}
          </div>
          <div v-if="errorMessage" class="p-3.5 rounded-2xl bg-red-500/10 border border-red-500/20 text-red-600 dark:text-red-400 text-xs font-bold">
            {{ errorMessage }}
          </div>

          <!-- Список существующих паролей приложений -->
          <div class="space-y-3">
            <div class="flex items-center justify-between">
              <h4 class="text-[10px] font-black uppercase tracking-widest text-slate-400">
                {{ t('app_password.list_title') }} ({{ items.length }})
              </h4>
            </div>

            <div
              v-if="items.length === 0"
              class="p-6 rounded-2xl border border-dashed border-slate-200 dark:border-slate-800 bg-slate-50/40 dark:bg-slate-800/20 text-center text-xs font-bold text-slate-400"
            >
              {{ t('app_password.status_not_set') }}
            </div>

            <div v-else class="space-y-2.5">
              <div
                v-for="item in items"
                :key="item.id"
                class="p-4 rounded-2xl border border-slate-200 dark:border-slate-800 bg-slate-50/60 dark:bg-slate-800/30 flex flex-wrap items-center justify-between gap-4"
              >
                <div class="space-y-1 min-w-0">
                  <div class="flex items-center gap-2.5 flex-wrap">
                    <span class="text-sm font-extrabold text-slate-900 dark:text-white truncate">
                      {{ item.label || t('app_password.no_label') }}
                    </span>
                    <span
                      v-if="item.active"
                      class="px-2 py-0.5 rounded-full text-[10px] font-black uppercase tracking-widest bg-emerald-500/15 text-emerald-600 dark:text-emerald-400 border border-emerald-500/20"
                    >
                      {{ t('app_password.status_active') }}
                    </span>
                    <span
                      v-else
                      class="px-2 py-0.5 rounded-full text-[10px] font-black uppercase tracking-widest bg-amber-500/15 text-amber-600 dark:text-amber-400 border border-amber-500/20"
                    >
                      {{ t('app_password.status_disabled') }}
                    </span>
                  </div>
                  <div class="text-[11px] font-medium text-slate-400">
                    {{ t('app_password.updated_at') }}: {{ formatDateTime(item.updated_at) }}
                  </div>
                </div>

                <div class="flex items-center gap-3 flex-shrink-0">
                  <button
                    type="button"
                    @click="toggleActive(item)"
                    :disabled="busyId === item.id || busyCreate"
                    :class="item.active ? 'bg-green-500' : 'bg-slate-300 dark:bg-slate-700'"
                    class="relative inline-flex h-6 w-11 items-center rounded-full transition-colors active:scale-95 disabled:opacity-50"
                    :title="t('app_password.toggle_hint')"
                  >
                    <span :class="item.active ? 'translate-x-6' : 'translate-x-1'" class="inline-block h-4 w-4 transform rounded-full bg-white transition-transform" />
                  </button>
                  <button
                    type="button"
                    @click="deleteAppPassword(item)"
                    :disabled="busyId === item.id || busyCreate"
                    class="px-3 py-1.5 rounded-xl bg-red-500/10 hover:bg-red-500 text-red-600 hover:text-white border border-red-500/20 text-[10px] font-black uppercase tracking-widest transition-all active:scale-95 disabled:opacity-50"
                  >
                    {{ t('common.delete') }}
                  </button>
                </div>
              </div>
            </div>
          </div>

          <!-- Форма добавления нового пароля приложения -->
          <div class="pt-4 border-t border-slate-100 dark:border-slate-800">
            <h4 class="text-[10px] font-black uppercase tracking-widest text-slate-400 mb-4">
              {{ t('app_password.add_section_title') }}
            </h4>

            <form @submit.prevent="createAppPassword" class="space-y-4">
              <div>
                <label class="block text-[10px] font-black uppercase tracking-widest text-slate-400 mb-1.5 ml-1">
                  {{ t('app_password.label_field') }}
                </label>
                <input
                  v-model="form.label"
                  type="text"
                  maxlength="100"
                  :placeholder="t('app_password.label_placeholder')"
                  class="w-full px-5 py-3.5 rounded-2xl border-2 border-slate-100 dark:border-slate-800 bg-slate-50/50 dark:bg-slate-800/30 text-slate-900 dark:text-white focus:border-mail-blue-500 transition-all outline-none font-bold"
                />
              </div>

              <div>
                <label class="block text-[10px] font-black uppercase tracking-widest text-slate-400 mb-1.5 ml-1">
                  {{ t('app_password.password_label') }}
                </label>
                <div class="flex gap-2">
                  <div class="relative flex-1">
                    <input
                      v-model="form.password"
                      :type="showPassword ? 'text' : 'password'"
                      :placeholder="t('app_password.password_placeholder')"
                      required
                      autocomplete="new-password"
                      class="w-full pl-5 pr-12 py-3.5 rounded-2xl border-2 border-slate-100 dark:border-slate-800 bg-slate-50/50 dark:bg-slate-800/30 text-slate-900 dark:text-white focus:border-mail-blue-500 transition-all outline-none font-bold font-mono"
                    />
                    <button
                      type="button"
                      @click="showPassword = !showPassword"
                      class="absolute right-4 top-3.5 text-slate-400 hover:text-mail-blue-500 transition-colors"
                    >
                      <svg v-if="showPassword" class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M15 12a3 3 0 11-6 0 3 3 0 016 0z" /><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M2.458 12C3.732 7.943 7.523 5 12 5c4.478 0 8.268 2.943 9.542 7-1.274 4.057-5.064 7-9.542 7-4.477 0-8.268-2.943-9.542-7z" /></svg>
                      <svg v-else class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M13.875 18.825A10.05 10.05 0 0112 19c-4.478 0-8.268-2.943-9.542-7a10.025 10.025 0 014.132-5.411m0 0L4 4m5.352 5.352a3 3 0 004.293 4.293M11.25 11.25l.041-.041m-2.141 2.141L12 12m4.242 4.242L18 18" /></svg>
                    </button>
                  </div>

                  <!-- Кнопка генерации -->
                  <button
                    type="button"
                    @click="generatePassword"
                    class="px-4 bg-slate-100 dark:bg-slate-800 text-slate-600 dark:text-slate-300 rounded-2xl hover:bg-slate-200 dark:hover:bg-slate-700 transition-all border border-slate-200 dark:border-slate-700 active:scale-95 shadow-sm flex items-center gap-1.5 text-xs font-bold"
                    :title="t('app_password.generate_btn')"
                  >
                    <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 4v5h.582m15.356 2A8.001 8.001 0 004.582 9m0 0H9m11 11v-5h-.581m0 0a8.003 8.003 0 01-15.357-2m15.357-2H15" /></svg>
                    <span class="hidden sm:inline">{{ t('app_password.generate_btn') }}</span>
                  </button>

                  <!-- Кнопка копирования -->
                  <button
                    type="button"
                    @click="copyPassword"
                    :disabled="!form.password"
                    :class="copied ? 'bg-emerald-500 text-white border-emerald-500' : 'bg-slate-100 dark:bg-slate-800 text-slate-600 dark:text-slate-300 hover:bg-slate-200 dark:hover:bg-slate-700 border-slate-200 dark:border-slate-700'"
                    class="px-4 rounded-2xl transition-all border active:scale-95 shadow-sm disabled:opacity-40 flex items-center gap-1.5 text-xs font-bold"
                    :title="t('app_password.copy_btn')"
                  >
                    <svg v-if="copied" class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2.5" d="M5 13l4 4L19 7" /></svg>
                    <svg v-else class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M8 16H6a2 2 0 01-2-2V6a2 2 0 012-2h8a2 2 0 012 2v2m-6 12h8a2 2 0 002-2v-8a2 2 0 00-2-2h-8a2 2 0 00-2 2v8a2 2 0 002 2z" /></svg>
                  </button>
                </div>
                <PasswordStrength :password="form.password" />
                <p class="text-[11px] text-slate-400 mt-1.5 ml-1">
                  {{ t('app_password.copy_hint') }}
                </p>
              </div>

              <!-- Переключатель активности -->
              <div class="flex items-center justify-between bg-slate-50/40 dark:bg-slate-800/20 p-4 rounded-2xl border border-slate-100 dark:border-slate-800/50">
                <div class="flex flex-col">
                  <span class="text-sm font-bold text-slate-700 dark:text-slate-300">{{ t('app_password.active_on_create') }}</span>
                  <span class="text-[10px] text-slate-400 uppercase font-black">{{ t('app_password.toggle_hint') }}</span>
                </div>
                <button
                  type="button"
                  @click="form.active = !form.active"
                  :class="form.active ? 'bg-green-500' : 'bg-slate-300 dark:bg-slate-700'"
                  class="relative inline-flex h-6 w-11 items-center rounded-full transition-colors active:scale-95"
                >
                  <span :class="form.active ? 'translate-x-6' : 'translate-x-1'" class="inline-block h-4 w-4 transform rounded-full bg-white transition-transform" />
                </button>
              </div>

              <!-- Кнопки -->
              <div class="flex gap-4 pt-2">
                <button
                  type="submit"
                  :disabled="busyCreate || !form.password.trim()"
                  class="flex-1 py-4 bg-mail-blue-600 text-white rounded-2xl font-black uppercase tracking-widest text-xs hover:bg-mail-blue-700 shadow-xl shadow-mail-blue-500/30 transition-all active:scale-95 disabled:opacity-50"
                >
                  {{ busyCreate ? t('common.loading') : t('app_password.add_btn') }}
                </button>
                <button
                  type="button"
                  @click="$emit('close')"
                  class="px-8 py-4 bg-slate-100 dark:bg-slate-800 text-slate-500 rounded-2xl font-black uppercase tracking-widest text-xs hover:bg-slate-200 dark:hover:bg-slate-700 transition-all"
                >
                  {{ t('app_password.close_btn') }}
                </button>
              </div>
            </form>
          </div>
        </template>
      </div>
    </div>
  </div>
</template>

<script setup>
import { ref, reactive, onMounted } from 'vue'
import api from '@/api/axios'
import PasswordStrength from '@/components/PasswordStrength.vue'
import { useI18n } from 'vue-i18n'

const { t, locale } = useI18n()

const props = defineProps({
  username: {
    type: String,
    required: true
  }
})

const emit = defineEmits(['close', 'updated'])

const loadingList = ref(true)
const busyCreate = ref(false)
const busyId = ref(null)
const showPassword = ref(false)
const copied = ref(false)
const successMessage = ref('')
const errorMessage = ref('')
const items = ref([])

const form = reactive({
  password: '',
  label: '',
  active: true
})

const clearMessages = () => {
  successMessage.value = ''
  errorMessage.value = ''
}

const fetchList = async () => {
  loadingList.value = true
  clearMessages()
  try {
    const { data } = await api.get(`/mailboxes/${encodeURIComponent(props.username)}/app-passwords`)
    items.value = Array.isArray(data) ? data : []
  } catch (err) {
    items.value = []
    errorMessage.value = err.response?.data?.error || t('app_password.errors.load')
  } finally {
    loadingList.value = false
  }
}

const generatePassword = () => {
  const charset = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghjkmnpqrstuvwxyz23456789@#$%&*-_'
  const len = 16
  let res = ''
  if (window.crypto && window.crypto.getRandomValues) {
    const arr = new Uint32Array(len)
    window.crypto.getRandomValues(arr)
    for (let i = 0; i < len; i++) {
      res += charset.charAt(arr[i] % charset.length)
    }
  } else {
    for (let i = 0; i < len; i++) {
      res += charset.charAt(Math.floor(Math.random() * charset.length))
    }
  }
  form.password = res
  showPassword.value = true
  copied.value = false
}

const copyPassword = async () => {
  if (!form.password) return
  try {
    if (navigator.clipboard && navigator.clipboard.writeText) {
      await navigator.clipboard.writeText(form.password)
    } else {
      const textarea = document.createElement('textarea')
      textarea.value = form.password
      textarea.style.position = 'fixed'
      textarea.style.opacity = '0'
      document.body.appendChild(textarea)
      textarea.select()
      document.execCommand('copy')
      document.body.removeChild(textarea)
    }
    copied.value = true
    setTimeout(() => {
      copied.value = false
    }, 2000)
  } catch (err) {
    errorMessage.value = t('app_password.errors.copy')
  }
}

const createAppPassword = async () => {
  clearMessages()
  if (!form.password || !form.password.trim()) {
    errorMessage.value = t('app_password.errors.empty_password')
    return
  }

  busyCreate.value = true
  try {
    const payload = {
      password: form.password,
      label: (form.label || '').trim(),
      active: form.active
    }
    const { data } = await api.post(`/mailboxes/${encodeURIComponent(props.username)}/app-passwords`, payload)
    if (data && data.id) {
      items.value = [data, ...items.value]
    } else {
      await fetchList()
    }
    form.label = ''
    form.password = ''
    form.active = true
    showPassword.value = false
    copied.value = false
    successMessage.value = t('app_password.saved_success')
    emit('updated')
  } catch (err) {
    errorMessage.value = err.response?.data?.error || t('app_password.errors.save')
  } finally {
    busyCreate.value = false
  }
}

const toggleActive = async (item) => {
  if (!item || !item.id) return
  clearMessages()
  busyId.value = item.id
  try {
    const nextActive = !item.active
    const { data } = await api.patch(
      `/mailboxes/${encodeURIComponent(props.username)}/app-passwords/${item.id}/status`,
      { active: nextActive }
    )
    const idx = items.value.findIndex(x => x.id === item.id)
    if (idx !== -1 && data) {
      items.value[idx] = data
    }
    successMessage.value = nextActive ? t('app_password.enabled_success') : t('app_password.disabled_success')
    emit('updated')
  } catch (err) {
    errorMessage.value = err.response?.data?.error || t('app_password.errors.status')
  } finally {
    busyId.value = null
  }
}

const deleteAppPassword = async (item) => {
  if (!item || !item.id) return
  const targetName = item.label ? `${item.label} (${props.username})` : props.username
  if (!confirm(t('app_password.delete_confirm', { address: targetName }))) return
  clearMessages()
  busyId.value = item.id
  try {
    await api.delete(`/mailboxes/${encodeURIComponent(props.username)}/app-passwords/${item.id}`)
    items.value = items.value.filter(x => x.id !== item.id)
    successMessage.value = t('app_password.deleted_success')
    emit('updated')
  } catch (err) {
    errorMessage.value = err.response?.data?.error || t('app_password.errors.delete')
  } finally {
    busyId.value = null
  }
}

const formatDateTime = (dateStr) => {
  if (!dateStr || typeof dateStr !== 'string' || dateStr.startsWith('0001')) return '—'
  const date = new Date(dateStr)
  if (Number.isNaN(date.getTime())) return '—'
  return date.toLocaleString(locale.value === 'ru' ? 'ru-RU' : 'en-US', {
    day: '2-digit',
    month: '2-digit',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit'
  })
}

onMounted(fetchList)
</script>
