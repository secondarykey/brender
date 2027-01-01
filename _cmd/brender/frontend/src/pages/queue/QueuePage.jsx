import { useState, useEffect, useCallback, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { QueueApi } from '../../lib/api'
import { useMessage, useToast } from '../../lib/toast'
import { onAppEvent } from '../../lib/appEvents'
import JobDetailDialog from '../../components/JobDetailDialog'
import ConfirmDialog from '../../components/ConfirmDialog'
import Pagination from '../../components/Pagination'
import QueueProgress from '../../components/QueueProgress'
import { formatDate, formatDateFull, formatDuration } from '../../lib/dateFormat'
import { elapsed, formatETA } from '../../lib/queueProgress'
import { addFinished, clearFinished, refreshFinished, useFinishedJobs } from '../../lib/finishedJobs'
import { isWails } from '../../lib/api/_client'
import SystemStats from '../../components/SystemStats'

function StatusBadge({ status }) {
  const { t } = useTranslation()
  return <span className={`status-badge status-${status}`}>{t(`status.${status}`)}</span>
}

// 終わったジョブを、そのときの設定でもう一度キューに入れる（ワークスペースの今の設定は使わない）。
// 確認は挟まない。間違えたらキューからキャンセルできる。
function RerunButton({ id }) {
  const { t } = useTranslation()
  const { showError } = useMessage()
  const { showToast } = useToast()
  const [busy, setBusy] = useState(false)

  const handleClick = async (e) => {
    e.stopPropagation() // 実行履歴は行のクリックで詳細を開く
    setBusy(true)
    showError('')
    try {
      await QueueApi.rerun({ id })
      showToast(t('queue.rerunDone'))
    } catch (err) {
      showError(String(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <button className="btn btn-run btn-sm" title={t('queue.rerunTitle')} onClick={handleClick} disabled={busy}>
      {busy ? t('common.enqueueing') : t('queue.rerun')}
    </button>
  )
}

// 見ている間に終わったジョブの行。待っていた行の位置のまま、結果へ移れるようにする。
//   entry … lib/finishedJobs の { item, job }。job が取れるまでは消える直前の表示のまま
function FinishedRow({ entry: { item, job }, navigate }) {
  const { t } = useTranslation()
  const q = job
    ? { ...item, name: job.name, status: job.status || item.status, log2: job.status === 'error' ? job.error_msg : '' }
    : item
  return (
    <tr className={q.status === 'error' ? 'row-error' : ''}>
      <td>
        <button className="link-btn" onClick={() => navigate && navigate('job', {
          ...(job ? { job } : { jobID: item.id }),
          initialTab: 'render',
          backPage: 'queue',
          backParams: {},
        })}>
          {q.name || '—'}
        </button>
      </td>
      <td className="col-status"><StatusBadge status={q.status} /></td>
      <td className="queue-progress-cell"><QueueProgress q={q} /></td>
      <td className="col-datetime date-cell">
        <div>{formatDate(job?.started_at || item.started_at)}</div>
        {job?.completed_at && <div className="cell-sub">{formatDate(job.completed_at)}</div>}
      </td>
      <td className="col-duration duration-cell">
        {job ? formatDuration(job.started_at, job.completed_at, t) : elapsed(item.started_at, t)}
      </td>
      <td className="col-action">
        {job?.status && item.can_cancel !== false && <RerunButton id={item.id} />}
      </td>
    </tr>
  )
}

// ── 実行中タブ ────────────────────────────────────────────
function ActiveTab({ navigate }) {
  const { t } = useTranslation()
  const { showError } = useMessage()
  const [items, setItems]           = useState([])
  const [confirmId, setConfirmId]   = useState(null)
  const [cancelling, setCancelling] = useState(false)
  const finished = useFinishedJobs()
  const shownRef = useRef([])               // いま出している一覧（消えたものを見つける）
  const seqRef   = useRef({ sent: 0, shown: 0 })

  const load = useCallback(() => {
    const seq = ++seqRef.current.sent
    QueueApi.listItems()
      .then(res => {
        // 定期の取得とイベントの取得が重なり、古い返事があとから届くことがある
        if (seq < seqRef.current.shown) return
        seqRef.current.shown = seq
        const list = res || []
        addFinished(shownRef.current.filter(q => !list.some(n => n.id === q.id)))
        shownRef.current = list
        setItems(list)
      })
      .catch(err => showError(String(err)))
  }, [])

  useEffect(() => { refreshFinished() }, [])

  useEffect(() => { load() }, [load])

  useEffect(() => {
    const timer = setInterval(load, 2000)
    return () => clearInterval(timer)
  }, [load])

  useEffect(() => onAppEvent('queue:changed', load), [load])

  const handleCancel = async () => {
    setCancelling(true)
    try {
      await QueueApi.cancel({ id: confirmId })
      setConfirmId(null)
      load()
    } catch (err) {
      showError(String(err))
    } finally {
      setCancelling(false)
    }
  }

  const confirmItem = items.find(q => q.id === confirmId)

  // ID は登録順（UUID v7）。終わった行も、待っていたときの位置に残す
  // （終わったものを足すのと items の更新は別々に描画されるので、その間に両方へ出さない）
  const rows = [
    ...items.filter(q => !finished.some(e => e.item.id === q.id)).map(item => ({ item })),
    ...finished.map(entry => ({ item: entry.item, entry })),
  ]
    .sort((a, b) => (a.item.id < b.item.id ? -1 : 1))

  return (
    <>
      {rows.length === 0 ? (
        <p className="empty-msg">{t('queue.noJobs')}</p>
      ) : (
        <table className="queue-table">
          <thead>
            <tr>
              <th className="col-name">{t('table.jobName')}</th>
              <th className="col-status">{t('table.status')}</th>
              <th className="col-progress" style={{ width: 300, minWidth: 300, maxWidth: 300 }}>{t('table.frameProgress')}</th>
              <th className="col-datetime">{t('table.startExpected')}</th>
              <th className="col-duration">{t('table.elapsedRemaining')}</th>
              <th className="col-action"></th>
            </tr>
          </thead>
          <tbody>
            {rows.map(({ item: q, entry }) => entry ? (
              <FinishedRow key={q.id} entry={entry} navigate={navigate} />
            ) : (
              <tr key={q.id} className={q.status === 'running' ? 'row-running' : ''}>
                <td>
                  <button className="link-btn" onClick={() => navigate && navigate('job', {
                    jobID: q.id,
                    initialTab: 'render',
                    backPage: 'queue',
                    backParams: {},
                  })}>
                    {q.name || '—'}
                  </button>
                </td>
                <td className="col-status"><StatusBadge status={q.status} /></td>
                <td className="queue-progress-cell"><QueueProgress q={q} /></td>
                <td className="col-datetime date-cell">
                  <div>{formatDate(q.started_at)}</div>
                  {q.expected_at && <div className="cell-sub">{formatDate(q.expected_at)}</div>}
                </td>
                <td className="col-duration duration-cell">
                  <div>{elapsed(q.started_at, t)}</div>
                  {q.expected_at && <div className="cell-sub">{formatETA(q.expected_at, t)}</div>}
                </td>
                <td className="col-action">
                  <button
                    className="btn btn-danger btn-sm"
                    onClick={() => setConfirmId(q.id)}
                    disabled={q.can_cancel === false}
                  >
                    {t('common.cancelAction')}
                  </button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}

      <ConfirmDialog
        open={!!confirmId}
        title={t('queue.confirmCancel')}
        onCancel={() => setConfirmId(null)}
        onConfirm={handleCancel}
        cancelLabel={t('common.back')}
        confirmLabel={cancelling ? t('common.cancelling') : t('common.cancelAction')}
        busy={cancelling}
      >
        {confirmItem && (
          <>
            <p><span className="dialog-label">{t('dialog.jobName')}</span>{confirmItem.name || '—'}</p>
            <p><span className="dialog-label">{t('dialog.status')}</span><StatusBadge status={confirmItem.status} /></p>
          </>
        )}
      </ConfirmDialog>
    </>
  )
}

const PAGE_SIZE = 10

// ── 実行履歴タブ ──────────────────────────────────────────
function HistoryTab({ navigate }) {
  const { t } = useTranslation()
  const { showError } = useMessage()
  const [jobs, setJobs]         = useState([])
  const [total, setTotal]       = useState(0)
  const [selected, setSelected] = useState(null)
  const [page, setPage]         = useState(1)
  const [pageSize, setPageSize] = useState(PAGE_SIZE)

  const load = useCallback((p, ps) => {
    const pg = p ?? page
    const sz = ps ?? pageSize
    QueueApi.listJobsPaged({ filter: {}, page: pg, pageSize: sz })
      .then(result => {
        const items = result?.jobs || []
        setJobs(items)
        setTotal(result?.total || 0)
        setSelected(prev => prev ? (items.find(j => j.id === prev.id) ?? prev) : null)
      })
      .catch(err => showError(String(err)))
  }, [page, pageSize])

  useEffect(() => { load() }, [load])

  useEffect(() => onAppEvent('queue:changed', () => load()), [load])

  const totalPages  = Math.max(1, Math.ceil(total / pageSize))
  const currentPage = Math.min(page, totalPages)
  const pageJobs    = jobs

  const handlePageChange = (p) => { setPage(p); setSelected(null) }

  return (
    <>
      {total === 0 ? (
        <p className="empty-msg">{t('queue.noHistory')}</p>
      ) : (
        <>
          <table className="queue-table">
            <thead>
              <tr>
                <th className="col-c">{t('table.status')}</th>
                <th>{t('breadcrumb.jobResult')}</th>
                <th className="col-c">{t('table.engine')}</th>
                <th className="col-c">{t('table.scene')}</th>
                <th className="col-c">{t('table.camera')}</th>
                <th className="col-c">{t('table.frames')}</th>
                <th className="col-r">{t('table.samples')}</th>
                <th className="col-c">{t('table.resolution')}</th>
                <th className="col-c">{t('table.startedAt')}</th>
                <th className="col-c">{t('table.completedAt')}</th>
                <th className="col-r">{t('table.duration')}</th>
                <th className="col-c"></th>
              </tr>
            </thead>
            <tbody>
              {pageJobs.map(j => {
                const accessible = j.has_file_access !== false
                return (
                <tr key={j.id} className={`${j.status === 'error' ? 'row-error' : ''}${accessible ? ' row-clickable' : ''}`} onClick={() => accessible && setSelected(j)}>
                  <td className="col-c">
                    <StatusBadge status={j.status || 'running'} />
                    {j.status === 'error' && j.error_msg && (
                      <div className="queue-history-error" title={j.error_msg}>
                        {j.error_msg.slice(0, 40)}{j.error_msg.length > 40 ? '…' : ''}
                      </div>
                    )}
                  </td>
                  <td>
                    {accessible ? (
                      <button className="link-btn" onClick={e => { e.stopPropagation(); navigate && navigate('job', {
                        job: j,
                        initialTab: 'render',
                        backPage: 'queue',
                        backParams: {},
                      })}}>
                        {j.name || '—'}
                      </button>
                    ) : (
                      <span style={{ opacity: 0.5 }}>{j.name || '—'}</span>
                    )}
                  </td>
                  <td className="col-c">{j.engine || '—'}</td>
                  <td className="col-c">{j.scene  || '—'}</td>
                  <td className="col-c">{j.camera || '—'}</td>
                  <td className="col-c frames-cell">{j.start_frame}–{j.end_frame}</td>
                  <td className="col-r num-cell">{j.samples > 0 ? j.samples : '—'}</td>
                  <td className="col-c num-cell">{(j.resolution_x > 0 && j.resolution_y > 0) ? `${j.resolution_x}×${j.resolution_y}` : '—'}</td>
                  <td className="col-c date-cell">{formatDateFull(j.started_at)}</td>
                  <td className="col-c date-cell">{formatDateFull(j.completed_at)}</td>
                  <td className="duration-cell">{formatDuration(j.started_at, j.completed_at, t)}</td>
                  <td className="col-c">{j.status && j.can_run && <RerunButton id={j.id} />}</td>
                </tr>
              )})}
            </tbody>
          </table>
          <Pagination page={currentPage} totalPages={totalPages} onChange={handlePageChange} pageSize={pageSize} onPageSizeChange={p => { setPageSize(p); setPage(1) }} total={total} />
        </>
      )}
      <JobDetailDialog job={selected} onClose={() => setSelected(null)} onDeleted={() => { setSelected(null); load() }}
        onStatusChanged={(id, status) => {
          setJobs(prev => prev.map(j => j.id === id ? { ...j, data_status: status } : j))
          setSelected(prev => prev && prev.id === id ? { ...prev, data_status: status } : prev)
        }} />
    </>
  )
}

// ── ページ本体 ────────────────────────────────────────────
function QueuePage({ navigate }) {
  const { t } = useTranslation()
  const [tab, setTab] = useState('active')
  const finished = useFinishedJobs()

  return (
    <div className="page">
      <div className="tab-nav">
        <button
          className={`tab-btn${tab === 'active' ? ' active' : ''}`}
          onClick={() => setTab('active')}
        >
          {t('tabs.queue')}
        </button>
        <button
          className={`tab-btn${tab === 'history' ? ' active' : ''}`}
          onClick={() => setTab('history')}
        >
          {t('tabs.history')}
        </button>
        <div className="tab-nav-actions">
          {tab === 'active' && finished.length > 0 && (
            <button className="btn btn-outline btn-sm" title={t('queue.clearFinishedTitle')} onClick={clearFinished}>
              {t('queue.clearFinished')}
            </button>
          )}
          {isWails() && (
            <button className="btn btn-outline btn-sm" onClick={() => QueueApi.openMiniMonitor()}>
              {t('menu.miniMonitor')}
            </button>
          )}
        </div>
      </div>

      <div className="tab-content">
        {tab === 'active'  && <ActiveTab  navigate={navigate} />}
        {tab === 'history' && <HistoryTab navigate={navigate} />}
      </div>
      <SystemStats />
    </div>
  )
}

export default QueuePage
