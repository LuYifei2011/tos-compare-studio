import { diffArrays } from 'diff'

export interface Options {
  ignoreSpace?: boolean
  ignoreCase?: boolean
  ignoreEol?: boolean
}

interface Line {
  number: number
  value: string
  eol: string
}

export interface Row {
  left?: Line
  right?: Line
  block: number | null
  showEol: boolean
}

function lines(text: string) {
  const result: Line[] = []
  for (const [raw, value, eol] of text.matchAll(/([^\r\n]*)(\r\n?|\n|$)/g)) {
    if (raw === '') break
    if (result.length === 100_000 || value.length > 65_536) return null
    result.push({ number: result.length + 1, value, eol })
  }
  return result
}

function key(value: string, options: Options) {
  const s = options.ignoreSpace ? value.replace(/\s+/gu, '') : value
  return options.ignoreCase ? s.toLowerCase() : s
}

// Align on line bodies first. A change between LF and CRLF must not destroy
// all anchors in a file that also contains insertions or deletions.
export function align(left: string, right: string, options: Options = {}) {
  const a = lines(left)
  const b = lines(right)
  if (!a || !b) return null

  const x = a.map(line => key(line.value, options))
  const y = b.map(line => key(line.value, options))
  const changes = diffArrays(x, y, { timeout: 180, maxEditLength: 1200 })
  const rows: Row[] = []
  const blocks: number[] = []
  let i = 0, j = 0

  const pairUntil = (endA: number, endB: number) => {
    while (i < endA || j < endB) {
      const left = i < endA ? a[i] : undefined
      const right = j < endB ? b[j] : undefined
      const showEol = !!left && !!right && !options.ignoreEol && left.eol !== right.eol
      const changed = !left || !right || showEol || x[i] !== y[j]
      if (changed && (!rows.length || rows.at(-1)?.block === null)) blocks.push(rows.length)
      rows.push({ left, right, block: changed ? blocks.length - 1 : null, showEol })
      if (left) i++
      if (right) j++
    }
  }

  // Pair adjacent deletions and insertions as replacements, padding the
  // shorter side. A large insertion should not shift an unchanged tail
  // even if we exhaust the edit budget and align the rest by line number.
  if (!changes) {
    let tail = 0
    while (tail < Math.min(x.length, y.length) && x.at(-tail - 1) === y.at(-tail - 1)) tail++
    pairUntil(x.length - tail, y.length - tail)
  }
  let endA = 0, endB = 0
  for (const change of changes ?? []) {
    if (change.removed) endA += change.count
    else if (change.added) endB += change.count
    else {
      pairUntil(endA, endB)
      endA += change.count
      endB += change.count
      pairUntil(endA, endB)
    }
  }
  pairUntil(a.length, b.length)
  return { rows, blocks, byNumber: !changes }
}

interface Part {
  text: string
  marked: boolean
}

// Map normalized comparisons back onto original Unicode code points. This
// keeps original casing, spacing and surrogate pairs intact in both panes.
function tokens(value: string, options: Options) {
  const chars = Array.from(value)
  const keys: string[] = []
  const positions: number[] = []
  chars.forEach((char, index) => {
    const token = key(char, options)
    if (token) {
      keys.push(token)
      positions.push(index)
    }
  })
  return { chars, keys, positions }
}

export function inline(row: Row, options: Options = {}) {
  const left = row.left?.value ?? ''
  const right = row.right?.value ?? ''
  const plain = {
    left: [{ text: left, marked: false }],
    right: [{ text: right, marked: false }],
  }
  if (row.block === null || !row.left || !row.right || left === right || left.length + right.length > 4096) {
    return plain
  }

  const a = tokens(left, options)
  const b = tokens(right, options)
  const changes = diffArrays(a.keys, b.keys, { maxEditLength: 96, timeout: 5 })
  if (!changes) return plain

  function parts(side: typeof a, removal: boolean) {
    const marks = new Set<number>()
    let position = 0
    for (const change of changes ?? []) {
      if (removal ? change.added : change.removed) continue
      if (change.added || change.removed) {
        for (let i = 0; i < change.count; i++) marks.add(side.positions[position + i])
      }
      position += change.count
    }
    const result: Part[] = []
    side.chars.forEach((char, index) => {
      const marked = marks.has(index)
      const last = result.at(-1)
      if (last?.marked === marked) last.text += char
      else result.push({ text: char, marked })
    })
    return result
  }
  return { left: parts(a, true), right: parts(b, false) }
}

// The right side is the base. Keep every untouched line byte-for-byte,
// including its original line ending. When an ignored missing newline ends
// up inside the output, take the other side's separator at that boundary.
export function mergedText(rows: Row[], selected: ReadonlySet<number>) {
  const parts: string[] = []
  let previous: Line | undefined
  let separator = ''
  for (const row of rows) {
    const fromLeft = row.block !== null && selected.has(row.block)
    const line = fromLeft ? row.left : row.right
    if (!line) continue
    if (previous) parts.push(previous.eol || separator || '\n')
    parts.push(line.value)
    separator = (fromLeft ? row.right : row.left)?.eol ?? ''
    previous = line
  }
  if (previous) parts.push(previous.eol)
  return parts.join('')
}
