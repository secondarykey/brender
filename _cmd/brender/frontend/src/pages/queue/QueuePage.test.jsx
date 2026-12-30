import { describe, it, expect, vi, beforeEach } from 'vitest'
import { screen, act, fireEvent, cleanup, within } from '@testing-library/react'
import { renderWithI18n } from '../../test/helpers'
import QueuePage from './QueuePage'
import { QueueApi } from '../../lib/api'
import { addFinished, clearFinished } from '../../lib/finishedJobs'

// キュー画面を見ている間に終わったジョブが、一覧から消えずに結果へ移れることを守るテスト

vi.hoisted(() => {
  const store = new Map()
  globalThis.localStorage = {
    getItem: k => (store.has(k) ? store.get(k) : null),
    setItem: (k, v) => { store.set(k, String(v)) },
    removeItem: k => { store.delete(k) },
  }
})

vi.mock('../../lib/api/_client', () => ({ isWails: () => false }))
vi.mock('../../lib/api', () => ({ QueueApi: { listItems: vi.fn(), getJob: vi.fn(), cancel: vi.fn(), rerun: vi.fn(), listJobsPaged: vi.fn() } }))
vi.mock('../../components/SystemStats', () => ({ default: () => null }))
vi.mock('../../components/JobDetailDialog', () => ({ default: () => null }))

const events = vi.hoisted(() => new Set())
vi.mock('../../lib/appEvents', () => ({
  onAppEvent: (_, fn) => { events.add(fn); return () => events.delete(fn) },
}))

const showError = vi.hoisted(() => vi.fn())
const showToast = vi.hoisted(() => vi.fn())
vi.mock('../../lib/toast', () => ({ useMessage: () => ({ showError }), useToast: () => ({ showToast }) }))

const item = (id, status = 'waiting') => ({ id, name: `job-${id}`, status, start_frame: 1, end_frame: 10, now_frame: 0 })
const done = (id, over) => ({ id, name: `job-${id}`, status: 'completed', data_status: 2,
  started_at: '2026-01-01T00:00:00Z', completed_at: '2026-01-01T00:02:05Z', ...over })

const changed = () => act(async () => { events.forEach(fn => fn()) })
const names   = () => screen.queryAllByRole('button', { name: /^job-/ }).map(b => b.textContent)
const row     = name => screen.getByRole('button', { name }).closest('tr')

async function open(list) {
  QueueApi.listItems.mockResolvedValue(list)
  const navigate = vi.fn()
  await renderWithI18n(<QueuePage navigate={navigate} />)
  await act(async () => {})
  return navigate
}

beforeEach(() => {
  vi.clearAllMocks()
  clearFinished()
  QueueApi.getJob.mockImplementation(({ id }) => Promise.resolve(done(id)))
})

describe('QueuePage で見ている間に終わったジョブ', () => {
  it('同じ位置に完了として残り、名前から結果へ移れる', async () => {
    const navigate = await open([item('1', 'running'), item('2')])
    QueueApi.listItems.mockResolvedValue([item('2', 'running')])
    await changed()

    expect(names()).toEqual(['job-1', 'job-2'])
    expect(within(row('job-1')).getByText('Completed')).toBeInTheDocument()
    expect(within(row('job-1')).getByText('2m5s')).toBeInTheDocument()
    expect(within(row('job-1')).getAllByRole('button').map(b => b.textContent)).toEqual(['job-1', 'queue.rerun']) // キャンセルは出さない

    fireEvent.click(screen.getByRole('button', { name: 'job-1' }))
    expect(navigate).toHaveBeenCalledWith('job', expect.objectContaining({
      job: expect.objectContaining({ id: '1' }), initialTab: 'render',
    }))
  })

  it('終わった瞬間に、同じジョブの行を2つ出さない', async () => {
    // 終わったものを足すのと一覧の更新は別々に描画される。足しただけの途中の状態を作る
    await open([item('1', 'running'), item('2')])
    await act(async () => addFinished([item('1', 'running')]))
    expect(names()).toEqual(['job-1', 'job-2'])
  })

  it('エラーで終わったものは理由を出す', async () => {
    await open([item('1', 'running')])
    QueueApi.getJob.mockResolvedValue(done('1', { status: 'error', error_msg: 'exit status 1' }))
    QueueApi.listItems.mockResolvedValue([])
    await changed()
    expect(within(row('job-1')).getByText('Error')).toBeInTheDocument()
    expect(within(row('job-1')).getByText('exit status 1')).toBeInTheDocument()
  })

  it('開き直しても残り、削除されていれば外れる', async () => {
    await open([item('1', 'running'), item('2')])
    QueueApi.listItems.mockResolvedValue([])
    await changed()
    cleanup()

    QueueApi.getJob.mockImplementation(({ id }) =>
      id === '1' ? Promise.reject(new Error('record not found')) : Promise.resolve(done(id)))
    await open([])
    expect(names()).toEqual(['job-2'])
  })

  it('「完了分を消す」で消える', async () => {
    await open([item('1', 'running'), item('2')])
    QueueApi.listItems.mockResolvedValue([item('2', 'running')])
    await changed()
    fireEvent.click(screen.getByRole('button', { name: 'queue.clearFinished' }))
    expect(names()).toEqual(['job-2'])
  })

  it('あとから届いた古い返事で、終わったジョブを戻さない', async () => {
    await open([item('1', 'running')])
    let late
    QueueApi.listItems.mockReturnValueOnce(new Promise(r => { late = r }))
    await changed()
    QueueApi.listItems.mockResolvedValue([])
    await changed()
    await act(async () => late([item('1', 'running')]))
    expect(names()).toEqual(['job-1'])
    expect(within(row('job-1')).getByText('Completed')).toBeInTheDocument()
  })
})

describe('終わったジョブの再実行', () => {
  const rerunIn = name => within(row(name)).queryByRole('button', { name: 'queue.rerun' })

  it('キューの終わった行から、確認なしで投入する', async () => {
    QueueApi.rerun.mockResolvedValue({ id: '9' })
    await open([item('1', 'running'), item('2')])
    expect(rerunIn('job-1')).toBeNull() // 終わるまでは出さない
    QueueApi.listItems.mockResolvedValue([item('2', 'running')])
    await changed()

    await act(async () => fireEvent.click(rerunIn('job-1')))
    expect(QueueApi.rerun).toHaveBeenCalledWith({ id: '1' })
    expect(showToast).toHaveBeenCalled()
  })

  it('実行できない人には出さない', async () => {
    await open([{ ...item('1', 'running'), can_cancel: false }])
    QueueApi.listItems.mockResolvedValue([])
    await changed()
    expect(rerunIn('job-1')).toBeNull()
  })

  it('実行履歴では、終わっていて実行できるジョブにだけ出し、失敗は知らせる', async () => {
    QueueApi.listJobsPaged.mockResolvedValue({ total: 3, jobs: [
      done('1', { can_run: true }), done('2', { can_run: false }), done('3', { can_run: true, status: '' }),
    ] })
    QueueApi.rerun.mockRejectedValue(new Error('already queued'))
    await open([])
    await act(async () => fireEvent.click(screen.getByRole('button', { name: 'tabs.history' })))
    expect(rerunIn('job-2')).toBeNull()
    expect(rerunIn('job-3')).toBeNull()

    await act(async () => fireEvent.click(rerunIn('job-1')))
    expect(QueueApi.rerun).toHaveBeenCalledWith({ id: '1' })
    expect(showError).toHaveBeenLastCalledWith('Error: already queued')
    expect(rerunIn('job-1')).toBeEnabled()
  })
})
