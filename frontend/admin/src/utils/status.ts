export type TranslateFn = (...args: any[]) => string

export const orderStatusLabel = (t: TranslateFn, status?: string) => {
  if (!status) return '-'
  const map: Record<string, string> = {
    pending_payment: t('order.status.pending_payment'),
    paid: t('order.status.paid'),
    fulfilling: t('order.status.fulfilling'),
    partially_delivered: t('order.status.partially_delivered'),
    partially_refunded: t('order.status.partially_refunded'),
    delivered: t('order.status.delivered'),
    completed: t('order.status.completed'),
    canceled: t('order.status.canceled'),
    refunded: t('order.status.refunded'),
  }
  return map[status] || status
}

export const orderStatusClass = (status?: string) => {
  switch (status) {
    case 'paid':
    case 'delivered':
    case 'completed':
      return 'text-success border-success/40 bg-success/10'
    case 'pending_payment':
    case 'partially_delivered':
    case 'partially_refunded':
      return 'text-warning border-warning/40 bg-warning/10'
    case 'refunded':
      return 'text-info border-info/40 bg-info/10'
    default:
      return 'text-muted-foreground border-border bg-muted/40'
  }
}

export const paymentStatusLabel = (t: TranslateFn, status?: string) => {
  if (!status) return '-'
  const map: Record<string, string> = {
    initiated: t('payment.status.initiated'),
    pending: t('payment.status.pending'),
    success: t('payment.status.success'),
    failed: t('payment.status.failed'),
    expired: t('payment.status.expired'),
  }
  return map[status] || status
}

// 支付异常码未配置翻译时原样显示，方便排查新增的异常码
export const paymentExceptionLabel = (t: TranslateFn, code?: string) => {
  if (!code) return '-'
  const key = `admin.payments.exceptions.${code}`
  const translated = t(key)
  return translated === key ? code : translated
}

export const paymentStatusClass = (status?: string) => {
  switch (status) {
    case 'success':
      return 'text-success border-success/40 bg-success/10'
    case 'pending':
      return 'text-warning border-warning/40 bg-warning/10'
    case 'failed':
      return 'text-destructive border-destructive/40 bg-destructive/10'
    default:
      return 'text-muted-foreground border-border bg-muted/40'
  }
}

export const rechargeStatusLabel = (t: TranslateFn, status?: string) => {
  if (status === 'partially_refunded' || status === 'refunded') {
    return t(`admin.walletRecharges.status.${status}`)
  }
  return paymentStatusLabel(t, status)
}

export const rechargeStatusClass = (status?: string) => {
  if (status === 'partially_refunded') return 'text-warning border-warning/40 bg-warning/10'
  if (status === 'refunded') return 'text-info border-info/40 bg-info/10'
  return paymentStatusClass(status)
}

export const userStatusLabel = (t: TranslateFn, status?: string) => {
  if (!status) return '-'
  const map: Record<string, string> = {
    active: t('admin.users.status.active'),
    disabled: t('admin.users.status.disabled'),
  }
  return map[status] || status
}

export const userStatusClass = (status?: string) => {
  if (status === 'active') return 'text-success border-success/40 bg-success/10'
  if (status === 'disabled') return 'text-destructive border-destructive/40 bg-destructive/10'
  return 'text-muted-foreground border-border bg-muted/40'
}
