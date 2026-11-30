<template>
  <div class="fixed inset-0 bg-slate-950/60 backdrop-blur-xl flex items-center justify-center p-4 z-[70]">
    <div class="bg-white dark:bg-slate-900 rounded-[40px] w-full max-w-4xl shadow-2xl border border-white/10 dark:border-slate-800/50 animate-in zoom-in duration-300 overflow-hidden flex flex-col max-h-[92vh]">

      <!-- Header -->
      <div class="px-8 py-6 flex justify-between items-center bg-slate-50/50 dark:bg-slate-800/30 border-b border-slate-100 dark:border-slate-800/50 shrink-0">
        <div class="flex items-center gap-4">
          <div class="w-12 h-12 rounded-3xl bg-emerald-600 text-white flex items-center justify-center shadow-xl shadow-emerald-600/20">
            <svg class="w-6 h-6" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 16v1a3 3 0 003 3h10a3 3 0 003-3v-1m-4-8l-4-4m0 0L8 8m4-4v12" />
            </svg>
          </div>
          <div>
            <h3 class="text-xl font-black text-slate-900 dark:text-white tracking-tight">{{ t('mailboxes.import_modal.title') }}</h3>
            <p class="text-xs font-bold text-slate-400 uppercase tracking-widest mt-0.5">{{ t('mailboxes.import_modal.subtitle', { domain: domain || '-' }) }}</p>
          </div>
        </div>
        <button @click="handleClose" class="text-slate-400 hover:text-slate-600 dark:hover:text-white transition-all bg-white dark:bg-slate-800 p-3 rounded-2xl shadow-sm border border-slate-100 dark:border-slate-700 hover:scale-110 active:scale-95">
          <svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2.5" d="M6 18L18 6M6 6l12 12" /></svg>
        </button>
      </div>

      <!-- Body -->
      <div class="p-8 space-y-6 overflow-y-auto flex-1">

        <!-- Шаг 1: Ввод данных (показываем, если ещё нет отчёта) -->
        <template v-if="!importResult">
          <div class="space-y-3">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <label class="block text-[10px] font-black uppercase tracking-widest text-slate-400 ml-1">
                {{ t('mailboxes.import_modal.source_label') }}
              </label>
              <div class="flex items-center gap-2">
                <label class="cursor-pointer px-4 py-2 bg-slate-100 dark:bg-slate-800 hover:bg-slate-200 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-200 rounded-xl text-[10px] font-black uppercase tracking-widest transition-all flex items-center gap-2">
                  <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M7 16a4 4 0 01-.88-7.903A5 5 0 1115.9 6L16 6a5 5 0 011 9.9M15 13l-3-3m0 0l-3 3m3-3v12" /></svg>
                  {{ t('mailboxes.import_modal.upload_file') }}
                  <input type="file" accept=".csv,.txt,.tsv" class="hidden" @change="onFileChange" />
                </label>
                <button v-if="rawText" type="button" @click="clearInput" class="px-3 py-2 text-[10px] font-black uppercase tracking-widest text-slate-400 hover:text-rose-500 transition-colors">
                  {{ t('mailboxes.import_modal.clear') }}
                </button>
              </div>
            </div>

            <textarea
              v-model="rawText"
              rows="5"
              :placeholder="t('mailboxes.import_modal.paste_hint')"
              class="w-full px-5 py-4 rounded-3xl border-2 border-slate-100 dark:border-slate-800 bg-slate-50/50 dark:bg-slate-800/30 text-slate-900 dark:text-white focus:border-emerald-500 transition-all outline-none font-mono text-xs leading-relaxed"
            ></textarea>
          </div>

          <!-- Маппинг колонок -->
          <div v-if="parsedRows.length > 0" class="p-5 bg-slate-50/70 dark:bg-slate-800/30 rounded-3xl border border-slate-100 dark:border-slate-800 space-y-4">
            <div class="flex flex-wrap items-center justify-between gap-3">
              <span class="text-xs font-black uppercase tracking-widest text-slate-700 dark:text-slate-200">
                {{ t('mailboxes.import_modal.mapping_title') }} ({{ parsedRows.length }} {{ t('mailboxes.import_modal.rows_detected') }})
              </span>
              <label class="flex items-center gap-2 text-xs font-bold text-slate-600 dark:text-slate-300 cursor-pointer select-none">
                <input type="checkbox" v-model="hasHeader" class="rounded border-slate-300 text-emerald-600 focus:ring-emerald-500" />
                {{ t('mailboxes.import_modal.has_header') }}
              </label>
            </div>

            <div class="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-5 gap-3">
              <div class="space-y-1">
                <label class="block text-[10px] font-black uppercase tracking-widest text-slate-400">{{ t('mailboxes.import_modal.col_email') }} *</label>
                <select v-model.number="colMap.email" class="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900 text-xs font-bold text-slate-900 dark:text-white outline-none">
                  <option v-for="(col, idx) in columnOptions" :key="idx" :value="idx">{{ col }}</option>
                </select>
              </div>
              <div class="space-y-1">
                <label class="block text-[10px] font-black uppercase tracking-widest text-slate-400">{{ t('mailboxes.import_modal.col_first_name') }}</label>
                <select v-model.number="colMap.firstName" class="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900 text-xs font-bold text-slate-900 dark:text-white outline-none">
                  <option :value="-1">—</option>
                  <option v-for="(col, idx) in columnOptions" :key="idx" :value="idx">{{ col }}</option>
                </select>
              </div>
              <div class="space-y-1">
                <label class="block text-[10px] font-black uppercase tracking-widest text-slate-400">{{ t('mailboxes.import_modal.col_last_name') }}</label>
                <select v-model.number="colMap.lastName" class="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900 text-xs font-bold text-slate-900 dark:text-white outline-none">
                  <option :value="-1">—</option>
                  <option v-for="(col, idx) in columnOptions" :key="idx" :value="idx">{{ col }}</option>
                </select>
              </div>
              <div class="space-y-1">
                <label class="block text-[10px] font-black uppercase tracking-widest text-slate-400">{{ t('mailboxes.import_modal.col_password') }}</label>
                <select v-model.number="colMap.password" class="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900 text-xs font-bold text-slate-900 dark:text-white outline-none">
                  <option :value="-1">{{ t('mailboxes.import_modal.auto_generate') }}</option>
                  <option v-for="(col, idx) in columnOptions" :key="idx" :value="idx">{{ col }}</option>
                </select>
              </div>
              <div class="space-y-1">
                <label class="block text-[10px] font-black uppercase tracking-widest text-slate-400">{{ t('mailboxes.import_modal.col_quota') }}</label>
                <select v-model.number="colMap.quota" class="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900 text-xs font-bold text-slate-900 dark:text-white outline-none">
                  <option :value="-1">{{ t('mailboxes.import_modal.use_default') }}</option>
                  <option v-for="(col, idx) in columnOptions" :key="idx" :value="idx">{{ col }}</option>
                </select>
              </div>
            </div>
          </div>

          <!-- Настройки по умолчанию -->
          <div class="grid grid-cols-1 md:grid-cols-3 gap-4">
            <div class="space-y-2">
              <label class="block text-[10px] font-black uppercase tracking-widest text-slate-400 ml-1">{{ t('mailboxes.import_modal.default_quota') }}</label>
              <input v-model.number="defaults.quota" type="number" min="0"
                class="w-full px-5 py-3 rounded-2xl border-2 border-slate-100 dark:border-slate-800 bg-slate-50/50 dark:bg-slate-800/30 text-slate-900 dark:text-white focus:border-emerald-500 transition-all outline-none font-bold text-sm" />
            </div>

            <div class="flex items-center justify-between p-4 bg-slate-50/50 dark:bg-slate-800/20 rounded-2xl border border-slate-100 dark:border-slate-800">
              <span class="text-xs font-black uppercase tracking-wider text-slate-700 dark:text-slate-200">{{ t('mailboxes.mass_modal.active_label') }}</span>
              <button type="button" @click="defaults.active = !defaults.active" :class="defaults.active ? 'bg-green-500' : 'bg-slate-200 dark:bg-slate-700'" class="relative inline-flex h-6 w-11 items-center rounded-full transition-all shrink-0">
                <span :class="defaults.active ? 'translate-x-6' : 'translate-x-1'" class="inline-block h-4 w-4 transform rounded-full bg-white transition-transform" />
              </button>
            </div>

            <div class="flex items-center justify-between p-4 bg-slate-50/50 dark:bg-slate-800/20 rounded-2xl border border-slate-100 dark:border-slate-800">
              <span class="text-xs font-black uppercase tracking-wider text-slate-700 dark:text-slate-200">{{ t('mailboxes.import_modal.skip_existing') }}</span>
              <button type="button" @click="defaults.skipExisting = !defaults.skipExisting" :class="defaults.skipExisting ? 'bg-emerald-500' : 'bg-slate-200 dark:bg-slate-700'" class="relative inline-flex h-6 w-11 items-center rounded-full transition-all shrink-0">
                <span :class="defaults.skipExisting ? 'translate-x-6' : 'translate-x-1'" class="inline-block h-4 w-4 transform rounded-full bg-white transition-transform" />
              </button>
            </div>
          </div>

          <!-- Предпросмотр -->
          <div v-if="mappedItems.length > 0" class="space-y-3">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <span class="text-[10px] font-black uppercase tracking-widest text-slate-400 ml-1">
                {{ t('mailboxes.import_modal.preview_title') }}
              </span>
              <div class="flex items-center gap-3 text-xs font-bold">
                <span class="text-emerald-600">{{ t('mailboxes.import_modal.valid_count') }}: {{ validItemsCount }}</span>
                <span v-if="invalidItemsCount > 0" class="text-rose-500">{{ t('mailboxes.import_modal.invalid_count') }}: {{ invalidItemsCount }}</span>
              </div>
            </div>

            <div class="border border-slate-200 dark:border-slate-800 rounded-2xl overflow-hidden max-h-56 overflow-y-auto">
              <table class="w-full text-left border-collapse text-xs">
                <thead class="bg-slate-50 dark:bg-slate-800/70 sticky top-0 text-[10px] font-black uppercase tracking-widest text-slate-400">
                  <tr>
                    <th class="px-4 py-2.5">#</th>
                    <th class="px-4 py-2.5">Email</th>
                    <th class="px-4 py-2.5">{{ t('mailboxes.import_modal.preview_name') }}</th>
                    <th class="px-4 py-2.5">{{ t('mailboxes.import_modal.col_password') }}</th>
                    <th class="px-4 py-2.5">{{ t('mailboxes.import_modal.preview_status') }}</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-slate-100 dark:divide-slate-800">
                  <tr v-for="(item, idx) in previewSlice" :key="idx" class="hover:bg-slate-50/50 dark:hover:bg-slate-800/30">
                    <td class="px-4 py-2 text-slate-400 font-mono">{{ idx + 1 }}</td>
                    <td class="px-4 py-2 font-bold text-slate-800 dark:text-slate-200">{{ item.email }}</td>
                    <td class="px-4 py-2 text-slate-600 dark:text-slate-300">{{ item.name || '—' }}</td>
                    <td class="px-4 py-2 font-mono">
                      <span v-if="item.password" class="text-slate-600 dark:text-slate-300">{{ maskPassword(item.password) }}</span>
                      <span v-else class="text-amber-500 font-sans font-bold">{{ t('mailboxes.import_modal.auto_tag') }}</span>
                    </td>
                    <td class="px-4 py-2">
                      <span v-if="!item.valid" class="px-2 py-0.5 rounded-full bg-rose-500/10 text-rose-500 font-bold text-[10px]">{{ t('mailboxes.import_modal.err_email') }}</span>
                      <span v-else-if="item.shortPassword" class="px-2 py-0.5 rounded-full bg-amber-500/10 text-amber-600 font-bold text-[10px]">{{ t('mailboxes.import_modal.warn_short_pass') }}</span>
                      <span v-else class="px-2 py-0.5 rounded-full bg-emerald-500/10 text-emerald-600 font-bold text-[10px]">OK</span>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
            <p v-if="mappedItems.length > 50" class="text-[11px] text-slate-400 font-bold text-center">
              {{ t('mailboxes.import_modal.preview_limit', { total: mappedItems.length }) }}
            </p>
          </div>
        </template>

        <!-- Шаг 2: Результат импорта -->
        <template v-else>
          <div class="grid grid-cols-2 sm:grid-cols-4 gap-4">
            <div class="p-4 rounded-2xl bg-emerald-500/10 border border-emerald-500/20 text-center">
              <div class="text-2xl font-black text-emerald-600">{{ importResult.created }}</div>
              <div class="text-[10px] font-black uppercase tracking-widest text-emerald-600/80 mt-1">{{ t('mailboxes.import_modal.res_created') }}</div>
            </div>
            <div class="p-4 rounded-2xl bg-blue-500/10 border border-blue-500/20 text-center">
              <div class="text-2xl font-black text-blue-600">{{ importResult.updated }}</div>
              <div class="text-[10px] font-black uppercase tracking-widest text-blue-600/80 mt-1">{{ t('mailboxes.import_modal.res_updated') }}</div>
            </div>
            <div class="p-4 rounded-2xl bg-amber-500/10 border border-amber-500/20 text-center">
              <div class="text-2xl font-black text-amber-600">{{ importResult.skipped }}</div>
              <div class="text-[10px] font-black uppercase tracking-widest text-amber-600/80 mt-1">{{ t('mailboxes.import_modal.res_skipped') }}</div>
            </div>
            <div class="p-4 rounded-2xl bg-rose-500/10 border border-rose-500/20 text-center">
              <div class="text-2xl font-black text-rose-600">{{ importResult.failed }}</div>
              <div class="text-[10px] font-black uppercase tracking-widest text-rose-600/80 mt-1">{{ t('mailboxes.import_modal.res_failed') }}</div>
            </div>
          </div>

          <div class="border border-slate-200 dark:border-slate-800 rounded-2xl overflow-hidden max-h-72 overflow-y-auto">
            <table class="w-full text-left border-collapse text-xs">
              <thead class="bg-slate-50 dark:bg-slate-800/70 sticky top-0 text-[10px] font-black uppercase tracking-widest text-slate-400">
                <tr>
                  <th class="px-4 py-2.5">Email</th>
                  <th class="px-4 py-2.5">{{ t('mailboxes.import_modal.preview_name') }}</th>
                  <th class="px-4 py-2.5">{{ t('mailboxes.import_modal.preview_status') }}</th>
                  <th class="px-4 py-2.5">{{ t('mailboxes.import_modal.res_details') }}</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-100 dark:divide-slate-800">
                <tr v-for="(r, idx) in importResult.results" :key="idx">
                  <td class="px-4 py-2 font-bold text-slate-800 dark:text-slate-200">{{ r.email }}</td>
                  <td class="px-4 py-2 text-slate-600 dark:text-slate-300">{{ r.name || '—' }}</td>
                  <td class="px-4 py-2">
                    <span v-if="r.status === 'created'" class="px-2 py-0.5 rounded-full bg-emerald-500/10 text-emerald-600 font-bold text-[10px]">{{ t('mailboxes.import_modal.st_created') }}</span>
                    <span v-else-if="r.status === 'updated'" class="px-2 py-0.5 rounded-full bg-blue-500/10 text-blue-600 font-bold text-[10px]">{{ t('mailboxes.import_modal.st_updated') }}</span>
                    <span v-else-if="r.status === 'skipped'" class="px-2 py-0.5 rounded-full bg-amber-500/10 text-amber-600 font-bold text-[10px]">{{ t('mailboxes.import_modal.st_skipped') }}</span>
                    <span v-else class="px-2 py-0.5 rounded-full bg-rose-500/10 text-rose-500 font-bold text-[10px]">{{ t('mailboxes.import_modal.st_error') }}</span>
                  </td>
                  <td class="px-4 py-2 text-slate-500 font-mono">
                    <span v-if="r.generated_password">{{ t('mailboxes.import_modal.gen_pass') }}: {{ r.generated_password }}</span>
                    <span v-else>{{ r.message || '—' }}</span>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </template>

      </div>

      <!-- Footer -->
      <div class="px-8 py-6 bg-slate-50/50 dark:bg-slate-800/30 border-t border-slate-100 dark:border-slate-800/50 flex flex-wrap gap-3 justify-end shrink-0">
        <template v-if="!importResult">
          <button type="button" @click="handleClose" class="px-8 py-4 bg-slate-100 dark:bg-slate-800 text-slate-500 rounded-2xl font-black uppercase tracking-widest text-xs hover:bg-slate-200 dark:hover:bg-slate-700 transition-all">
            {{ t('common.cancel') }}
          </button>
          <button type="button" @click="runImport" :disabled="loading || validItemsCount === 0" class="px-8 py-4 bg-emerald-600 text-white rounded-2xl font-black uppercase tracking-widest text-xs hover:bg-emerald-700 shadow-xl shadow-emerald-600/20 transition-all disabled:opacity-50">
            {{ loading ? t('common.loading') : t('mailboxes.import_modal.run_button', { count: validItemsCount }) }}
          </button>
        </template>
        <template v-else>
          <button type="button" @click="downloadReport" class="px-6 py-4 bg-white dark:bg-slate-800 text-slate-800 dark:text-slate-200 border border-slate-200 dark:border-slate-700 rounded-2xl font-black uppercase tracking-widest text-xs hover:bg-slate-50 dark:hover:bg-slate-700 transition-all">
            {{ t('mailboxes.import_modal.download_report') }}
          </button>
          <button type="button" @click="handleClose" class="px-8 py-4 bg-slate-900 dark:bg-emerald-600 text-white rounded-2xl font-black uppercase tracking-widest text-xs hover:opacity-90 transition-all">
            {{ t('mailboxes.import_modal.done_button') }}
          </button>
        </template>
      </div>

    </div>
  </div>
