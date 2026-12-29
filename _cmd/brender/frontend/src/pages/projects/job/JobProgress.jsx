import { useTranslation } from 'react-i18next'
import QueueProgress from '../../../components/QueueProgress'
import { elapsed, formatETA } from '../../../lib/queueProgress'
import { formatDate } from '../../../lib/dateFormat'

// 終わっていないジョブの進捗。「レンダリング結果」タブで、画像が出るまでその場所に出す。
export default function JobProgress({ item }) {
  const { t } = useTranslation()
  const times = [
    [t('table.startExpected'),    formatDate(item.started_at),  item.expected_at && formatDate(item.expected_at)],
    [t('table.elapsedRemaining'), elapsed(item.started_at, t),  formatETA(item.expected_at, t)],
  ]
  return (
    <div className="job-progress">
      <span className={`status-badge status-${item.status}`}>{t(`status.${item.status}`)}</span>
      <div className="job-progress-bar"><QueueProgress q={item} /></div>
      <div className="job-progress-times">
        {times.map(([label, now, expected]) => (
          <div key={label}>
            <div className="job-progress-label">{label}</div>
            <div>{now} / {expected || '—'}</div>
          </div>
        ))}
      </div>
    </div>
  )
}
