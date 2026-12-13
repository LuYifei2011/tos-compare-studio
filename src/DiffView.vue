<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { ChevronUp, ChevronDown, ArrowRight, Download, Check } from '@lucide/vue'
import { align, inline, mergedText, type Row } from './diff.ts'

const props = defineProps<{ left: string; right: string; english: boolean }>()
const t = (zh: string, en: string) => props.english ? en : zh
const options = reactive({ ignoreSpace: false, ignoreCase: false, ignoreEol: false })
const diff = computed(() => align(props.left, props.right, options))
const count = computed(() => diff.value?.blocks.length ?? 0)
const active = ref(0)
const accepted = reactive(new Set<number>())
function useLeft() {
  if (accepted.has(active.value)) accepted.delete(active.value)
  else accepted.add(active.value)
}
function download() {
  if (!diff.value || !accepted.size) return
  const draft = mergedText(diff.value.rows, accepted)
  const link = document.createElement('a')
  link.href = URL.createObjectURL(new Blob([draft], { type: 'text/plain;charset=utf-8' }))
  link.download = 'merged.txt'
  link.click()
  setTimeout(() => URL.revokeObjectURL(link.href), 1000)
}
const sides = ['left', 'right'] as const
const endings: Record<string, string> = { '\n': 'LF', '\r': 'CR', '\r\n': 'CRLF' }

const rowHeight = 25
const viewport = ref<HTMLElement>()
const height = ref(0)
const top = ref(0)
const first = computed(() => Math.max(0, Math.floor(top.value / rowHeight)))
const highlights = new WeakMap<Row, ReturnType<typeof inline>>()
const visible = computed(() => {
  const end = first.value + Math.ceil(height.value / rowHeight) + 1
  return diff.value?.rows.slice(first.value, end).map(row => {
    const parts = highlights.get(row) ?? inline(row, options)
    highlights.set(row, parts)
    return { row, parts }
  })
})

function jump(index: number) {
  if (!viewport.value) return
  active.value = count.value ? (index + count.value) % count.value : 0
  const position = diff.value?.blocks[active.value] ?? 0
  const context = Math.min(4, Math.floor(viewport.value.clientHeight / rowHeight / 3))
  viewport.value.scrollTop = Math.max(0, position - context) * rowHeight
  top.value = viewport.value.scrollTop
}

let observer: ResizeObserver
onMounted(() => {
  observer = new ResizeObserver(([entry]) => { height.value = entry.contentRect.height })
  observer.observe(viewport.value!)
  height.value = viewport.value!.clientHeight
  jump(0)
})
onUnmounted(() => observer.disconnect())
watch(diff, () => { accepted.clear(); jump(0) }, { flush: 'post' })
</script>

<template>
  <section class="diff-view" :aria-label="t('文本差异', 'Text differences')"
    @keydown.alt.up.prevent="jump(active - 1)" @keydown.alt.down.prevent="jump(active + 1)">
    <div v-if="diff" class="diff-toolbar">
      <div class="navigation">
        <button type="button" :disabled="!count" @click="jump(active - 1)"
          :title="t('上一处差异', 'Previous change') + ' (Alt + ↑)'" aria-keyshortcuts="Alt+ArrowUp">
          <ChevronUp :size="16" aria-hidden="true" />
        </button>
        <button type="button" :disabled="!count" @click="jump(active + 1)"
          :title="t('下一处差异', 'Next change') + ' (Alt + ↓)'" aria-keyshortcuts="Alt+ArrowDown">
          <ChevronDown :size="16" aria-hidden="true" />
        </button>
        <span role="status">
          {{ count ? t(`差异 ${active + 1} / ${count}`, `Change ${active + 1} of ${count}`) : t('无差异', 'No differences') }}
        </span>
      </div>
      <button v-if="count" class="adopt" :aria-pressed="accepted.has(active)" @click="useLeft"
        :title="t('合并副本中以左侧内容替换当前差异块','Use the left block in the merged copy')">
        <component :is="accepted.has(active) ? Check : ArrowRight" :size="15" />
        {{ accepted.has(active) ? t('已采用左侧','Left selected') : t('采用左侧','Use left') }}
      </button>
      <span v-if="diff.byNumber" class="fallback">{{ t('差异较多，已按行号对齐', 'Large diff aligned by line number') }}</span>
      <div class="options">
        <label><input type="checkbox" :disabled="accepted.size > 0" v-model="options.ignoreSpace">{{ t('忽略空白', 'Ignore spaces') }}</label>
        <label><input type="checkbox" :disabled="accepted.size > 0" v-model="options.ignoreCase">{{ t('忽略大小写', 'Ignore case') }}</label>
        <label><input type="checkbox" :disabled="accepted.size > 0" v-model="options.ignoreEol">{{ t('忽略行尾符', 'Ignore line endings') }}</label>
      </div>
    </div>

    <div v-if="accepted.size" class="merge-bar">
      <span>{{ t('已采用左侧 ' + accepted.size + ' 处，其余保留右侧。只下载副本，不写入 NAS。', 'Using ' + accepted.size + ' left blocks. The rest stays from the right. Download only, no NAS changes.') }}</span>
      <button @click="accepted.clear()">{{ t('清除选择','Clear') }}</button>
      <button class="adopt" @click="download"><Download :size="14"/>{{ t('下载合并副本','Download merged copy') }}</button>
    </div>
    <!-- One vertical scrollbar keeps both panes aligned. Each side can pan
         horizontally, including when only one file contains long lines. -->
    <div class="scroll" tabindex="0" ref="viewport" @scroll="top = viewport!.scrollTop">
      <p v-if="!diff" class="notice" role="status">
        {{ t('文件超过 10 万行或单行超过 65,536 个字符，无法逐行预览。', 'Line preview is limited to 100,000 lines and 65,536 characters per line.') }}
      </p>
      <p v-else-if="!diff.rows.length" class="notice">{{ t('两个文件都是空文件', 'Both files are empty') }}</p>
      <div v-else class="spacer" :style="{ height: diff.rows.length * rowHeight + 14 + 'px' }">
        <div class="window" :style="{ height: height + 'px', '--digits': Math.max(2, String(diff.rows.length).length) }">
          <div v-for="side in sides" :key="side" :class="['pane', side]" role="region"
            :aria-label="side === 'left' ? t('左侧文件', 'Left file') : t('右侧文件', 'Right file')">
            <div class="sheet" :style="{ marginTop: first * rowHeight - top + 'px' }">
              <div v-for="({ row, parts }, index) in visible" :key="first + index" class="row"
                :class="{ changed: row.block !== null, absent: !row[side], current: row.block === active, adopted: row.block !== null && accepted.has(row.block) }"
                @click="row.block !== null && (active = row.block)">
                <span class="gutter" aria-hidden="true">{{ row[side]?.number }}<span class="symbol">{{ row.block !== null && row[side] ? (side === 'left' ? '−' : '+') : '' }}</span></span>
                <span v-if="row[side]" class="source"><span v-for="(part, partIndex) in parts[side]" :key="partIndex" :class="{ marked: part.marked }">{{ part.text }}</span><span v-if="row.showEol" class="ending">{{ endings[row[side].eol] ?? t('无换行', 'No EOL') }}</span></span>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  </section>