</template>

<script setup>
import { ref, reactive, computed, watch } from 'vue'
import api from '@/api/axios'
import { useI18n } from 'vue-i18n'

const props = defineProps({
  domain: String
})

const emit = defineEmits(['close', 'save'])
const { t } = useI18n()

const loading = ref(false)
const rawText = ref('')
const hasHeader = ref(false)
const importResult = ref(null)

const defaults = reactive({
  quota: 1024,
  active: true,
  skipExisting: true
})

const colMap = reactive({
  email: 0,
  firstName: 1,
  lastName: 2,
  password: 3,
  quota: -1
})

// Определение разделителя и разбор CSV/TSV с поддержкой кавычек
const parseCSVText = (text) => {
  const lines = text.replace(/\r\n/g, '\n').replace(/\r/g, '\n').split('\n').filter(l => l.trim() !== '')
  if (lines.length === 0) return []

  const first = lines[0]
  let delimiter = ','
  if (first.includes('\t')) delimiter = '\t'
  else if (first.split(';').length > first.split(',').length) delimiter = ';'

  return lines.map(line => {
    const cells = []
    let current = ''
    let inQuotes = false
    for (let i = 0; i < line.length; i++) {
      const ch = line[i]
      if (ch === '"') {
        if (inQuotes && line[i + 1] === '"') {
          current += '"'
          i++
        } else {
          inQuotes = !inQuotes
        }
      } else if (ch === delimiter && !inQuotes) {
        cells.push(current.trim())
        current = ''
      } else {
        current += ch
      }
    }
    cells.push(current.trim())
    return cells
  })
}

