// キュー画面を見ている間に終わったジョブの置き場所。
// キューのレコードは終わると消えるので、一覧の行を残すためにここで覚えておく。
// 結果を見てキュー画面に戻っても残るよう、画面の state ではなくモジュールに持つ（アプリを閉じれば消える）。
import { useSyncExternalStore } from 'react'
import { QueueApi } from './api'

// [{ item, job }]  item: 消える直前の QueueItem / job: 終わったあとの Job（取れるまでは null）
let entries = []
const listeners = new Set()

function update(next) {
  entries = next
  listeners.forEach(fn => fn())
}

const remove = id => update(entries.filter(e => e.item.id !== id))

// ジョブを取り直す。取れないもの（削除された・見る権限が無い）は一覧から外す
function fetchJob(id) {
  return QueueApi.getJob({ id })
    .then(job => {
      if (job) update(entries.map(e => (e.item.id === id ? { ...e, job } : e)))
      else remove(id)
    })
    .catch(() => remove(id))
}

/** キューから消えたものを足す（items は消える直前の QueueItem） */
export function addFinished(items) {
  const added = items.filter(q => !entries.some(e => e.item.id === q.id))
  if (added.length === 0) return
  update([...entries, ...added.map(item => ({ item, job: null }))])
  added.forEach(q => fetchJob(q.id))
}

/** 覚えているジョブをすべて取り直す（別の画面で削除・改名されていることがある） */
export const refreshFinished = () => Promise.all(entries.map(e => fetchJob(e.item.id)))

export const clearFinished = () => update([])

const subscribe = fn => { listeners.add(fn); return () => listeners.delete(fn) }

export const useFinishedJobs = () => useSyncExternalStore(subscribe, () => entries)
