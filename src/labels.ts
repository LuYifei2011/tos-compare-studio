import { TosApiError } from 'tos-app-core'
import { tos } from './app.ts'
import type { Side, Status } from './compare.ts'

export const t = (zh: string, en: string) => tos.language.value === 'en-US' ? en : zh
export const sideName = (s: Side) => s === 'left' ? t('左侧', 'Left') : t('右侧', 'Right')

export function label(status: Status) {
  return {
    left: t('仅左侧', 'Left only'), right: t('仅右侧', 'Right only'),
    same: t('相同', 'Identical'), different: t('内容不同', 'Different'),
    unchecked: t('待校验', 'Unverified'), time: t('时间不同', 'Time differs'),
    failed: t('校验失败', 'Check failed'), conflict: t('类型冲突', 'Type conflict'),
  }[status]
}

export function describe(error: unknown): string {
  const api = error instanceof TosApiError ? error : null
  if (api?.kind === 'denied') return t('当前账户无法访问此应用。请检查 TOS 权限。', 'Check your TOS app permissions.')
  if (api?.kind === 'origin') return t('请从 TOS 桌面重新打开应用。', 'Reopen this app from the TOS desktop.')
  if (api?.kind === 'session') return t('登录已过期，请重新登录。', 'Please sign in again.')
  const code = api?.code ?? (error instanceof Error ? error.message : '')
  switch (code) {
    case 'SCAN_LIMIT': return t('两侧合计超过 10 万个条目，请选择更小的目录。', 'Over 100,000 entries. Compare smaller folders.')
    case 'FILE_TOO_MANY_ENTRIES': return t('单个目录超过 2 万项，请缩小范围。', 'A folder exceeds 20,000 entries. Choose smaller folders.')
    case 'FILE_NOT_FOUND': case 'FILE_DIRECTORY_NOT_FOUND':
      return t('找不到文件或目录，请检查路径后重试。', 'File or folder missing. Check the paths and try again.')
    case 'FILE_INVALID_PATH': case 'Invalid NAS path': case 'COPY_INVALID':
      return t('路径无效，请使用文件选择器重新选择。', 'Invalid path. Choose a path with the file picker.')
    case 'FILE_ACCESS_DENIED':
      return t('当前账户权限不足，请检查共享目录和文件权限。', 'Check your shared folder and file permissions.')
    case 'FILE_CHANGED': case 'COPY_CHANGED': case 'FILE_DIRECTORY_CHANGED':
      return t('文件或目录已变化，请重新比较。', 'A file or folder changed. Compare again.')
    case 'INSPECT_BUSY': return t('NAS 正在校验其他文件，请稍后重试。', 'The NAS is busy. Retry later.')
    case 'COPY_UNCONFIRMED': return t('未能确认复制结果，请在 TOS 检查目标后再试。', 'Copy result unknown. Check the destination before retrying.')
    case 'FILE_TIMEOUT': return t('读取超时，请稍后重试。', 'Read timed out. Try again later.')
    default: return t('请求未完成，请检查路径和连接后重试。', 'Request failed. Check paths and connection, then retry.') +
      (api?.code ? ' (' + api.code + ')' : '')
  }
}
