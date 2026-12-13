import type { TosFileEntry, TosFileProvider } from 'tos-app-core'

export type Side = 'left' | 'right'
export type Pair<T> = Record<Side, T>
export type Status = 'left' | 'right' | 'conflict' | 'different' | 'same' | 'time' | 'unchecked' | 'failed'
export interface Row {
  relative: string
  left?: TosFileEntry
  right?: TosFileEntry
  status: Status
  failure?: unknown
  digests?: Pair<string>
}
export interface Inspection {
  size: number
  modifiedAt?: string
  sha256: string
  text?: string
  image?: import('./image.ts').ImageSource
}
export type Inspect = (paths: Pair<string>, preview: boolean, signal: AbortSignal) => Promise<Pair<Inspection>>
export type Progress = { phase: 'list' | 'check', count: number, total?: number, path: string }
export const sides = ['left', 'right'] as const
export const other = (side: Side) => side === 'left' ? 'right' : 'left'

export function overlap(paths: Pair<string>) {
  const identify = (path: string) => path.replace(/^\/Volume\d+\/homes\//, '/home/') + '/'
  const l = identify(paths.left), r = identify(paths.right)
  return l.startsWith(r) || r.startsWith(l)
}

export function classify(left?: TosFileEntry, right?: TosFileEntry): Status {
  if (!left || !right) return left ? 'left' : 'right'
  if (left.kind !== right.kind) return 'conflict'
  if (left.size !== undefined && right.size !== undefined && left.size !== right.size) return 'different'
  if (left.modifiedAt && right.modifiedAt && Date.parse(left.modifiedAt) !== Date.parse(right.modifiedAt)) return 'time'
  return 'unchecked'
}

// Reject snapshots that no longer match what was listed. A comparison
// must never become a reason to overwrite a more recent file.
export function checked(row: Row, result: Pair<Inspection>): Row {
  for (const side of sides) {
    const entry = row[side]!, fresh = result[side]
    if ((entry.size !== undefined && entry.size !== fresh.size) ||
        (entry.modifiedAt && entry.modifiedAt !== fresh.modifiedAt)) throw new Error('FILE_CHANGED')
    if (!/^[a-f0-9]{64}$/.test(fresh.sha256)) throw new Error('FILE_RESPONSE_INVALID')
  }
  return { ...row, status: result.left.sha256 === result.right.sha256 ? 'same' : 'different',
    digests: { left: result.left.sha256, right: result.right.sha256 }, failure: undefined }
}

// Only descend into directories that can be paired. A file vs directory
// conflict is one result, and must not create "missing" children below it.
export async function compareFolders(
  roots: Pair<string>, verify: boolean, provider: TosFileProvider, inspect: Inspect,
  signal: AbortSignal, progress: (p: Progress) => void,
): Promise<Row[]> {
  const rows: Row[] = []
  const queue: { relative: string, left?: string, right?: string }[] = [{ relative: '', ...roots }]
  let visited = 0
  const list = async (path?: string) => path ? (await provider.list(path, { signal })).entries : []
  for (const dir of queue) {
    signal.throwIfAborted()
    progress({ phase: 'list', count: visited, path: dir.relative })
    const [left, right] = await Promise.all([list(dir.left), list(dir.right)])
    visited += left.length + right.length
    if (visited > 100000) throw new Error('SCAN_LIMIT')
    if (!left.length && !right.length && (!dir.left || !dir.right)) {
      const side = dir.left ? 'left' : 'right'
      rows.push({ relative: dir.relative, status: side,
        [side]: { kind: 'directory', path: dir[side]!, name: dir.relative.split('/').at(-1)! } })
    }
    const pairs = new Map<string, Partial<Pair<TosFileEntry>>>()
    for (const entry of left) pairs.set(entry.name, { left: entry })
    for (const entry of right) pairs.set(entry.name, { ...pairs.get(entry.name), right: entry })
    for (const [name, pair] of pairs) {
      const relative = dir.relative ? dir.relative + '/' + name : name
      if (pair.left?.kind !== 'file' && pair.right?.kind !== 'file') {
        queue.push({ relative, left: pair.left?.path, right: pair.right?.path })
      } else {
        rows.push({ relative, ...pair, status: classify(pair.left, pair.right) })
      }
    }
  }
  if (verify) {
    // A length mismatch proves inequality. Only hash the remaining pairs.
    const candidates = rows.filter(row => row.status === 'unchecked' || row.status === 'time')
    let next = 0, count = 0
    async function worker() {
      while (next < candidates.length) {
        signal.throwIfAborted()
        const row = candidates[next++]!
        progress({ phase: 'check', count, total: candidates.length, path: row.relative })
        try {
          const data = await inspect({ left: row.left!.path, right: row.right!.path }, false, signal)
          Object.assign(row, checked(row, data))
        } catch (failure) {
          signal.throwIfAborted()
          if ((failure as { status?: number })?.status === 401 || (failure as { status?: number })?.status === 403) throw failure
          row.status = 'failed'
          row.failure = failure
        }
        count++
      }
    }
    await Promise.all([worker(), worker()])
  }
  signal.throwIfAborted()
  return rows
}

export function copyPlan(row: Row, roots: Pair<string>, destination: Side) {
  const origin = other(destination), source = row[origin], target = row[destination]
  if (overlap(roots) || row.status === 'failed' || row.status === 'same' || source?.kind !== 'file' ||
      source.size === undefined || (target && (target.kind !== 'file' || target.size === undefined))) return null
  const snapshot = ({ size, modifiedAt }: TosFileEntry, side: Side) => ({
    size: size!, modifiedAt, ...(row.digests ? { sha256: row.digests[side] } : {}),
  })
  return {
    fromRoot: roots[origin], toRoot: roots[destination], relative: row.relative,
    source: snapshot(source, origin), target: target ? snapshot(target, destination) : null, overwrite: !!target,
  }
}
export interface Receipt {
  submitted: number
  total: number
  queued: number
  stopped: boolean
  failure?: { name: string, error: unknown }
}
export type Plan = NonNullable<ReturnType<typeof copyPlan>>

export function formatSize(size?: number) {
  if (size === undefined) return '—'
  if (size < 1024) return size + ' B'
  const i = Math.min(5, Math.floor(Math.log2(size) / 10))
  return Number((size / 1024 ** i).toFixed(1)) + ' ' + ['B','KiB','MiB','GiB','TiB','PiB'][i]
}

export function formatTime(value?: string) {
  if (!value) return '—'
  const d = new Date(value)
  const two = (n: number) => String(n).padStart(2, '0')
  return d.getFullYear() + '-' + two(d.getMonth()+1) + '-' + two(d.getDate()) + ' ' + two(d.getHours()) + ':' + two(d.getMinutes())
}

// Prefix potential spreadsheet formulas, including paths supplied by other NAS users.
export function exportCSV(records: (string | number | undefined)[][]) {
  return '\uFEFF' + records.map(row => row.map(value => {
    const cell = String(value ?? '')
    return '"' + (/^\s*[=+@\-]|^[\t\r\n]/.test(cell) ? "'" : '') + cell.replaceAll('"', '""') + '"'
  }).join(',')).join('\r\n')
}
