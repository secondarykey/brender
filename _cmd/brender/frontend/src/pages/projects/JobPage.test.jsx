import { describe, it, expect, vi, beforeEach } from 'vitest'
import { screen, act, fireEvent } from '@testing-library/react'
import { renderWithI18n } from '../../test/helpers'
import JobPage from './JobPage'
import { QueueApi } from '../../lib/api'

// 「レンダリング結果」で待てることを守るテスト:
//   終わるまではこのジョブの進捗だけを出し、終わったら画像に替わる。ほかのジョブが終わっても動かない。

vi.hoisted(() => {
  const store = new Map()
  globalThis.localStorage = {
    getItem: k => (store.has(k) ? store.get(k) : null),
    setItem: (k, v) => { store.set(k, String(v)) },
    removeItem: k => { store.delete(k) },
  }
})

vi.mock('../../lib/api/_client', () => ({ isWails: () => true }))
vi.mock('../../lib/api', () => ({
  QueueApi: {
    getJob: vi.fn(), listItems: vi.fn(), listJobImages: vi.fn(),
    listJobFiles:   vi.fn().mockResolvedValue([]),
    getImageBase64: vi.fn(({ path }) => Promise.resolve(`data:${path}`)),
  },
  ProjectApi:     { get: vi.fn().mockResolvedValue({}), getFile: vi.fn().mockResolvedValue({}) },
  WorkspaceApi:   { get: vi.fn().mockResolvedValue({}) },
  EnvironmentApi: { get: vi.fn().mockResolvedValue({}) },
  CodesApi:       {},
}))

const events = vi.hoisted(() => new Set())
vi.mock('../../lib/appEvents', () => ({
  onAppEvent: (name, fn) => {
    if (name !== 'queue:changed') return () => {}
    events.add(fn); return () => events.delete(fn)
  },
}))
vi.mock('../../lib/toast', () => {
  const message = { showError: () => {} }
  const toast   = { showToast: () => {} }
  return { useToast: () => toast, useMessage: () => message }
})

const JOB  = { id: 'j1', name: 'mine', project_id: 'p', workspace_id: 'w', project_file_id: 'f', status: '', data_status: 0 }
const DONE = { ...JOB, status: 'completed', data_status: 2 }
const item = (id, over) => ({ id, status: 'running', start_frame: 1, end_frame: 10, now_frame: 3, frame_active: true, log2: `log-${id}`, ...over })

const changed = () => act(async () => { events.forEach(fn => fn()) })

async function open(job) {
  QueueApi.getJob.mockImplementation(() => Promise.resolve({ ...job }))
  await renderWithI18n(<JobPage jobID="j1" initialTab="render" navigate={() => {}} />)
  await act(async () => {})
}

beforeEach(() => {
  vi.clearAllMocks()
  QueueApi.listJobImages.mockResolvedValue(['/out/frame_0001.png', '/out/frame_0002.png'])
})

describe('JobPage の「レンダリング結果」', () => {
  it('このジョブの進捗だけを出し、終わったら画像に替わる', async () => {
    QueueApi.listItems.mockResolvedValue([item('other'), item('j1')])
    await open(JOB)
    expect(screen.getByText('Running')).toBeInTheDocument()
    expect(screen.getByText('log-j1')).toBeInTheDocument()
    expect(screen.queryByText('log-other')).toBeNull()

    QueueApi.getJob.mockResolvedValue(DONE)
    QueueApi.listItems.mockResolvedValue([item('other')])
    await changed()
    expect(await screen.findByRole('img')).toHaveAttribute('alt', 'frame_0001.png')
    expect(screen.queryByText('log-j1')).toBeNull()
  })

  it('エラーで終わって画像が無ければ理由を出す', async () => {
    QueueApi.listItems.mockResolvedValue([item('j1')])
    await open(JOB)
    QueueApi.listJobImages.mockResolvedValue([])
    QueueApi.getJob.mockResolvedValue({ ...JOB, status: 'error', data_status: 6, error_msg: 'exit status 1' })
    QueueApi.listItems.mockResolvedValue([])
    await changed()
    expect(await screen.findByText('exit status 1')).toBeInTheDocument()
  })

  it('終わったあとは、ほかのジョブが終わっても見ている画像が先頭に戻らない', async () => {
    await open(DONE)
    await screen.findByRole('img')
    await act(async () => { fireEvent.change(screen.getByRole('slider'), { target: { value: '1' } }) })
    expect(screen.getByRole('img')).toHaveAttribute('alt', 'frame_0002.png')

    await changed()
    expect(screen.getByRole('img')).toHaveAttribute('alt', 'frame_0002.png')
    expect(QueueApi.listJobImages).toHaveBeenCalledTimes(1)
    expect(QueueApi.listItems).not.toHaveBeenCalled()
  })
})
