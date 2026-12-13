<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, shallowRef } from 'vue'
import {
  ArrowLeft, ArrowLeftRight, ChevronDown, ChevronUp, CircleAlert, CircleCheck, ClipboardType,
  FileDiff, FileSearch, FolderOpen, Folders, LoaderCircle, Play, Settings2, Square, X,
} from '@lucide/vue'
import { TosAppShell, TosConnectionReport, TosPathInput, TosPreferencesForm } from 'tos-app-ui-kit'
import { core, metadata, tos } from './app.ts'
import { checked, compareFolders, formatSize, formatTime, sides, type Pair, type Row, type Side, type Inspection, type Inspect, type Progress, type Receipt } from './compare.ts'
import { describe, t, sideName } from './labels.ts'
import DiffView from './DiffView.vue'
import ImageView from './ImageView.vue'
import FolderResults from './FolderResults.vue'
import icon from '../packaging/icon.svg'

const { language, accessFailure } = tos
const modes = ['folder', 'file', 'paste'] as const
type Mode = typeof modes[number]
const tabs = computed(() => ({
  folder: { title: t('文件夹比较','Folders'), icon: Folders },
  file: { title: t('文件比较','Files'), icon: FileDiff },
  paste: { title: t('文本比较','Text'), icon: ClipboardType },
}))
const mode = ref<Mode>('folder')
const folder = reactive({ left: '', right: '' })
const file = reactive({ left: '', right: '' })
const paste = reactive({ left: '', right: '' })
const paths = computed(() => ({ folder, file, paste })[mode.value])
const results = shallowRef<Row[]>()
const verified = ref(false)
const deep = ref(false)
const preview = shallowRef<Pair<Inspection>>()
const showHash = ref(false)
const pasteReady = ref(false)
const settings = ref<HTMLDialogElement>()
const demo = ref(false)
const connecting = ref(true)
const connectionError = shallowRef<unknown>()
const failure = shallowRef<unknown>()
const receipt = shallowRef<Receipt>()
const progress = shallowRef<Progress>()
const active = shallowRef<AbortController>()
const busy = computed(() => !!active.value)
const lifetime = new AbortController()
const ready = computed(() => !busy.value && (mode.value === 'paste'
  ? !!(paste.left || paste.right)
  : !connecting.value && !!(paths.value.left && paths.value.right)))
const imagePair = computed(() => !!(preview.value?.left.image && preview.value?.right.image))
const binary = computed(() => preview.value && !imagePair.value && (preview.value.left.text === undefined || preview.value.right.text === undefined))
const equal = computed(() => preview.value && preview.value.left.sha256 === preview.value.right.sha256)
const progressLabel = computed(() => {
  const p = progress.value
  if (!p) return t('正在计算文件摘要…','Computing file digests…')
  return p.phase === 'list' ? t('已扫描 ' + p.count + ' 项','Scanned ' + p.count + ' entries')
    : t('校验内容','Verifying') + ' ' + p.count + ' / ' + p.total
})
const inspect: Inspect = async (paths, preview, signal) => {
  const result = await core.api.request<Pair<Inspection>>('/inspect', {
    method: 'POST', body: { ...paths, preview }, signal, timeoutMs: 315000,
  })
  for (const side of sides) {
    const value = result[side]
    if (!value || !Number.isSafeInteger(value.size) || value.size < 0 || !/^[a-f0-9]{64}$/.test(value.sha256) ||
        (value.text !== undefined && typeof value.text !== 'string')) throw new Error('FILE_RESPONSE_INVALID')
  }
  return result
}

async function connect() {
  connecting.value = true
  connectionError.value = undefined
  core.api.reset()
  try {
    const info = await core.api.request<{ mode: string }>('/info', { signal: lifetime.signal })
    demo.value = info.mode === 'development'
    if (demo.value && !folder.left && !folder.right && mode.value === 'folder') {
      folder.left = '/Volume1/项目/工作区'
      folder.right = '/Volume1/项目/备份'
      file.left = folder.left + '/项目说明.md'
      file.right = folder.right + '/项目说明.md'
      deep.value = true
    }
  } catch (err) {
    if (!lifetime.signal.aborted) connectionError.value = err
  } finally {
    connecting.value = false
  }
  if (demo.value && ready.value && mode.value === 'folder') await run()
}

