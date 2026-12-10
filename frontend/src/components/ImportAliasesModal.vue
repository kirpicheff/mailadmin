<template>
  <div class="fixed inset-0 bg-slate-950/60 backdrop-blur-xl flex items-center justify-center p-4 z-[70]">
    <div class="bg-white dark:bg-slate-900 rounded-[40px] w-full max-w-4xl shadow-2xl border border-white/10 dark:border-slate-800/50 animate-in zoom-in duration-300 overflow-hidden flex flex-col max-h-[92vh]">

      <!-- Header -->
      <div class="px-8 py-6 flex justify-between items-center bg-slate-50/50 dark:bg-slate-800/30 border-b border-slate-100 dark:border-slate-800/50 shrink-0">
        <div class="flex items-center gap-4">
          <div class="w-12 h-12 rounded-3xl bg-indigo-600 text-white flex items-center justify-center shadow-xl shadow-indigo-600/20">
            <svg class="w-6 h-6" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 16v1a3 3 0 003 3h10a3 3 0 003-3v-1m-4-8l-4-4m0 0L8 8m4-4v12" />
            </svg>
          </div>
          <div>
            <h3 class="text-xl font-black text-slate-900 dark:text-white tracking-tight">{{ t('mailboxes.import_aliases_modal.title') }}</h3>
            <p class="text-xs font-bold text-slate-400 uppercase tracking-widest mt-0.5">{{ t('mailboxes.import_aliases_modal.subtitle', { domain: targetDomain || '-' }) }}</p>
          </div>
        </div>
        <button @click="handleClose" class="text-slate-400 hover:text-slate-600 dark:hover:text-white transition-all bg-white dark:bg-slate-800 p-3 rounded-2xl shadow-sm border border-slate-100 dark:border-slate-700 hover:scale-110 active:scale-95">
          <svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2.5" d="M6 18L18 6M6 6l12 12" /></svg>
        </button>
      </div>

      <!-- Body -->
      <div class="p-8 space-y-6 overflow-y-auto flex-1">

        <!-- Шаг 1: Ввод данных -->
        <template v-if="!importResult">
          <div class="space-y-3">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <label class="block text-[10px] font-black uppercase tracking-widest text-slate-400 ml-1">
                {{ t('mailboxes.import_aliases_modal.source_label') }}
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
              :placeholder="t('mailboxes.import_aliases_modal.paste_hint')"
              class="w-full px-5 py-4 rounded-3xl border-2 border-slate-100 dark:border-slate-800 bg-slate-50/50 dark:bg-slate-800/30 text-slate-900 dark:text-white focus:border-indigo-500 transition-all outline-none font-mono text-xs leading-relaxed"
            ></textarea>
          </div>

          <!-- Маппинг колонок -->
          <div v-if="parsedRows.length > 0" class="p-5 bg-slate-50/70 dark:bg-slate-800/30 rounded-3xl border border-slate-100 dark:border-slate-800 space-y-4">
            <div class="flex flex-wrap items-center justify-between gap-3">
              <span class="text-xs font-black uppercase tracking-widest text-slate-700 dark:text-slate-200">
                {{ t('mailboxes.import_modal.mapping_title') }} ({{ parsedRows.length }} {{ t('mailboxes.import_modal.rows_detected') }})
              </span>
              <label class="flex items-center gap-2 text-xs font-bold text-slate-600 dark:text-slate-300 cursor-pointer select-none">
                <input type="checkbox" v-model="hasHeader" class="rounded border-slate-300 text-indigo-600 focus:ring-indigo-500" />
                {{ t('mailboxes.import_modal.has_header') }}
              </label>
            </div>

            <div class="grid grid-cols-1 sm:grid-cols-3 gap-3">
              <div class="space-y-1">
                <label class="block text-[10px] font-black uppercase tracking-widest text-slate-400">{{ t('mailboxes.import_aliases_modal.col_group') }} *</label>
                <select v-model.number="colMap.group" class="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900 text-xs font-bold text-slate-900 dark:text-white outline-none">
                  <option v-for="(col, idx) in columnOptions" :key="idx" :value="idx">{{ col }}</option>
                </select>
              </div>
              <div class="space-y-1">
                <label class="block text-[10px] font-black uppercase tracking-widest text-slate-400">{{ t('mailboxes.import_aliases_modal.col_title') }}</label>
                <select v-model.number="colMap.title" class="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900 text-xs font-bold text-slate-900 dark:text-white outline-none">
                  <option :value="-1">—</option>
                  <option v-for="(col, idx) in columnOptions" :key="idx" :value="idx">{{ col }}</option>
                </select>
              </div>
              <div class="space-y-1">
                <label class="block text-[10px] font-black uppercase tracking-widest text-slate-400">{{ t('mailboxes.import_aliases_modal.col_recipient') }} *</label>
                <select v-model.number="colMap.recipient" class="w-full px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900 text-xs font-bold text-slate-900 dark:text-white outline-none">
                  <option v-for="(col, idx) in columnOptions" :key="idx" :value="idx">{{ col }}</option>
                </select>
              </div>
            </div>
          </div>

          <!-- Настройки импорта -->
          <div class="grid grid-cols-1 md:grid-cols-3 gap-4">
            <div class="space-y-2">
              <label class="block text-[10px] font-black uppercase tracking-widest text-slate-400 ml-1">{{ t('mailboxes.import_aliases_modal.default_domain') }}</label>
              <select v-model="targetDomain" class="w-full px-4 py-3 rounded-2xl border-2 border-slate-100 dark:border-slate-800 bg-slate-50/50 dark:bg-slate-800/30 text-slate-900 dark:text-white focus:border-indigo-500 transition-all outline-none font-bold text-sm">
                <option value="">—</option>
                <option v-for="d in domains" :key="d.domain" :value="d.domain">{{ d.domain }}</option>
              </select>
            </div>

            <div class="space-y-2">
              <label class="block text-[10px] font-black uppercase tracking-widest text-slate-400 ml-1">{{ t('mailboxes.import_aliases_modal.existing_mode') }}</label>
              <select v-model="defaults.existingMode" class="w-full px-4 py-3 rounded-2xl border-2 border-slate-100 dark:border-slate-800 bg-slate-50/50 dark:bg-slate-800/30 text-slate-900 dark:text-white focus:border-indigo-500 transition-all outline-none font-bold text-sm">
                <option value="skip">{{ t('mailboxes.import_aliases_modal.mode_skip') }}</option>
                <option value="merge">{{ t('mailboxes.import_aliases_modal.mode_merge') }}</option>
                <option value="replace">{{ t('mailboxes.import_aliases_modal.mode_replace') }}</option>
              </select>
            </div>

            <div class="flex items-center justify-between p-4 bg-slate-50/50 dark:bg-slate-800/20 rounded-2xl border border-slate-100 dark:border-slate-800 self-end">
              <span class="text-xs font-black uppercase tracking-wider text-slate-700 dark:text-slate-200">{{ t('mailboxes.mass_modal.active_label') }}</span>
              <button type="button" @click="defaults.active = !defaults.active" :class="defaults.active ? 'bg-green-500' : 'bg-slate-200 dark:bg-slate-700'" class="relative inline-flex h-6 w-11 items-center rounded-full transition-all shrink-0">
                <span :class="defaults.active ? 'translate-x-6' : 'translate-x-1'" class="inline-block h-4 w-4 transform rounded-full bg-white transition-transform" />
              </button>
            </div>
          </div>

          <!-- Предпросмотр сгруппированных рассылок -->
          <div v-if="groupedAliases.length > 0" class="space-y-3">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <span class="text-[10px] font-black uppercase tracking-widest text-slate-400 ml-1">
                {{ t('mailboxes.import_aliases_modal.preview_title') }} ({{ groupedAliases.length }})
              </span>
              <div class="flex items-center gap-3 text-xs font-bold">
                <span class="text-indigo-600">{{ t('mailboxes.import_aliases_modal.total_recipients') }}: {{ totalRecipientsCount }}</span>
                <span class="text-emerald-600">{{ t('mailboxes.import_modal.valid_count') }}: {{ validGroupsCount }}</span>
                <span v-if="invalidGroupsCount > 0" class="text-rose-500">{{ t('mailboxes.import_modal.invalid_count') }}: {{ invalidGroupsCount }}</span>
              </div>
            </div>

            <div class="border border-slate-200 dark:border-slate-800 rounded-2xl overflow-hidden max-h-64 overflow-y-auto">
              <table class="w-full text-left border-collapse text-xs">
                <thead class="bg-slate-50 dark:bg-slate-800/70 sticky top-0 text-[10px] font-black uppercase tracking-widest text-slate-400">
                  <tr>
                    <th class="px-4 py-2.5">#</th>
                    <th class="px-4 py-2.5">{{ t('mailboxes.import_aliases_modal.col_group') }}</th>
                    <th class="px-4 py-2.5">{{ t('mailboxes.import_aliases_modal.col_title') }}</th>
                    <th class="px-4 py-2.5">{{ t('mailboxes.import_aliases_modal.preview_recipients') }}</th>
                    <th class="px-4 py-2.5">{{ t('mailboxes.import_modal.preview_status') }}</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-slate-100 dark:divide-slate-800">
                  <tr v-for="(grp, idx) in groupedAliases" :key="grp.key" class="hover:bg-slate-50/50 dark:hover:bg-slate-800/30 align-top">
                    <td class="px-4 py-2.5 text-slate-400 font-mono">{{ idx + 1 }}</td>
                    <td class="px-4 py-2.5 font-bold text-slate-800 dark:text-slate-200 break-all">{{ grp.address || '—' }}</td>
                    <td class="px-4 py-2.5 text-slate-500 dark:text-slate-400">{{ grp.title || '—' }}</td>
                    <td class="px-4 py-2.5 text-slate-600 dark:text-slate-300">
                      <div class="flex items-center gap-2">
                        <span class="px-2 py-0.5 rounded-full bg-indigo-500/10 text-indigo-600 dark:text-indigo-400 font-black text-[10px]">
                          {{ grp.recipients.length }}
                        </span>
                        <button
                          v-if="grp.recipients.length > 0"
                          type="button"
                          @click="toggleExpand(grp.key)"
                          class="text-[10px] font-bold text-slate-400 hover:text-indigo-500 transition-colors"
                        >
                          {{ expandedGroups.has(grp.key) ? t('mailboxes.import_aliases_modal.hide_list') : t('mailboxes.import_aliases_modal.show_list') }}
                        </button>
                      </div>
                      <div v-if="expandedGroups.has(grp.key)" class="mt-2 space-y-0.5 font-mono text-[11px] text-slate-500 dark:text-slate-400 max-h-32 overflow-y-auto">
                        <div v-for="rcpt in grp.recipients" :key="rcpt">{{ rcpt }}</div>
                      </div>
                      <div v-else-if="grp.recipients.length > 0" class="mt-1 text-[11px] text-slate-400 truncate max-w-xs font-mono">
                        {{ grp.recipients.slice(0, 3).join(', ') }}<span v-if="grp.recipients.length > 3"> ...</span>
                      </div>
                    </td>
                    <td class="px-4 py-2.5 whitespace-nowrap">
                      <span v-if="!grp.validAddress" class="px-2 py-0.5 rounded-full bg-rose-500/10 text-rose-500 font-bold text-[10px]">{{ t('mailboxes.import_aliases_modal.err_address') }}</span>
                      <span v-else-if="grp.recipients.length === 0" class="px-2 py-0.5 rounded-full bg-rose-500/10 text-rose-500 font-bold text-[10px]">{{ t('mailboxes.import_aliases_modal.err_no_recipients') }}</span>
                      <span v-else-if="grp.invalidRecipients > 0" class="px-2 py-0.5 rounded-full bg-amber-500/10 text-amber-600 font-bold text-[10px]">
                        {{ t('mailboxes.import_aliases_modal.warn_skipped_rcpts', { count: grp.invalidRecipients }) }}
                      </span>
                      <span v-else class="px-2 py-0.5 rounded-full bg-emerald-500/10 text-emerald-600 font-bold text-[10px]">OK</span>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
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
                  <th class="px-4 py-2.5">{{ t('mailboxes.import_aliases_modal.col_group') }}</th>
                  <th class="px-4 py-2.5">{{ t('mailboxes.import_aliases_modal.preview_recipients') }}</th>
                  <th class="px-4 py-2.5">{{ t('mailboxes.import_modal.preview_status') }}</th>
                  <th class="px-4 py-2.5">{{ t('mailboxes.import_modal.res_details') }}</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-100 dark:divide-slate-800">
                <tr v-for="(r, idx) in importResult.results" :key="idx">
                  <td class="px-4 py-2 font-bold text-slate-800 dark:text-slate-200">{{ r.address }}</td>
                  <td class="px-4 py-2 text-slate-600 dark:text-slate-300 font-mono">{{ r.recipients || 0 }}</td>
                  <td class="px-4 py-2">
                    <span v-if="r.status === 'created'" class="px-2 py-0.5 rounded-full bg-emerald-500/10 text-emerald-600 font-bold text-[10px]">{{ t('mailboxes.import_modal.st_created') }}</span>
                    <span v-else-if="r.status === 'updated'" class="px-2 py-0.5 rounded-full bg-blue-500/10 text-blue-600 font-bold text-[10px]">{{ t('mailboxes.import_modal.st_updated') }}</span>
                    <span v-else-if="r.status === 'skipped'" class="px-2 py-0.5 rounded-full bg-amber-500/10 text-amber-600 font-bold text-[10px]">{{ t('mailboxes.import_modal.st_skipped') }}</span>
                    <span v-else class="px-2 py-0.5 rounded-full bg-rose-500/10 text-rose-500 font-bold text-[10px]">{{ t('mailboxes.import_modal.st_error') }}</span>
                  </td>
                  <td class="px-4 py-2 text-slate-500 font-mono">{{ r.message || '—' }}</td>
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
          <button type="button" @click="runImport" :disabled="loading || validGroupsCount === 0" class="px-8 py-4 bg-indigo-600 text-white rounded-2xl font-black uppercase tracking-widest text-xs hover:bg-indigo-700 shadow-xl shadow-indigo-600/20 transition-all disabled:opacity-50">
            {{ loading ? t('common.loading') : t('mailboxes.import_aliases_modal.run_button', { count: validGroupsCount }) }}
          </button>
        </template>
        <template v-else>
          <button type="button" @click="downloadReport" class="px-6 py-4 bg-white dark:bg-slate-800 text-slate-800 dark:text-slate-200 border border-slate-200 dark:border-slate-700 rounded-2xl font-black uppercase tracking-widest text-xs hover:bg-slate-50 dark:hover:bg-slate-700 transition-all">
            {{ t('mailboxes.import_modal.download_report') }}
          </button>
          <button type="button" @click="handleClose" class="px-8 py-4 bg-slate-900 dark:bg-indigo-600 text-white rounded-2xl font-black uppercase tracking-widest text-xs hover:opacity-90 transition-all">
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
  domain: String,
  domains: {
    type: Array,
    default: () => []
  }
})

