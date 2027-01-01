import { describe, it, expect } from 'vitest'
import { selectedScene, effectiveEngine } from './workspaceForm'

const TOOL = { Scenes: [{ Name: 'A', Active: true, Engine: 'CYCLES' }, { Name: 'B', Engine: 'BLENDER_WORKBENCH' }] }

describe('effectiveEngine', () => {
  it('固定したファイルの指定 → ワークスペース → ファイル → シーンの値の順に決まる', () => {
    const scene = selectedScene({ scene: 'B' }, {}, TOOL)
    expect(effectiveEngine({ engine: '' }, {}, scene)).toBe('BLENDER_WORKBENCH')
    expect(effectiveEngine({ engine: '' }, { engine: 'F' }, scene)).toBe('F')
    expect(effectiveEngine({ engine: 'W' }, { engine: 'F' }, scene)).toBe('W')
    expect(effectiveEngine({ engine: 'W' }, { engine: 'F', engineFixed: true }, scene)).toBe('F')
  })

  it('シーンの指定が無ければ、開いているシーンの値を使う', () => {
    expect(effectiveEngine({ engine: '' }, {}, selectedScene({ scene: '' }, {}, TOOL))).toBe('CYCLES')
    expect(effectiveEngine({ engine: '' }, {}, selectedScene({ scene: '' }, {}, null))).toBe('')
  })
})
