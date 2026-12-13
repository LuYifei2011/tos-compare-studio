import test from 'node:test'
import assert from 'node:assert/strict'
import { align, inline, mergedText } from '../src/diff.ts'

test('mixed insertion, replacement and deletion preserve line numbers and navigation', () => {
  const { rows, blocks } = align('start\nold\nkeep\nremoved\nend', 'start\nnew\nextra\nkeep\nend')
  assert.deepEqual(rows.map(r => [r.left?.number, r.right?.number]), [
    [1, 1], [2, 2], [undefined, 3], [3, 4], [4, undefined], [5, 5],
  ])
  assert.deepEqual(blocks, [1, 4])
  assert.equal(rows[2].block, 0)
  assert.equal(rows[3].block, null)
})

test('an empty file, a blank line and a missing final newline stay distinguishable', () => {
  assert.equal(align('', '').rows.length, 0)
  assert.deepEqual(align('', '\n').blocks, [0])
  const { rows } = align('a\r\nb', 'a\nx\nb\n')
  assert.equal(rows[0].showEol, true)
  assert.equal(rows[1].left, undefined)
  assert.equal(rows[2].showEol, true)
  assert.deepEqual(align('a\r\nb', 'a\nx\nb\n', { ignoreEol: true }).blocks, [1])
})

test('ignoring case and spaces preserves original display and marks just the changed code points', () => {
  const options = { ignoreCase: true, ignoreSpace: true }
  const { blocks, rows } = align('ABC\tD\nA 🦆Z', 'Abcd\na🐧 z', options)
  assert.deepEqual(blocks, [1])
  assert.deepEqual(inline(rows[1], options), {
    left: [{ text: 'A ', marked: false }, { text: '🦆', marked: true }, { text: 'Z', marked: false }],
    right: [{ text: 'a', marked: false }, { text: '🐧', marked: true }, { text: ' z', marked: false }],
  })
})

test('a large insertion preserves tail alignment after the edit budget is exhausted', () => {
  const { rows, byNumber } = align('start\nend', 'start\n' + 'y\n'.repeat(1500) + 'end')
  assert.equal(byNumber, true)
  assert.equal(rows.at(-2).left, undefined)
  assert.equal(rows.at(-2).block, 0)
  assert.equal(rows.at(-1).right.number, 1502)
  assert.equal(rows.at(-1).left.number, 2)
  assert.equal(rows.at(-1).block, null)
})

test('merging selected blocks preserves unselected insertions, original line endings and missing final newline', () => {
  const { rows } = align('new\nkeep\ninsert\nanchor\nfinal', 'old\r\nkeep\nanchor\nfinal\nextra\n')
  assert.equal(mergedText(rows, new Set([0, 1])), 'new\nkeep\ninsert\nanchor\nfinal\nextra\n')
  assert.equal(mergedText(rows, new Set([0, 1, 2])), 'new\nkeep\ninsert\nanchor\nfinal')
  const tail = align('a\r\nb', 'a', { ignoreEol: true })
  assert.equal(mergedText(tail.rows, new Set([0])), 'a\r\nb')
})