function setMode(tab: Mode) {
  if (busy.value) return
  failure.value = undefined
  mode.value = tab
}
function reset() {
  failure.value = undefined
  if (mode.value === 'folder') {
    results.value = undefined
    receipt.value = undefined
  } else if (mode.value === 'file') preview.value = undefined
  else pasteReady.value = false
}
function change(side: Side, path: string) {
  if (busy.value || paths.value[side] === path) return
  reset()
  paths.value[side] = path
}
function swap() {
  const current = paths.value
  const [left, right] = [current.left, current.right]
  const refresh = mode.value === 'folder' ? !!results.value : mode.value === 'file' ? !!preview.value : pasteReady.value
  reset()
  current.left = right
  current.right = left
  if (refresh) void run()
}
function openRow(row: Row) {
  if (busy.value || !row.left || !row.right) return
  setMode('file')
  file.left = row.left.path
  file.right = row.right.path
  void run(row)
}
function updateRow(row: Row, replacement: Row) {
  results.value = results.value?.map(r => r === row ? replacement : r)
}
async function run(origin?: Row) {
  if (!ready.value) return
  if (mode.value === 'paste') {
    pasteReady.value = true
    return
  }
  const job = new AbortController()
  active.value = job
  failure.value = undefined
  progress.value = undefined
  try {
    if (mode.value === 'folder') {
      results.value = undefined
      verified.value = deep.value
      results.value = await compareFolders({ ...folder }, deep.value, core.files!, inspect, job.signal, p => { progress.value = p })
    } else {
      preview.value = undefined
      showHash.value = false
      const result = await inspect({ ...file }, true, job.signal)
      job.signal.throwIfAborted()
      if (origin) updateRow(origin, checked(origin, result))
      preview.value = result
    }
  } catch (err) {
    if (!job.signal.aborted) {
      failure.value = err
      if (origin) updateRow(origin, { ...origin, status: 'failed', failure: err })
    }
  } finally {
    job.abort()
    active.value = undefined
  }
}
function copied(message: Receipt) {
  receipt.value = message
  preview.value = undefined
  void run()
}
onMounted(connect)
onUnmounted(() => { active.value?.abort(); lifetime.abort() })
</script>

