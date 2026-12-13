<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import {
  ArrowLeft, ArrowRight, ArrowUp, ArrowDown, ArrowUpDown, ArrowLeftToLine, ArrowRightToLine,
  FileText, FileCode2, FileImage, FileSpreadsheet, Folder, File, FileArchive,
  CircleCheck, CircleAlert, CircleDashed, Clock3, FileDiff, TriangleAlert, ChevronRight, ChevronLeft,
  Search, Download, X, FileSearch, AudioLines, Film,
} from '@lucide/vue'
import { tos } from './app.ts'
import { describe, t, label, sideName } from './labels.ts'
import { copyPlan, exportCSV, formatSize, formatTime, overlap, sides, type Row, type Pair, type Side, type Status, type Receipt } from './compare.ts'
import CopyDialog from './CopyDialog.vue'

const props = defineProps<{ rows: Row[], roots: Pair<string>, verified: boolean }>()
const emit = defineEmits<{ open: [row: Row], copied: [message: Receipt], verify: [] }>()
const statusIcons = {
  left: ArrowLeftToLine, right: ArrowRightToLine, same: CircleCheck, different: FileDiff,
  failed: TriangleAlert, time: Clock3, conflict: CircleAlert, unchecked: CircleDashed,
}
const filters = ['all', 'different', 'left', 'right', 'same', 'unchecked', 'failed'] as const
type Filter = typeof filters[number]
const group = (status: Status): Filter => status === 'time' || status === 'conflict' ? 'different' : status
const filterLabel = (key: Filter) => key === 'all' ? t('全部','All') : key === 'different' ? t('有差异','Changed') : label(key)
const counts = computed(() => {
  const counts = { all: props.rows.length, different: 0, left: 0, right: 0, same: 0, unchecked: 0, failed: 0 }
  for (const row of props.rows) counts[group(row.status)]++
  return counts
})
const filter = ref<Filter>('all')
const search = ref('')
const sort = ref('name')
const descending = ref(false)
const selected = ref(new Set<string>())
const page = ref(0)
const scroller = ref<HTMLElement>()
const pageSize = 100
const destination = ref<Side>()
const nested = computed(() => overlap(props.roots))