const emit = defineEmits(['close', 'save'])
const { t } = useI18n()

const loading = ref(false)
const rawText = ref('')
const hasHeader = ref(false)
const importResult = ref(null)
const targetDomain = ref(props.domain || (props.domains?.[0]?.domain ?? ''))
const expandedGroups = ref(new Set())

const defaults = reactive({
  active: true,
  existingMode: 'skip'
})

const colMap = reactive({
  group: 0,
  title: 1,
  recipient: 2
})

// Определение разделителя и разбор CSV/TSV с поддержкой кавычек и удалением BOM
const parseCSVText = (text) => {
  const cleaned = text.replace(/^\uFEFF/, '')
  const lines = cleaned.replace(/\r\n/g, '\n').replace(/\r/g, '\n').split('\n').filter(l => l.trim() !== '')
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

// Автоопределение заголовка (в т.ч. формат Mail.ru: group_name:,group_title:,user_email:)
watch(parsedRows, (rows) => {
  if (rows.length === 0) return
  const normalizedHeader = rows[0].map(c => c.toLowerCase().replace(/:+$/, '').trim())

  const looksLikeHeader = normalizedHeader.some(c =>
    ['group_name', 'group_title', 'user_email', 'group', 'alias', 'address', 'email', 'member', 'recipient', 'goto', 'группа', 'рассылка', 'получатель', 'участник'].includes(c)
  )
  hasHeader.value = looksLikeHeader

  if (looksLikeHeader) {
    const findIdx = (patterns) => normalizedHeader.findIndex(h => patterns.some(p => h === p || h.includes(p)))
    const groupIdx = findIdx(['group_name', 'group', 'alias', 'address', 'группа', 'рассылка'])
    const titleIdx = findIdx(['group_title', 'title', 'description', 'название', 'описание'])
    const rcptIdx = findIdx(['user_email', 'recipient', 'member', 'goto', 'email', 'e-mail', 'получатель', 'участник'])

    colMap.group = groupIdx >= 0 ? groupIdx : 0
    colMap.title = titleIdx
    colMap.recipient = rcptIdx >= 0 ? rcptIdx : (maxCols.value > 2 ? 2 : Math.max(0, maxCols.value - 1))
  } else {
    // По умолчанию: если 3+ колонки — (группа, название, получатель), если 2 — (группа, получатель)
    const cols = maxCols.value
    colMap.group = 0
    if (cols >= 3) {
      colMap.title = 1
      colMap.recipient = 2
    } else {
      colMap.title = -1
      colMap.recipient = cols > 1 ? 1 : 0
    }
  }
})

const dataRows = computed(() => {
  if (parsedRows.value.length === 0) return []
  return hasHeader.value ? parsedRows.value.slice(1) : parsedRows.value
})

const emailRegex = /^[^\s@,;]+@[^\s@,;]+\.[^\s@,;]+$/

// Группировка строк CSV по адресу рассылки
const groupedAliases = computed(() => {
  const map = new Map()
  const dom = (targetDomain.value || '').trim().toLowerCase()

  for (const row of dataRows.value) {
    const rawGroup = (row[colMap.group] || '').trim().toLowerCase()
    if (!rawGroup) continue

    let address = rawGroup
    if (!address.includes('@') && dom) {
      address = `${address}@${dom}`
    }

    const title = colMap.title >= 0 ? (row[colMap.title] || '').trim() : ''
    const rawRcpt = (row[colMap.recipient] || '').trim()

    if (!map.has(address)) {
      map.set(address, {
        key: address,
        address,
        title: '',
        recipientsSet: new Set(),
        recipients: [],
        invalidRecipients: 0,
        validAddress: emailRegex.test(address)
      })
    }

    const entry = map.get(address)
    if (!entry.title && title) {
      entry.title = title
    }

    if (rawRcpt) {
      // Поддержка как одиночного email в ячейке, так и нескольких через запятую/точку с запятой
      const parts = rawRcpt.split(/[,;\s]+/).map(s => s.trim().toLowerCase()).filter(Boolean)
      for (const rcpt of parts) {
        if (emailRegex.test(rcpt)) {
          if (!entry.recipientsSet.has(rcpt)) {
            entry.recipientsSet.add(rcpt)
            entry.recipients.push(rcpt)
          }
        } else {
          entry.invalidRecipients++
        }
      }
    }
  }

  return Array.from(map.values()).map(g => ({
    key: g.key,
    address: g.address,
    title: g.title,
    recipients: g.recipients,
    invalidRecipients: g.invalidRecipients,
    validAddress: g.validAddress,
    valid: g.validAddress && g.recipients.length > 0
  }))
})

const validGroupsCount = computed(() => groupedAliases.value.filter(g => g.valid).length)
const invalidGroupsCount = computed(() => groupedAliases.value.filter(g => !g.valid).length)
const totalRecipientsCount = computed(() => groupedAliases.value.reduce((acc, g) => acc + g.recipients.length, 0))

const toggleExpand = (key) => {
  const next = new Set(expandedGroups.value)
  if (next.has(key)) next.delete(key)
  else next.add(key)
  expandedGroups.value = next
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
  expandedGroups.value = new Set()
}

const runImport = async () => {
  const itemsToSend = groupedAliases.value
    .filter(g => g.valid)
    .map(g => ({
      address: g.address,
      goto: g.recipients
    }))

  if (itemsToSend.length === 0) return

  loading.value = true
  try {
    const { data } = await api.post('/aliases/batch/import', {
      default_domain: targetDomain.value || '',
      default_active: defaults.active,
      existing_mode: defaults.existingMode,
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
  const headers = ['Address', 'Recipients', 'Status', 'Details']
  const rows = importResult.value.results.map(r => [
    r.address || '',
    r.recipients || 0,
    r.status || '',
    r.message || ''
  ])
  const csv = '\uFEFF' + [headers, ...rows]
    .map(row => row.map(cell => `"${String(cell).replace(/"/g, '""')}"`).join(','))
    .join('\n')

  const blob = new Blob([csv], { type: 'text/csv;charset=utf-8;' })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.setAttribute('download', `aliases_import_report_${targetDomain.value || 'all'}.csv`)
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