<template>
  <TosAppShell :title="metadata.name[language]" content-class="workspace" scroll="hidden">
    <template #icon><img :src="icon" width="23" height="23" alt=""/></template>
    <template #header-extra><span v-if="demo" class="demo">{{ t('本地演示','Demo') }}<span class="demo-extra">{{ t(' · 内存文件',' · in-memory files') }}</span></span></template>

    <nav class="modebar" :aria-label="t('比较方式','Compare mode')">
      <button v-for="tab in modes" :key="tab" :disabled="busy" :aria-pressed="mode === tab" @click="setMode(tab)">
        <component :is="tabs[tab].icon" :size="17"/>{{ tabs[tab].title }}
      </button>
      <button class="icon-button preferences" :title="t('显示设置','Display settings')" :aria-label="t('显示设置','Display settings')" @click="settings?.showModal()">
        <Settings2 :size="18"/>
      </button>
    </nav>

    <div v-if="accessFailure || (connectionError && mode !== 'paste')" class="empty" role="alert">
      <CircleAlert :size="35"/><h2>{{ describe(accessFailure || connectionError) }}</h2>
      <button class="button secondary" :disabled="connecting" @click="connect">{{ t('重新连接','Reconnect') }}</button>
    </div>
    <template v-else>
      <form v-if="mode !== 'paste'" class="controls" @submit.prevent="run()">
        <div class="paths">
          <template v-for="side in sides" :key="side">
            <button v-if="side === 'right'" class="icon-button swap" :aria-label="t('交换左右','Swap sides')" :title="t('交换左右','Swap sides')" type="button" :disabled="busy || (!paths.left && !paths.right)" @click="swap"><ArrowLeftRight :size="17"/></button>
            <div class="path">
              <label :for="'path-' + side">{{ sideName(side) }}</label>
              <TosPathInput :key="mode + side" :id="'path-' + side" :model-value="paths[side]"
                :placeholder="mode === 'folder' ? t('选择 NAS 文件夹','Choose a NAS folder') : t('选择图片、文本或其他文件','Choose an image, text or other file')"
                :dialog-title="sideName(side) + ' · ' + tabs[mode].title" autocomplete="off"
                :disabled="busy || connecting" :kind="mode === 'folder' ? 'directory' : 'file'" @update:model-value="change(side, $event)"/>
            </div>
          </template>
        </div>
        <div class="actionbar">
          <template v-if="mode==='folder'">
            <select v-model="deep" :aria-label="t('比较规则','Comparison method')" :disabled="busy">
              <option :value="false">{{ t('快速比较 · 大小和时间','Quick · Size and time') }}</option>
              <option :value="true">{{ t('内容比较 · SHA-256','Contents · SHA-256') }}</option>
            </select>
            <span class="hint">{{ t('包含子目录','Includes subfolders') }}</span>
          </template>
          <button v-else-if="results" type="button" class="button secondary" @click="setMode('folder')" :disabled="busy">
            <ArrowLeft :size="15"/>{{ t('返回目录','Back to folders') }}
          </button>
          <template v-if="mode==='file' && preview">
            <span class="file-outcome" :class="equal ? 'good' : 'warning'">
              <component :is="equal ? CircleCheck : FileDiff" :size="16"/>
              {{ imagePair ? (equal ? t('文件相同','Identical files') : t('文件字节不同','Bytes differ')) : equal ? t('内容相同','Identical') : t('内容不同','Different') }}
            </span>
            <button v-if="!binary" class="text-button" type="button" :aria-expanded="showHash" @click="showHash=!showHash">
              SHA-256 <component :is="showHash ? ChevronUp : ChevronDown" :size="14"/>
            </button>
          </template>
          <button v-if="busy" type="button" class="button secondary run" @click="active?.abort()"><Square :size="13"/>{{ t('停止','Stop') }}</button>
          <button v-else class="button primary run" type="submit" :disabled="!ready">
            <Play :size="14" fill="currentColor"/>{{ t('开始比较','Compare') }}
          </button>
        </div>
      </form>
      <div v-else class="actionbar paste-actions">
        <button v-if="pasteReady" class="button secondary" @click="pasteReady=false"><ArrowLeft :size="15"/>{{ t('返回编辑','Edit text') }}</button>
        <button class="button secondary" @click="swap"><ArrowLeftRight :size="15"/>{{ t('交换左右','Swap') }}</button>
        <span class="hint">{{ t('粘贴的文本仅在当前页面比较。','Pasted text stays on this page.') }}</span>
        <button v-if="!pasteReady" class="button primary run" :disabled="!ready" @click="run()"><Play :size="14" fill="currentColor"/>{{ t('开始比较','Compare') }}</button>
      </div>
      <div v-if="receipt && mode==='folder'" class="notice-bar" role="status">
        <span>
          {{ t('已提交','Submitted') }} {{ receipt.submitted }} / {{ receipt.total }}
          <template v-if="receipt.queued"> · {{ receipt.queued }} {{ t('项由 TOS 后台处理，完成后请重新比较。','queued in TOS. Compare again when finished.') }}</template>
          <template v-if="receipt.failure"> · <bdi>{{ receipt.failure.name }}</bdi> · {{ describe(receipt.failure.error) }} {{ t('已停止，请检查目标。','Stopped. Check the destination.') }}</template>
          <template v-else-if="receipt.stopped"> · {{ t('已停止后续复制。','Remaining copies stopped.') }}</template>
        </span>
        <button class="icon-button" :aria-label="t('关闭复制结果','Dismiss copy result')" @click="receipt=undefined"><X :size="16"/></button>
      </div>
      <div v-if="busy || (connecting && mode!=='paste')" class="empty" role="status">
        <LoaderCircle class="spinner" :size="30"/><h2>{{ connecting ? t('连接 TOS…','Connecting…') : progressLabel }}</h2>
        <p v-if="progress?.path">{{ progress.path }}</p>
      </div>
      <div v-else-if="failure" class="empty" role="alert">
        <CircleAlert :size="34"/><h2>{{ describe(failure) }}</h2>
        <p v-if="mode==='folder' && progress?.path">{{ progress.path }}</p>
        <button class="button secondary" @click="run()">{{ t('重试','Retry') }}</button>
      </div>

      <div v-show="mode === 'folder'" v-if="results && !accessFailure" class="results-view">
        <FolderResults :rows="results" :roots="folder" :verified="verified"
          @open="openRow" @copied="copied" @verify="deep=true; run()"/>
      </div>
      <template v-if="!busy && !failure && (!connecting || mode==='paste')">
        <template v-if="mode === 'file' && preview">
          <div v-if="binary || showHash" class="hashes">
            <div v-for="side in sides" :key="side">
              <span>{{ sideName(side) }} · {{ formatSize(preview[side].size) }} · {{ formatTime(preview[side].modifiedAt) }}</span>
              <strong>SHA-256</strong><code>{{ preview[side].sha256 }}</code>
            </div>
          </div>
          <ImageView v-if="preview.left.image && preview.right.image"
            :left="preview.left.image" :right="preview.right.image" :english="language==='en-US'"/>
          <DiffView v-else-if="preview.left.text !== undefined && preview.right.text !== undefined"
            :left="preview.left.text" :right="preview.right.text" :english="language==='en-US'"/>
          <div v-else class="empty">
            <FileSearch :size="37"/><h2>{{ t('已完成文件内容校验','Content check complete') }}</h2>
            <p>{{ t('两侧均为 UTF-8 文本或支持的图片时可预览。文本每侧限 1 MiB，静态 PNG、JPEG 和 GIF 首帧每侧限 8 MiB、1600 万像素。','Preview requires two UTF-8 files up to 1 MiB each or two images (static PNG, JPEG or first frame of a GIF), up to 8 MiB and 16 MP each.') }}</p>
          </div>
        </template>
        <template v-else-if="mode==='paste'">
          <DiffView v-if="pasteReady" :left="paste.left" :right="paste.right" :english="language==='en-US'"/>
          <div v-else class="editors">
            <label v-for="side in sides" :key="side">
              <span>{{ sideName(side) }} · {{ paste[side].length }} {{ t('字符','characters') }}</span>
              <textarea v-model="paste[side]" :placeholder="t('在此输入或粘贴文本…','Type or paste text…')" spellcheck="false" wrap="off"/>
            </label>
          </div>
        </template>
        <div v-else-if="mode==='file' || !results" class="empty">
          <component :is="mode==='file' ? FileSearch : FolderOpen" :size="43"/>
          <h2>{{ mode==='file' ? t('选择两个文件进行比较','Choose two files') : t('选择左右两个文件夹','Choose two folders') }}</h2>
          <p>{{ mode==='file' ? t('自动识别图片和 UTF-8 文本，其他文件比较 SHA-256 摘要。','Images and UTF-8 text open automatically. Other files are compared by SHA-256.') : t('按相对路径匹配文件。比较完成后，可选择文件复制到另一侧。','Match files by relative path, then choose which files to copy.') }}</p>
        </div>
      </template>
    </template>

    <dialog ref="settings" class="modal settings" aria-labelledby="settings-title">
      <header><h2 id="settings-title">{{ t('显示设置','Display settings') }}</h2>
        <button class="icon-button" :aria-label="t('关闭','Close')" @click="settings?.close()"><X :size="18"/></button>
      </header>
      <div class="dialog-body">
        <TosPreferencesForm/>
        <TosConnectionReport/>
        <p class="hint">{{ metadata.name[language] }} · {{ metadata.version }} · {{ demo ? t('内存演示','In-memory demo') : 'TOS 7' }}</p>
      </div>
    </dialog>
  </TosAppShell>
</template>