</template>

<style scoped>
.diff-view {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  background: var(--panel);
  color: var(--ink);
}
.diff-toolbar, .navigation, .options, label, button {
  display: flex;
  align-items: center;
}
.diff-toolbar {
  flex-wrap: wrap;
  gap: 6px 16px;
  padding: 7px 16px;
  border-bottom: 1px solid var(--line);
  font-size: 12px;
}
.navigation {
  gap: 4px;
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
  font-weight: 500;
}
.navigation span { margin-left: 5px; }
button {
  justify-content: center;
  width: 29px;
  height: 27px;
  padding: 0;
  border: 1px solid var(--line);
  border-radius: 5px;
  background: var(--panel);
  color: var(--ink);
}
button:hover:enabled { color: var(--blue); background: var(--tint); }
.options {
  flex-wrap: wrap;
  margin-left: auto;
  gap: 2px 16px;
}
label { gap: 6px; min-height: 27px; white-space: nowrap; }
input[type="checkbox"] { width: 14px; height: 14px; margin: 0; accent-color: var(--blue); }
button.adopt, .merge-bar button { width: auto; padding-inline: 8px; gap: 5px; white-space: nowrap; }
button.adopt[aria-pressed=true] { color: var(--blue); background: var(--tint); }
.merge-bar { display: flex; flex-wrap: wrap; align-items: center; font-size: 12px; gap: 7px; background: var(--tint); padding: 6px 16px; }
.merge-bar span { margin-right: auto; }
.left .adopted .gutter { background: var(--blue); color: var(--bg); }
.right .adopted .source { text-decoration: line-through; }
.notice, .fallback { color: var(--muted); }
.notice { padding: 32px 16px; text-align: center; }
.scroll { flex: 1; overflow-y: auto; overflow-x: hidden; overflow-anchor: none; }
.scroll:focus-visible { outline: 2px solid var(--blue); outline-offset: -2px; }
.spacer { min-height: 100%; }
.window {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  position: sticky;
  top: 0;
}
.pane { overflow-x: auto; overflow-y: hidden; }
.left { --change: var(--red); --wash: var(--red-bg); border-right: 1px solid var(--line); }
.right { --change: var(--green); --wash: var(--green-bg); }
.sheet {
  width: max-content;
  min-width: 100%;
  font: 13px/25px "SFMono-Regular", Consolas, "Liberation Mono", Menlo, monospace;
  font-variant-ligatures: none;
  white-space: pre;
  tab-size: 4;
}
.row { display: flex; height: 25px; }
.source { padding: 0 12px; }
.gutter {
  position: sticky;
  left: 0;
  flex: none;
  width: calc(var(--digits) * 1ch + 34px);
  border-right: 1px solid var(--line);
  text-align: right;
  user-select: none;
  font-size: 12px;
  background: var(--soft);
  color: var(--muted);
}
.symbol { display: inline-block; width: 21px; text-align: center; font-weight: 600; }
.changed { background: var(--wash); }
.changed .gutter {
  color: var(--change);
  background: color-mix(in srgb, var(--wash), var(--change) 9%);
}
.current .gutter { box-shadow: inset 3px 0 var(--blue); }
.absent {
  background: repeating-linear-gradient(135deg, var(--soft) 0 4px, var(--panel) 4px 7px);
}
.absent .gutter { background: var(--soft); }
.marked, .ending {
  border-radius: 2px;
  padding: 2px 0;
  background: color-mix(in srgb, var(--change) 22%, var(--wash));
}
.ending { margin-left: 7px; padding: 1px 4px; font-size: 10px; user-select: none; }
@media (max-width: 620px) {
  .diff-toolbar { padding: 6px 10px; }
  button { width: 36px; height: 32px; }
  .options { gap: 3px 11px; margin-left: 0; }
  .source { padding: 0 6px; }
  .gutter { width: calc(var(--digits) * 1ch + 24px); }
  .symbol { width: 16px; }
}
</style>