function toggleSort(key: string) {
  descending.value = sort.value === key ? !descending.value : key !== 'name'
  sort.value = key
}
function value(row: Row) {
  const entry = sort.value.startsWith('left') ? row.left : row.right
  return sort.value.endsWith('Size') ? entry?.size ?? -1 : entry?.modifiedAt ? Date.parse(entry.modifiedAt) : -1
}
const matches = computed(() => {
  const term = search.value.trim().toLocaleLowerCase()
  const collator = new Intl.Collator(tos.language.value, { numeric: true })
  return props.rows.filter(row => (filter.value === 'all' || group(row.status) === filter.value) &&
    (!term || row.relative.toLocaleLowerCase().includes(term)))
    .sort((a, b) => {
      const delta = sort.value === 'name' ? 0 : value(a) - value(b)
      return (delta || collator.compare(a.relative, b.relative)) * (descending.value ? -1 : 1)
    })
})
const pages = computed(() => Math.max(1, Math.ceil(matches.value.length / pageSize)))
const shown = computed(() => matches.value.slice(page.value * pageSize, (page.value+1)*pageSize))
const visible = computed(() => shown.value.filter(canSelect))
const all = computed(() => visible.value.length > 0 && visible.value.every(r => selected.value.has(r.relative)))
const some = computed(() => !all.value && visible.value.some(r => selected.value.has(r.relative)))
watch([filter, search], () => { selected.value.clear(); page.value = 0 })
watch([sort, descending], () => { page.value = 0 })
watch([filter, search, page, sort, descending], () => { if (scroller.value) scroller.value.scrollTop = 0 })
watch(pages, n => { if (page.value >= n) page.value = n - 1 })
watch(() => props.rows, rows => {
  for (const r of rows) if (selected.value.has(r.relative) && !canSelect(r)) selected.value.delete(r.relative)
  if (!counts.value[filter.value]) filter.value = 'all'
})
function canSelect(row: Row) {
  return !!(copyPlan(row, props.roots, 'left') || copyPlan(row, props.roots, 'right'))
}
function canOpen(row: Row) { return row.left?.kind === 'file' && row.right?.kind === 'file' }
function toggle(rows: Row[], on: boolean) {
  for (const row of rows) {
    if (on) selected.value.add(row.relative)
    else selected.value.delete(row.relative)
  }
}
function activate(row: Row) {
  if (canOpen(row)) emit('open', row)
  else if (canSelect(row)) toggle([row], !selected.value.has(row.relative))
}
const choices = computed(() => selected.value.size ? props.rows.filter(row => selected.value.has(row.relative)) : [])
function plans(to: Side) {
  return choices.value.map(row => copyPlan(row, props.roots, to)).filter(plan => plan !== null)
}
const copies = computed(() => ({ left: plans('left'), right: plans('right') }))
function closePreview(message?: Receipt) {
  destination.value = undefined
  if (message) emit('copied', message)
}
function exportReport() {
  const csv = exportCSV([
    [t('相对路径','Relative path'), t('状态','Status'), ...sides.flatMap(s =>
      [sideName(s), sideName(s) + ' (B)', sideName(s) + ' (UTC)'])],
    ...matches.value.map(row => [row.relative, label(row.status),
      ...sides.flatMap(s => [row[s]?.path, row[s]?.size, row[s]?.modifiedAt])]),
  ])
  const link = document.createElement('a')
  link.download = 'compare-' + new Date().toISOString().slice(0,10) + '.csv'
  link.href = URL.createObjectURL(new Blob([csv], { type: 'text/csv;charset=utf-8' }))
  link.click()
  setTimeout(() => URL.revokeObjectURL(link.href), 1000)
}
function fileIcon(name: string) {
  if (/\.(png|jpe?g|heic|gif|webp|svg)$/i.test(name)) return FileImage
  if (/\.(csv|xlsx?|ods)$/i.test(name)) return FileSpreadsheet
  if (/\.(txt|md|docx?|pdf|rtf)$/i.test(name)) return FileText
  if (/\.(json|toml|ya?ml|xml|html|js|ts|go|py|sh|css|ini|vue)$/i.test(name)) return FileCode2
  if (/\.(zip|gz|7z|rar|tar)$/i.test(name)) return FileArchive
  if (/\.(wav|mp3|flac|m4a)$/i.test(name)) return AudioLines
  if (/\.(mov|avi|mp4|mkv)$/i.test(name)) return Film
  return File
}
const columns = computed(() => [
  { key: 'name', text: t('名称','Name') }, { key: 'Size', text: t('大小','Size') },
  { key: 'Time', text: t('修改时间','Modified') },
])
const sortKey = (side: Side, key: string) => key === 'name' ? 'name' : side + key
</script>

