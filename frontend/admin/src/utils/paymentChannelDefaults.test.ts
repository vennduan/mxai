import { describe, expect, it } from 'vitest'
import { epayDefaultNotifyURL, epayDefaultReturnURL } from './paymentChannelDefaults'

// 新建 epay 渠道时表单必须预填回调 / 返回路径：
// 运营最常漏的就是这两个字段，后端只会回显「配置不完整」，
// 预填能直接把正确的路径形态摆出来，运营只需替换域名。
describe('epay 新建渠道默认值', () => {
  it('预填的回调地址指向支付回调路由', () => {
    expect(epayDefaultNotifyURL).toBe('https://api.yourdomain.com/api/v1/payments/callback')
    expect(epayDefaultNotifyURL).toContain('/api/v1/payments/callback')
  })

  it('预填的返回地址指向支付结果页', () => {
    expect(epayDefaultReturnURL).toBe('https://yourdomain.com/pay')
    expect(epayDefaultReturnURL.endsWith('/pay')).toBe(true)
  })
})
