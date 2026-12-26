import { describe, it, expect, vi } from 'vitest'
import { progressPct } from './queueProgress'

vi.mock('../languages', () => ({ default: { language: 'en' } }))

const Q = { status: 'running', start_frame: 1, end_frame: 4, now_frame: 3, frame_active: true,
  now_tile: 0, total_tiles: 0, now_sample: 0, total_samples: 0 }

describe('progressPct', () => {
  it.each([
    ['フレームの途中', { total_samples: 100, now_sample: 51 }, 62.5],
    ['準備中は 0',     { frame_active: false }, 0],
    ['待ちは 0',       { status: 'waiting' }, 0],
    ['実行中は 100 にしない', { now_frame: 5 }, 99.99],
    ['完了は 100',     { status: 'completed' }, 100],
    ['サンプル比較は済んだ種類の数', { job_type: 'samples_comparison', start_frame: 0, end_frame: 4, now_frame: 1 }, 25],
  ])('%s', (_, over, want) => {
    expect(progressPct({ ...Q, ...over })).toBeCloseTo(want)
  })
})
