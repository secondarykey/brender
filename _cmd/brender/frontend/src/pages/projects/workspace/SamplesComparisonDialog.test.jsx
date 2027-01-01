import { describe, it, expect, vi, beforeEach } from 'vitest'
import { screen, fireEvent, waitFor } from '@testing-library/react'
import { renderWithI18n } from '../../../test/helpers'
import SamplesComparisonDialog from './SamplesComparisonDialog'
import { QueueApi } from '../../../lib/api'

// サンプル比較の投入: 既定のリストがエンジンで使える値になっていることを守る。

vi.mock('../../../lib/api', () => ({ QueueApi: { samplesComparisonEnqueue: vi.fn() } }))
vi.mock('../../../lib/toast', () => {
  const message = { showError: () => {} }
  return { useMessage: () => message }
})

function renderDialog(engine) {
  return renderWithI18n(
    <SamplesComparisonDialog
      open onClose={() => {}} projectID="p1" workspaceID="w1"
      engine={engine} initialFrame={5} onEnqueued={() => {}}
    />
  )
}

const run = () => fireEvent.click(screen.getByRole('button', { name: /common\.run/ }))
const sent = async () => {
  await waitFor(() => expect(QueueApi.samplesComparisonEnqueue).toHaveBeenCalled())
  return QueueApi.samplesComparisonEnqueue.mock.calls[0][0].sampleCounts
}

describe('SamplesComparisonDialog', () => {
  beforeEach(() => { QueueApi.samplesComparisonEnqueue.mockReset().mockResolvedValue({}) })

  it('Workbench の既定値は、Workbench で使える値だけにする', async () => {
    await renderDialog('BLENDER_WORKBENCH')
    run()
    expect(await sent()).toEqual([5, 8, 11, 16, 32])
  })

  it('ほかのエンジンの既定値は 2 から 512', async () => {
    await renderDialog('CYCLES')
    run()
    expect(await sent()).toEqual([2, 4, 8, 16, 32, 64, 128, 256, 512])
  })

  it('打ち替えた値はそのまま送る', async () => {
    await renderDialog('BLENDER_WORKBENCH')
    fireEvent.change(screen.getByDisplayValue('5,8,11,16,32'), { target: { value: '8, 16' } })
    run()
    expect(await sent()).toEqual([8, 16])
  })
})