const parsedRows = computed(() => parseCSVText(rawText.value))

const maxCols = computed(() => {
  if (parsedRows.value.length === 0) return 0
  return Math.max(...parsedRows.value.map(r => r.length))
})

const columnOptions = computed(() => {
  const firstRow = parsedRows.value[0] || []
  const opts = []
  for (let i = 0; i < maxCols.value; i++) {
    const sample = firstRow[i] ? ` (${firstRow[i].slice(0, 20)})` : ''
    opts.push(`#${i + 1}${sample}`)
  }
  return opts
})

// Автоопределение заголовка и колонок при изменении текста
watch(parsedRows, (rows) => {
  if (rows.length === 0) return
  const header = rows[0].map(c => c.toLowerCase())

  const looksLikeHeader = header.some(c =>
    ['email', 'e-mail', 'mail', 'почта', 'адрес', 'login', 'username', 'имя', 'фамилия', 'пароль', 'password', 'pass', 'name', 'surname'].includes(c)
  )
  hasHeader.value = looksLikeHeader

  if (looksLikeHeader) {
    const findIdx = (patterns) => header.findIndex(h => patterns.some(p => h === p || h.includes(p)))
    const emailIdx = findIdx(['email', 'e-mail', 'почта', 'адрес', 'username', 'login'])
    const fnIdx = findIdx(['имя', 'first_name', 'firstname', 'first name', 'name'])
    const lnIdx = findIdx(['фамилия', 'last_name', 'lastname', 'last name', 'surname'])
    const passIdx = findIdx(['пароль', 'password', 'pass'])
    const quotaIdx = findIdx(['квота', 'quota'])

    colMap.email = emailIdx >= 0 ? emailIdx : 0
    colMap.firstName = fnIdx
    colMap.lastName = lnIdx
    colMap.password = passIdx
    colMap.quota = quotaIdx
  } else {
    // По умолчанию: email, имя, фамилия, пароль
    const cols = maxCols.value
    colMap.email = 0
    colMap.firstName = cols > 1 ? 1 : -1
    colMap.lastName = cols > 2 ? 2 : -1
    colMap.password = cols > 3 ? 3 : -1
    colMap.quota = cols > 4 ? 4 : -1
  }
})

