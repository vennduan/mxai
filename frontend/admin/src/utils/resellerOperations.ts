export const resellerOperationsFinancePermission = 'GET:/admin/resellers/operations/finance'

export const hasFinancePermission = (hasPermission: (permission: string) => boolean) =>
  hasPermission(resellerOperationsFinancePermission)

export const buildResellerOperationsAlertClass = (level?: string) => {
  if (level === 'warning') return 'text-warning border-warning/40 bg-warning/10'
  if (level === 'danger') return 'text-destructive border-destructive/40 bg-destructive/10'
  if (level === 'info') return 'text-info border-info/40 bg-info/10'
  return 'text-muted-foreground border-border bg-muted/40'
}

export const normalizeCurrencyRows = <T extends { currency?: string }>(rows?: T[] | null) =>
  Array.isArray(rows)
    ? rows.map((row) => ({ ...row, currency: String(row.currency || '').trim().toUpperCase() }))
    : []

const padDatePart = (value: number) => String(value).padStart(2, '0')

const formatPeriodBoundary = (raw?: string) => {
  if (!raw) return '-'

  const rfc3339Parts = raw.match(/^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})(?::(\d{2}))?/)
  if (rfc3339Parts) {
    const [, year, month, day, hour, minute, second = '00'] = rfc3339Parts
    return `${year}-${month}-${day} ${hour}:${minute}:${second}`
  }

  const date = new Date(raw)
  if (Number.isNaN(date.getTime())) return raw

  return [
    `${date.getFullYear()}-${padDatePart(date.getMonth() + 1)}-${padDatePart(date.getDate())}`,
    `${padDatePart(date.getHours())}:${padDatePart(date.getMinutes())}:${padDatePart(date.getSeconds())}`,
  ].join(' ')
}

export const formatResellerOperationsPeriod = (from?: string, to?: string) =>
  `${formatPeriodBoundary(from)} - ${formatPeriodBoundary(to)}`
