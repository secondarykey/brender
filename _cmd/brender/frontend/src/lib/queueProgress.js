// キュー1件（QueueItem）の進捗の計算。キュー画面・実行結果・ミニモニターで共通に使う。
// フィールドの意味は Skill brender-render-pipeline を参照。
import { formatDuration } from './dateFormat'

// いまのフレームの中の進み（0〜1）
export function subFramePct(q) {
  const sample = Math.max(0, q.now_sample - 1)
  if (q.total_tiles > 0 && q.total_samples > 0) {
    const done  = q.now_tile * q.total_samples + sample
    return done / (q.total_tiles * q.total_samples)
  }
  if (q.total_samples > 0) return sample / q.total_samples
  return 0
}

export const isWaiting = q => q.status === 'waiting' || q.status === 'recovering'

// フレームのレンダリングに入っているか（準備中は false）
export const hasFrame = q => q.status === 'running' && q.now_frame > 0 && !!q.frame_active

// 全体の進み（%）。100% になるのは完了したときだけ（実行中は 99.99 で止める）
export function progressPct(q) {
  if (q.status === 'completed') return 100
  if (q.job_type === 'samples_comparison') {
    return Math.min(99.99, ((q.now_frame || 0) / (q.end_frame || 1)) * 100)
  }
  if (!hasFrame(q)) return 0
  const totalFrames = Math.max(1, q.end_frame - q.start_frame + 1)
  return Math.min(99.99, ((q.now_frame - q.start_frame + subFramePct(q)) / totalFrames) * 100)
}

// 開始からいままでの時間
export const elapsed = (startedAt, t) => formatDuration(startedAt, new Date(), t)

// 完了予定までの残り
export function formatETA(iso, t) {
  if (!iso) return null
  const d = new Date(iso)
  const diffSec = Math.floor((d - new Date()) / 1000)
  if (diffSec <= 0) return t('queue.almostComplete')
  if (diffSec < 60) return `約${diffSec}${t('time.seconds')}後`
  if (diffSec < 3600) return `約${Math.floor(diffSec / 60)}${t('time.minutes')}後`
  return `約${Math.floor(diffSec / 3600)}${t('time.hours')}${Math.floor((diffSec % 3600) / 60)}${t('time.minutes')}後`
}
