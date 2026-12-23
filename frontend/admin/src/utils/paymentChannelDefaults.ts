// 新建支付渠道时的配置默认值。
//
// 放在独立工具文件里，是为了让「新建 epay 渠道预填回调 / 返回路径」这条规则
// 可以被单测直接断言，而不必渲染整个渠道表单。

// epayDefaultNotifyURL：异步通知（回调）地址的默认路径。
// 与仓库里其它支付渠道（bepusdt / tokenpay / okpay）已有的默认值写法保持一致：
// 给出正确的路径形态，域名留占位，由运营按自己站点改。
export const epayDefaultNotifyURL = 'https://api.yourdomain.com/api/v1/payments/callback'

// epayDefaultReturnURL：同步跳转（支付结果页）地址的默认路径。
export const epayDefaultReturnURL = 'https://yourdomain.com/pay'
