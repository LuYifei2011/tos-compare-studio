import test from 'node:test'
import assert from 'node:assert/strict'
import { compareFolders, copyPlan, exportCSV } from '../src/compare.ts'

const roots = { left: '/Volume1/work', right: '/Volume1/backup' }
const stamp = { size: 3, modifiedAt: '2026-12-10T03:00:00Z' }

// Trailing slashes describe directories in this small in-memory listing.
function scan(tree, inspect) {
  const provider = {
    async list(path) {
      const names = tree[path]
      if (names instanceof Error) throw names
      assert.ok(names, 'Unexpected directory ' + path)
      return { entries: names.map(item => {
        const name = item.replace(/\/$/, '')
        const type = item.endsWith('/') ? { kind: 'directory' } : { kind: 'file', ...stamp }
        return { name, path: path + '/' + name, ...type }
      }) }
    },
  }
  return compareFolders(roots, !!inspect, provider, inspect, new AbortController().signal, () => {})
}

test('matching size and time remain unchecked until content verification', async () => {
  const tree = { '/Volume1/work': ['a'], '/Volume1/backup': ['a'] }
  const left = { ...stamp, sha256: 'a'.repeat(64) }
  const right = { ...stamp, sha256: 'b'.repeat(64) }
  assert.equal((await scan(tree))[0].status, 'unchecked')
  assert.equal((await scan(tree, async () => ({ left, right })))[0].status, 'different')
  assert.equal((await scan(tree, async () => ({ left, right: left })))[0].status, 'same')
  const [stale] = await scan(tree, async () => ({ left, right: { ...right, size: 4 } }))
  assert.equal(stale.status, 'failed')
  assert.equal(copyPlan(stale, roots, 'right'), null)
})

test('single-sided trees retain relative paths and type conflicts stop traversal', async () => {
  const rows = await scan({
    '/Volume1/work': ['drafts/', 'index/'],
    '/Volume1/work/drafts': ['notes.md'],
    '/Volume1/backup': ['index', 'empty/'],
    '/Volume1/backup/empty': [],
  })
  assert.equal(rows.length, 3)
  assert.deepEqual(Object.fromEntries(rows.map(row => [row.relative, row.status])), {
    'drafts/notes.md': 'left', index: 'conflict', empty: 'right',
  })
  const notes = rows.find(row => row.relative === 'drafts/notes.md')
  assert.equal(copyPlan(notes, roots, 'left'), null)
  assert.deepEqual(copyPlan(notes, roots, 'right'), {
    fromRoot: roots.left, toRoot: roots.right, relative: 'drafts/notes.md',
    source: stamp, target: null, overwrite: false,
  })
})

test('an unreadable subdirectory cannot be interpreted as an empty destination', async () => {
  const denied = new Error('FILE_ACCESS_DENIED')
  await assert.rejects(scan({
    '/Volume1/work': ['private/'], '/Volume1/work/private': ['a'],
    '/Volume1/backup': ['private/'], '/Volume1/backup/private': denied,
  }), denied)
})

test('right-to-left overwrite carries each side’s own snapshot', () => {
  const old = { size: 0, modifiedAt: '2026-12-01T02:00:00Z' }
  const row = { relative: 'a', status: 'different', left: { kind: 'file', ...old }, right: { kind: 'file', ...stamp } }
  assert.deepEqual(copyPlan(row, roots, 'left'), {
    fromRoot: roots.right, toRoot: roots.left, relative: 'a',
    source: stamp, target: old, overwrite: true,
  })
})

test('CSV quotes filenames and neutralizes formula-like values including leading spaces', () => {
  assert.equal(exportCSV([['=3+4', '  @name', 'a,"b"'], ['普通.txt', 0, undefined]]),
    `\uFEFF"'=3+4","'  @name","a,""b"""\r\n"普通.txt","0",""`)
})
