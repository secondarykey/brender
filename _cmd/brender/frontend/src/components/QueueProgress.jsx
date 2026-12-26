import { useTranslation } from 'react-i18next'
import { hasFrame, isWaiting, progressPct, formatETA } from '../lib/queueProgress'

function progressLabel(q, pctText, t) {
  const isRunning = q.status === 'running'
  if (q.job_type === 'samples_comparison') {
    const total = q.end_frame || 1
    if (isWaiting(q)) return t('queue.samplesComparison', { total })
    const done = q.status === 'completed' ? total : (q.now_frame || 0)
    return isRunning ? `sample ${done}/${total} (${q.log1 || ''}) ${pctText}%` : `sample ${done}/${total}`
  }
  const range = `${q.start_frame}–${q.end_frame}`
  if (hasFrame(q)) {
    const ave = q.average_sec > 0 ? ` ${q.average_sec.toFixed(1)}${t('queue.secondsPerFrame')}` : ''
    return `${q.now_frame}f (${range}${ave})`
  }
  return isRunning ? `${t('queue.preparing')}${range}f)` : `${range}f`
}

// キュー1件の進捗（バー・フレーム・Blender のログの最後の行）。
// キュー画面の一覧と、実行結果の「レンダリング結果」タブで共通に使う。
//   q … QueueItem。終わったジョブは status を終わりの状態にしたもの
export default function QueueProgress({ q }) {
  const { t } = useTranslation()
  const pctText = progressPct(q).toFixed(2)
  const eta     = q.job_type === 'samples_comparison' && q.status === 'running' ? formatETA(q.expected_at, t) : null
  const logText = q.log2 || ''
  return (
    <>
      <div className="progress-bar-track">
        <div className="progress-bar-fill" style={{ width: `${pctText}%` }} />
      </div>
      <div className="progress-meta">
        <span className="progress-frame">{progressLabel(q, pctText, t)}</span>
        {eta && <span className="progress-ave">{eta}</span>}
      </div>
      <div className="progress-log" title={logText}>{logText}</div>
    </>
  )
}
