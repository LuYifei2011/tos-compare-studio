<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { ChevronsLeftRight, Columns2, ScanLine, SquareSplitHorizontal } from '@lucide/vue'
import { geometry, renderDifference, renderImage, type ImageSource, type Size } from './image.ts'

const props = defineProps<{ left: ImageSource; right: ImageSource; english: boolean }>()
const t = (zh: string, en: string) => props.english ? en : zh
const modes = computed(() => ({
  wipe: { title: t('滑动对比', 'Slider'), icon: SquareSplitHorizontal },
  pair: { title: t('并排查看', 'Side by side'), icon: Columns2 },
  diff: { title: t('像素差异', 'Pixel diff'), icon: ScanLine },
}))
const mode = ref<keyof typeof modes.value>('wipe')
const original = ref(false)
const position = ref(50)
const sides = ['left', 'right'] as const
type Side = typeof sides[number]
const viewport = ref<HTMLElement>()
const size = ref<Size>({ width: 0, height: 0 })
const panes = {} as Record<Side, HTMLElement>
const canvases = {} as Record<Side, HTMLCanvasElement>
const overlay = ref<HTMLCanvasElement>()
const dimensions = ref<Record<Side, Size>>()
const error = ref(false)
const diffError = ref(false)
const progress = ref(0)
const stats = ref<Awaited<ReturnType<typeof renderDifference>>>()
const bounds = computed(() => {
  const images = dimensions.value ?? props
  return geometry(images.left, images.right)
})
const scale = computed(() => {
  if (original.value || !dimensions.value) return 1
  const width = mode.value === 'pair' ? (size.value.width - 1) / 2 : size.value.width
  return Math.min(8, Math.max(1, width - 36) / bounds.value.width,
    Math.max(1, size.value.height - 36) / bounds.value.height)
})
function scaled(image: Size) {
  return { width: image.width * scale.value + 'px', height: image.height * scale.value + 'px' }
}

function sync(side: Side) {
  const target = panes[side === 'left' ? 'right' : 'left']
  const source = panes[side]
  if (target && source && mode.value !== 'diff') {
    if (target.scrollLeft !== source.scrollLeft) target.scrollLeft = source.scrollLeft
    if (target.scrollTop !== source.scrollTop) target.scrollTop = source.scrollTop
  }
}
function clear(canvas?: HTMLCanvasElement) {
  if (canvas) canvas.width = canvas.height = 0
}

let load: AbortController | undefined
let observer: ResizeObserver
async function decode() {
  load?.abort()
  const { signal } = load = new AbortController()
  error.value = false
  dimensions.value = undefined
  for (const side of sides) clear(canvases[side])
  try {
    // Decode sequentially to avoid keeping two temporary bitmaps in memory.
    const left = await renderImage(props.left, canvases.left, signal)
    const right = await renderImage(props.right, canvases.right, signal)
    signal.throwIfAborted()
    dimensions.value = { left, right }
  } catch {
    if (signal.aborted) return
    error.value = true
    for (const side of sides) clear(canvases[side])
  }
}
onMounted(() => {
  observer = new ResizeObserver(([entry]) => {
    size.value = { width: entry.contentRect.width, height: entry.contentRect.height }
  })
  observer.observe(viewport.value!)
  void decode()
})
watch([() => props.left, () => props.right], decode, { flush: 'post' })
watch([mode, dimensions], async ([view, images], _, onCleanup) => {
  stats.value = undefined
  diffError.value = false
  progress.value = 0
  if (view !== 'diff' || !images || !overlay.value) return
  const job = new AbortController()
  const output = overlay.value
  onCleanup(() => { job.abort(); clear(output) })
  try {
    const result = await renderDifference(canvases.left, canvases.right, output, job.signal,
      percent => { progress.value = percent })
    if (!job.signal.aborted) stats.value = result
  } catch {
    if (job.signal.aborted) return
    clear(output)
    diffError.value = true
  }
})
onBeforeUnmount(() => {
  observer.disconnect()
  load?.abort()
  for (const side of sides) clear(canvases[side])
  clear(overlay.value)
})
</script>

