// 轮询只读取任务进度；切换身份时中止页面请求，服务端仍按账户开关完成或停止采集。
export const followMoraleJob = async (initial, { getJob, onProgress, signal, isCurrent, interval = 1500 }) => {
  let job = initial
  while (!signal.aborted && isCurrent()) {
    onProgress(job)
    if (!['queued', 'running'].includes(job.result?.status)) return job.result
    await new Promise(resolve => {
      const finish = () => {
        clearTimeout(timer)
        signal.removeEventListener('abort', finish)
        resolve()
      }
      const timer = setTimeout(finish, interval)
      signal.addEventListener('abort', finish, { once: true })
    })
    if (signal.aborted || !isCurrent()) return null
    job = await getJob(job.id, signal)
  }
  return null
}