<template>
  <div class="filterbar">
    <div class="filters">
      <template v-for="key in filters" :key="key">
        <button v-if="counts[key] || key === 'all' || key === filter" :aria-pressed="filter === key" @click="filter = key">
          {{ filterLabel(key) }} <span>{{ counts[key] }}</span>
        </button>
      </template>
    </div>
    <label class="search"><Search :size="15"/><input v-model="search" type="search" :placeholder="t('搜索名称或路径','Search paths')" :aria-label="t('搜索名称或路径','Search paths')"/></label>
    <button class="icon-button" :disabled="!matches.length" :title="t('导出筛选结果为 CSV','Export filtered results as CSV')" :aria-label="t('导出 CSV','Export CSV')" @click="exportReport"><Download :size="17"/></button>
  </div>
  <div v-if="nested" class="notice-bar">{{ t('两个目录相同或有包含关系，只能比较。','Copy is disabled for identical or nested folders.') }}</div>
  <div ref="scroller" class="results">
    <div class="pair-row table-head">
      <input type="checkbox" :checked="all" :indeterminate="some" :disabled="!visible.length" :aria-label="t('全选本页可复制项','Select copyable files on this page')" @change="toggle(visible, !all)"/>
      <template v-for="side in sides" :key="side">
        <div v-if="side==='right'" class="mid">{{ t('比较结果','Result') }}</div>
        <div class="meta-grid">
          <button v-for="col in columns" :key="col.key" :class="'col-' + col.key" @click="toggleSort(sortKey(side,col.key))">
            {{ col.text }}<component :is="sort === sortKey(side,col.key) ? (descending ? ArrowDown : ArrowUp) : ArrowUpDown" :size="12"/>
          </button>
        </div>
      </template>
    </div>
    <div v-for="row in shown" :key="row.relative" class="pair-row item"
      :class="{ picked: selected.has(row.relative), actionable: canOpen(row) || canSelect(row) }"
      @click="activate(row)">
      <input type="checkbox" :disabled="!canSelect(row)" :aria-label="t('选择 ','Select ') + row.relative" :checked="selected.has(row.relative)" @click.stop @change="toggle([row], !selected.has(row.relative))"/>
      <template v-for="side in sides" :key="side">
        <button v-if="side==='right'" class="mid result" :class="'is-' + row.status"
          :aria-label="(canOpen(row) ? t('查看差异 ','View diff ') : '') + row.relative + ' · ' + label(row.status)"
          :title="row.failure ? describe(row.failure) : canOpen(row) ? t('打开文件比较','Compare files') : label(row.status)"
          :disabled="!canOpen(row) && !canSelect(row)" @click.stop="activate(row)">
          <component :is="statusIcons[row.status]" :size="15"/>{{ label(row.status) }}
        </button>
        <div v-if="row[side]" class="meta-grid" :title="row[side]!.path">
          <div class="entry">
            <component :is="row[side]!.kind === 'directory' ? Folder : fileIcon(row.relative)" :size="17" />
            <span class="filename"><span v-if="row.relative.includes('/')" class="directory">{{ row.relative.slice(0,row.relative.lastIndexOf('/')+1) }}</span><bdi>{{ row[side]!.name }}</bdi></span>
          </div>
          <span class="col-Size" :title="row[side]!.size === undefined ? '' : row[side]!.size + ' B'">{{ formatSize(row[side]!.size) }}</span>
          <span class="col-Time" :title="row[side]!.modifiedAt">{{ formatTime(row[side]!.modifiedAt) }}</span>
        </div>
        <div v-else class="absent" :aria-label="sideName(side) + t('不存在',' missing')">—</div>
      </template>
    </div>
    <div v-if="!shown.length" class="empty">
      <FileSearch :size="34"/>
      <h2>{{ rows.length ? t('没有匹配的结果','No matches') : t('两个目录中都没有可比较的文件','No files to compare') }}</h2>
      <button v-if="rows.length" class="text-button" @click="search=''; filter='all'">{{ t('清除筛选','Reset filters') }}</button>
    </div>
  </div>
  <div class="footbar">
    <template v-if="selected.size">
      <span>{{ t('已选','Selected') }} {{ selected.size }}</span>
      <button class="icon-button" :aria-label="t('取消选择','Clear selection')" @click="selected.clear()"><X :size="15"/></button>
      <button v-for="to in sides" :key="to" class="button secondary" :disabled="!copies[to].length" @click="destination=to">
        <ArrowLeft v-if="to==='left'" :size="15"/>
        {{ to === 'left' ? t('复制到左侧','Copy left') : t('复制到右侧','Copy right') }} ({{ copies[to].length }})
        <ArrowRight v-if="to==='right'" :size="15"/>
      </button>
    </template>
    <template v-else>
      <span class="hint">{{ counts.failed ? t('部分文件校验失败，请打开对应文件重试。','Some checks failed. Open the files to retry.') : verified ? t('同大小文件已按 SHA-256 校验','Checked matching sizes with SHA-256') : t('快速比较仅检查大小和修改时间','Quick comparison checks size and time only') }}</span>
      <button v-if="!verified && rows.length" class="text-button" @click="emit('verify')">{{ t('校验内容','Verify contents') }}</button>
      <span class="hint copy-hint">{{ t('点击同名文件查看差异，勾选后可复制','Open matching files to view differences. Select to copy.') }}</span>
    </template>
    <div v-if="pages > 1" class="pager">
      <button class="icon-button" :aria-label="t('上一页','Previous page')" :disabled="!page" @click="page--"><ChevronLeft :size="16"/></button>
      {{ page+1 }} / {{ pages }}
      <button class="icon-button" :aria-label="t('下一页','Next page')" :disabled="page+1>=pages" @click="page++"><ChevronRight :size="16"/></button>
    </div>
  </div>
  <CopyDialog v-if="destination" :plans="copies[destination]" :to="destination" :skipped="selected.size - copies[destination].length" @close="closePreview"/>
</template>