<template>
  <section class="image-view" :aria-label="t('图片比较','Image comparison')">
    <div class="tools">
      <div class="switches">
        <button v-for="(item, key) in modes" :key="key" :aria-pressed="mode === key" @click="mode = key">
          <component :is="item.icon" :size="15" aria-hidden="true"/>{{ item.title }}
        </button>
      </div>
      <div class="switches">
        <button :aria-pressed="!original" @click="original = false">{{ t('适应窗口', 'Fit') }}</button>
        <button :aria-pressed="original" @click="original = true">100%</button>
      </div>
    </div>
    <div ref="viewport" class="images" :class="[mode, { magnified: scale >= 2 }]">
      <p v-if="error" class="message" role="alert">{{ t('图片无法解码，请检查文件是否损坏或更换浏览器。','Unable to decode the images. Check the files or try another browser.') }}</p>
      <p v-else-if="!dimensions" class="message" role="status">{{ t('正在解码图片…','Decoding images…') }}</p>
      <template v-for="side in sides" :key="side">
        <div v-show="dimensions && mode !== 'diff'" :ref="el => panes[side] = el as HTMLElement"
          class="pane" :class="side" @scroll="sync(side)">
          <div class="frame" :style="{ ...scaled(bounds), '--split': position + '%' }">
            <div class="picture">
              <canvas :ref="el => canvases[side] = el as HTMLCanvasElement" :style="scaled(dimensions?.[side] ?? props[side])"
                role="img" :aria-label="side === 'left' ? t('左图','Left image') : t('右图','Right image')"></canvas>
            </div>
            <template v-if="mode === 'wipe' && side === 'right'">
              <input type="range" min="0" max="100" step="1" v-model.number="position"
                :aria-label="t('滑动比较，调整左图显示比例','Slide to adjust the visible portion of the left image')"
                :aria-valuetext="position + '%'"/>
              <span class="divider"><ChevronsLeftRight :size="18" aria-hidden="true"/></span>
            </template>
          </div>
        </div>
      </template>
      <template v-if="dimensions && mode === 'diff'">
        <p v-if="diffError" class="message" role="alert">{{ t('无法读取像素，请尝试较小的图片。','Could not read pixels. Try smaller images.') }}</p>
        <p v-else-if="!stats" class="message" role="status">{{ t('正在比较像素…','Comparing pixels…') }} {{ progress }}%</p>
      </template>
      <div v-show="dimensions && mode === 'diff' && stats" class="pane">
        <div class="frame" :style="scaled(bounds)">
          <div v-for="side in sides" :key="side" class="outside" :style="scaled(dimensions?.[side] ?? props[side])"></div>
          <canvas ref="overlay" :style="scaled(bounds.common)" role="img" :aria-label="t('像素差异图','Pixel difference map')"></canvas>
        </div>
      </div>
    </div>
    <div class="details" v-if="dimensions">
      <span>{{ t('左','Left') }} {{ dimensions.left.width }} × {{ dimensions.left.height }}</span>
      <span>{{ t('右','Right') }} {{ dimensions.right.width }} × {{ dimensions.right.height }}</span>
      <template v-if="mode === 'diff' && stats">
        <strong role="status">{{ t('差异像素','Changed pixels') }} {{ stats.changed.toLocaleString() }} / {{ stats.area.toLocaleString() }}</strong>
        <span class="legend" v-if="stats.changed > stats.outside">{{ t('像素不同','Different') }}</span>
        <span class="legend extra" v-if="stats.outside">{{ t('仅一侧有图像','One side only') }}</span>
      </template>
      <span class="first-frame" v-if="left.mime === 'image/gif' || right.mime === 'image/gif'">{{ t('GIF 仅比较首帧','First GIF frame only') }}</span>
    </div>
  </section>
</template>

<style scoped>
.image-view {
  min-height: 0;
  min-width: 0;
  flex: 1;
  display: flex;
  flex-direction: column;
  font-size: 12px;
  color: var(--ink);
  background: var(--panel);
}
.tools, .details, .switches, button, .legend { display: flex; align-items: center; }
.tools, .details { padding: 7px 16px; flex-wrap: wrap; gap: 6px 14px; }
.tools { justify-content: space-between; border-bottom: 1px solid var(--line); }
.switches { gap: 2px; }
button {
  gap: 6px;
  border: 1px solid transparent;
  border-radius: 5px;
  padding: 0 9px;
  height: 29px;
  white-space: nowrap;
  color: var(--muted);
  background: transparent;
}
button:hover { background: var(--soft); color: var(--ink); }
button[aria-pressed="true"] { color: var(--blue); background: var(--tint); font-weight: 500; }
.details { border-top: 1px solid var(--line); color: var(--muted); font-variant-numeric: tabular-nums; }
.details strong { font-weight: 500; color: var(--ink); }
.first-frame { margin-left: auto; }
.legend { gap: 5px; }
.legend::before { content: ''; height: 9px; width: 9px; border-radius: 2px; background: #ed234b; }
.legend.extra::before, .outside { background: #eeb140; }
.images {
  display: flex;
  flex: 1;
  position: relative;
  min-height: 0;
  overflow: hidden;
  background: var(--soft);
}
.images.pair { gap: 1px; background: var(--line); }
.pane {
  flex: 1;
  display: flex;
  padding: 16px;
  min-width: 0;
  overflow: auto;
  background: var(--soft);
}
.frame { position: relative; flex: none; margin: auto; }
.picture { position: absolute; inset: 0; background: var(--soft); }
.wipe .left { position: absolute; inset: 0; pointer-events: none; }
.wipe .right { position: relative; background: transparent; }
.wipe .right .picture { clip-path: inset(0 0 0 var(--split)); }
canvas, .outside { position: absolute; top: 0; left: 0; }
canvas {
  background: repeating-conic-gradient(#d4d8df 0 25%, #fff 0 50%) 0 0 / 16px 16px;
}
.magnified canvas { image-rendering: pixelated; }
input[type="range"] {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  opacity: 0;
  cursor: ew-resize;
  margin: 0;
  padding: 0;
  appearance: none;
  touch-action: pan-y;
}
input[type="range"]::-webkit-slider-thumb { appearance: none; width: 1px; height: 1px; }
input[type="range"]::-moz-range-thumb { width: 1px; height: 1px; }
.divider {
  pointer-events: none;
  position: absolute;
  inset: 0 auto 0 var(--split);
  transform: translateX(-50%);
  width: 2px;
  background: white;
  box-shadow: 0 0 0 1px #10234455, 0 0 7px #08122944;
  display: grid;
  place-content: center;
}
.divider svg {
  width: 30px;
  height: 30px;
  padding: 4px;
  color: #203450;
  border-radius: 50%;
  background: white;
  box-shadow: 0 1px 8px #08122955;
}
input:focus-visible + .divider svg { outline: 3px solid var(--blue); outline-offset: 2px; }
.message { margin: auto; padding: 16px; color: var(--muted); }
@media (max-width: 620px) {
  .tools, .details { padding: 6px 9px; gap: 4px 10px; }
  button { height: 33px; padding: 0 6px; }
  .first-frame { margin-left: 0; }
}
</style>