const dataRows = computed(() => {
  if (parsedRows.value.length === 0) return []
  return hasHeader.value ? parsedRows.value.slice(1) : parsedRows.value
})

const emailRegex = /^[^\s@]+@[^\s@]+\.[^\s@]+$/

const mappedItems = computed(() => {
  return dataRows.value.map(row => {
    let email = (row[colMap.email] || '').trim().toLowerCase()
    if (email && !email.includes('@') && props.domain) {
      email = `${email}@${props.domain}`
    }

    const first = colMap.firstName >= 0 ? (row[colMap.firstName] || '').trim() : ''
    const last = colMap.lastName >= 0 ? (row[colMap.lastName] || '').trim() : ''
    const name = [first, last].filter(Boolean).join(' ')

    const password = colMap.password >= 0 ? (row[colMap.password] || '').trim() : ''

    let quota = null
    if (colMap.quota >= 0 && row[colMap.quota]) {
      const q = Number(row[colMap.quota])
      if (!Number.isNaN(q) && q >= 0) {
        quota = Math.round(q * 1024 * 1024)
      }
    }

    const valid = emailRegex.test(email)
    const shortPassword = password.length > 0 && password.length < 8

    return { email, name, password, quota, valid, shortPassword }
  })
})

const validItemsCount = computed(() => mappedItems.value.filter(i => i.valid).length)
const invalidItemsCount = computed(() => mappedItems.value.filter(i => !i.valid).length)
const previewSlice = computed(() => mappedItems.value.slice(0, 50))

