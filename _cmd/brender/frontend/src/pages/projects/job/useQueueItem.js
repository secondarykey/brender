import { useState, useEffect, useRef } from 'react'
import { QueueApi } from '../../../lib/api'
import { onAppEvent } from '../../../lib/appEvents'

// 待ち・実行中のジョブの、進捗付きのキュー（QueueItem）。ほかのジョブのものは返さない。
//   active … 終わっていないジョブか。false の間は何も取りにいかない
//   onGone … キューから消えた（＝終わった）とき
export function useQueueItem(id, active, onGone) {
  const [item, setItem] = useState(null)
  const onGoneRef = useRef(onGone)
  useEffect(() => { onGoneRef.current = onGone })

  useEffect(() => {
    setItem(null)
    if (!active) return
    let alive = true
    const load = () => {
      QueueApi.listItems()
        .then(list => {
          if (!alive) return
          const found = (list || []).find(q => q.id === id)
          if (found) setItem(found)
          else onGoneRef.current()
        })
        .catch(() => {})
    }
    load()
    const timer = setInterval(load, 2000)
    const off   = onAppEvent('queue:changed', load)
    return () => { alive = false; clearInterval(timer); off() }
  }, [id, active])

  return item
}
