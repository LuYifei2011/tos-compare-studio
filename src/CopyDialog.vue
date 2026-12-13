<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { ArrowDown, X, TriangleAlert } from '@lucide/vue'
import { core } from './app.ts'
import { sideName, t } from './labels.ts'
import { formatSize, formatTime, other, type Plan, type Side, type Receipt } from './compare.ts'

const props = defineProps<{ plans: Plan[], to: Side, skipped: number }>()
const emit = defineEmits<{ close: [result?: Receipt] }>()
const dialog = ref<HTMLDialogElement>()
const confirmed = ref(false)
const running = ref(false)
const stop = ref(false)
const completed = ref(0)
const queued = ref(0)
const overwrites = computed(() => props.plans.filter(p => p.overwrite).length)
const bytes = computed(() => props.plans.reduce((n, p) => n + p.source.size, 0))
const controller = new AbortController()
onMounted(() => dialog.value?.showModal())
onUnmounted(() => { controller.abort(); dialog.value?.close() })
function close() { if (!running.value) emit('close') }

async function execute() {
  if (running.value || (overwrites.value && !confirmed.value)) return
  running.value = true
  let failure: Receipt['failure']
  for (const plan of props.plans) {
    if (stop.value || controller.signal.aborted) break
    try {
      const result = await core.api.request<{ queued: boolean }>('/copy', {
        body: plan, method: 'POST', signal: controller.signal, timeoutMs: 315000,
      })
      if (typeof result.queued !== 'boolean') throw new Error('COPY_UNCONFIRMED')
      if (result.queued) queued.value++
      completed.value++
    } catch (err) {
      failure = { name: plan.relative, error: err }
      break
    }
  }
  if (controller.signal.aborted) return
  emit('close', { submitted: completed.value, total: props.plans.length, queued: queued.value, stopped: stop.value, failure })
}
</script>

<template>
  <dialog ref="dialog" class="modal copy-modal" aria-labelledby="copy-title" @cancel.prevent="close">
    <header>
      <h2 id="copy-title">{{ to === 'right' ? t('从左侧复制到右侧','Copy left to right') : t('从右侧复制到左侧','Copy right to left') }}</h2>
      <button class="icon-button" :aria-label="t('关闭','Close')" :disabled="running" @click="close"><X :size="18"/></button>
    </header>
    <div class="dialog-body">
      <div class="route"><span>{{ sideName(other(to)) }}</span><bdi>{{ plans[0]!.fromRoot }}</bdi>
        <ArrowDown :size="15"/><span></span>
        <span>{{ sideName(to) }}</span><bdi>{{ plans[0]!.toRoot }}</bdi>
      </div>
      <div class="plan-list">
        <div v-for="plan in plans" :key="plan.relative">
          <span :class="plan.overwrite ? 'warning' : 'good'">{{ plan.overwrite ? t('覆盖','Replace') : t('新增','New') }}</span>
          <div><bdi>{{ plan.relative }}</bdi>
            <p v-if="plan.target" class="hint">{{ t('目标','Target') }} {{ formatSize(plan.target.size) }} · {{ formatTime(plan.target.modifiedAt) }}</p>
            <p v-if="plan.target" class="hint">{{ t('来源','Source') }} {{ formatSize(plan.source.size) }} · {{ formatTime(plan.source.modifiedAt) }}</p>
          </div><span v-if="!plan.target">{{ formatSize(plan.source.size) }}</span>
        </div>
      </div>
      <p>{{ plans.length }} {{ t('项','files') }} · {{ formatSize(bytes) }} · {{ t('缺失的子目录会自动创建。','Missing subfolders will be created.') }}</p>
      <p v-if="skipped">{{ t('已跳过来源侧不存在的文件','Skipped files missing on the source side') }} · {{ skipped }}</p>
      <template v-if="overwrites">
        <p class="warning"><TriangleAlert :size="15"/> {{ t('覆盖无法撤销。请确认目标文件无人编辑。','Replacement cannot be undone. Check that nobody is editing the target.') }}</p>
        <label class="check-label"><input type="checkbox" v-model="confirmed" :disabled="running"/>
          {{ t('我确认覆盖目标中的 ' + overwrites + ' 个文件','Replace ' + overwrites + ' existing files') }}
        </label>
      </template>
    </div>
    <footer v-if="running">
      <span role="status">{{ completed }} / {{ plans.length }}</span>
      <button class="button secondary" :disabled="stop" @click="stop = true">{{ t('当前项完成后停止','Stop after this file') }}</button>
    </footer>
    <footer v-else>
      <button class="button secondary" @click="close">{{ t('取消','Cancel') }}</button>
      <button class="button primary" :disabled="!!overwrites && !confirmed" @click="execute">{{ t('确认复制','Confirm copy') }}</button>
    </footer>
  </dialog>
</template>