const maskPassword = (p) => {
  if (p.length <= 2) return '••'
  return p[0] + '•'.repeat(Math.min(p.length - 2, 8)) + p[p.length - 1]
}

const onFileChange = (e) => {
  const file = e.target?.files?.[0]
  if (!file) return
  const reader = new FileReader()
  reader.onload = (ev) => {
    rawText.value = String(ev.target?.result || '')
  }
  reader.readAsText(file, 'UTF-8')
  e.target.value = ''
}

const clearInput = () => {
  rawText.value = ''
}

const runImport = async () => {
  const itemsToSend = mappedItems.value
    .filter(i => i.valid)
    .map(i => ({
      email: i.email,
      name: i.name,
      password: i.password,
      quota: i.quota
    }))

  if (itemsToSend.length === 0) return

  loading.value = true
  try {
    const { data } = await api.post('/mailboxes/batch/import', {
      default_domain: props.domain || '',
      default_quota: Math.max(0, Number(defaults.quota) || 0) * 1024 * 1024,
      default_active: defaults.active,
      skip_existing: defaults.skipExisting,
      items: itemsToSend
    })
    importResult.value = data
  } catch (err) {
    alert(err.response?.data?.error || err.message)
  } finally {
    loading.value = false
  }
}

const downloadReport = () => {
  if (!importResult.value?.results) return
  const headers = ['Email', 'Name', 'Status', 'Generated Password', 'Details']
  const rows = importResult.value.results.map(r => [
    r.email || '',
    r.name || '',
    r.status || '',
    r.generated_password || '',
    r.message || ''
  ])
  const csv = '\uFEFF' + [headers, ...rows]
    .map(row => row.map(cell => `"${String(cell).replace(/"/g, '""')}"`).join(','))
    .join('\n')

  const blob = new Blob([csv], { type: 'text/csv;charset=utf-8;' })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.setAttribute('download', `mailboxes_import_report_${props.domain || 'all'}.csv`)
  document.body.appendChild(link)
  link.click()
  document.body.removeChild(link)
  URL.revokeObjectURL(url)
}

const handleClose = () => {
  if (importResult.value && (importResult.value.created > 0 || importResult.value.updated > 0)) {
    emit('save')
  } else {
    emit('close')
  }
}
</script>

