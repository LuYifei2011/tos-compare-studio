export interface Size { width: number; height: number }
export interface ImageSource extends Size { mime: string; base64: string }

export function geometry(left: Size, right: Size) {
  const width = Math.min(left.width, right.width)
  const height = Math.min(left.height, right.height)
  // Only count pixels belonging to at least one image. For a landscape and
  // portrait pair, the lower right of the bounding rectangle may be empty.
  const area = left.width * left.height + right.width * right.height - width * height
  return {
    width: Math.max(left.width, right.width), height: Math.max(left.height, right.height),
    common: { width, height }, area, outside: area - width * height,
  }
}

// Reuse the first readback as the output stripe. Visible changes turn red,
// unchanged pixels become a muted grayscale reference.
export function highlight(left: Uint8ClampedArray, right: Uint8ClampedArray) {
  let changes = 0
  for (let i = 0; i < left.length; i += 4) {
    const alpha = left[i + 3]
    if (alpha !== right[i + 3] || (alpha !== 0 &&
      (left[i] !== right[i] || left[i + 1] !== right[i + 1] || left[i + 2] !== right[i + 2]))) {
      changes++
      left[i] = 237
      left[i + 1] = 35
      left[i + 2] = 75
    } else {
      const gray = (left[i] * 3 + left[i + 1] * 6 + left[i + 2]) / 10
      left[i] = left[i + 1] = left[i + 2] = 235 - (255 - gray) * alpha / 510
    }
    left[i + 3] = 255
  }
  return changes
}

function context(canvas: HTMLCanvasElement) {
  const ctx = canvas.getContext('2d', { willReadFrequently: true })
  if (!ctx || ctx.isContextLost?.()) throw new Error('CANVAS_UNAVAILABLE')
  return ctx
}

export async function renderImage(source: ImageSource, canvas: HTMLCanvasElement, signal: AbortSignal) {
  const { mime, width, height, base64 } = source
  if (!['image/png', 'image/jpeg', 'image/gif'].includes(mime) ||
      !Number.isInteger(width) || !Number.isInteger(height) || Math.min(width, height) < 1 ||
      Math.max(width, height) > 16384 || width * height > 16_000_000 ||
      typeof base64 !== 'string' || base64.length > 4 * Math.ceil((8 << 20) / 3)) {
    throw new Error('INVALID_IMAGE')
  }
  const raw = atob(base64)
  if (raw.length > (8 << 20)) throw new Error('INVALID_IMAGE')
  const bytes = new Uint8Array(raw.length)
  for (let i = 0; i < bytes.length; i++) bytes[i] = raw.charCodeAt(i)
  const bitmap = await createImageBitmap(new Blob([bytes], { type: mime }), { imageOrientation: 'from-image' })
  try {
    signal.throwIfAborted()
    // EXIF can rotate the decoded first frame by a quarter turn.
    if (!(width === bitmap.width && height === bitmap.height) &&
        !(width === bitmap.height && height === bitmap.width)) throw new Error('INVALID_IMAGE')
    canvas.width = bitmap.width
    canvas.height = bitmap.height
    context(canvas).drawImage(bitmap, 0, 0)
    return { width: bitmap.width, height: bitmap.height }
  } finally {
    bitmap.close()
  }
}

export async function renderDifference(left: HTMLCanvasElement, right: HTMLCanvasElement, output: HTMLCanvasElement,
  signal: AbortSignal, progress: (percent: number) => void) {
  const { common: { width, height }, area, outside } = geometry(left, right)
  output.width = width
  output.height = height
  const a = context(left), b = context(right), result = context(output)
  const step = Math.max(1, Math.floor(131072 / width))
  let changed = outside
  let start = performance.now()
  for (let y = 0; y < height; y += step) {
    signal.throwIfAborted()
    const rows = Math.min(height - y, step)
    const first = a.getImageData(0, y, width, rows)
    const second = b.getImageData(0, y, width, rows)
    changed += highlight(first.data, second.data)
    result.putImageData(first, 0, y)
    if (performance.now() - start > 8 && y + rows < height) {
      progress(Math.floor(100 * (y + rows) / height))
      await new Promise(resolve => setTimeout(resolve, 0))
      start = performance.now()
    }
  }
  signal.throwIfAborted()
  if ([a, b, result].some(ctx => ctx.isContextLost?.())) throw new Error('CANVAS_UNAVAILABLE')
  return { changed, area, outside }
}
