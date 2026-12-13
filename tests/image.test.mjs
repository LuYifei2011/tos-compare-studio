import assert from 'node:assert/strict'
import test from 'node:test'
import { geometry, highlight } from '../src/image.ts'

test('landscape and portrait images count every one-sided pixel but no empty corner', () => {
  const result = geometry({ width: 4, height: 2 }, { width: 3, height: 5 })
  assert.deepEqual(result.common, { width: 3, height: 2 })
  assert.equal(result.area, 17)
  assert.equal(result.outside, 11)
})

test('pixel comparison includes alpha changes and ignores invisible RGB in fully transparent pixels', () => {
  const left = new Uint8ClampedArray([30, 80, 3, 0, 20, 4, 2, 54, 175, 240, 6, 255, 9, 20, 40, 255])
  const right = new Uint8ClampedArray([0, 0, 0, 0, 20, 4, 2, 55, 175, 240, 7, 255, 9, 20, 40, 255])
  assert.equal(highlight(left, right), 2)
  assert.equal(left[0], left[1])
  assert.notEqual(left[4], left[5])
  assert.notEqual(left[8], left[9])
  assert.equal(left[12], left[13])
})
