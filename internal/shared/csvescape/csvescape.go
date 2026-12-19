// Package csvescape 提供 CSV 公式注入防护：在导出自由文本列前给以 = + - @ 制表符
// 回车开头的值加前导单引号，避免运营把 CSV 拖进 Excel/Numbers/LibreOffice 时该单元格
// 被当成公式执行（CSV injection / formula injection）。
//
// 设计要点（调用点必须按单元格显式选择 Text 还是 Raw，让“这一列故意不转义”在代码里
// 可读；本包只提供 Cell 粒度的 string→string 函数，绝不提供 Row/Record 粒度 API，否则
// 将来加列必然把同批写入的凭据列一起转义）：
//   - Text(value)：给可能含公式起始符的文本加前导 '，用于运营/用户可填、可编辑、或来自
//     外部系统的自由文本列（当前接线：礼品卡 name，支付的 display_channel_type / provider_type / channel_type）。
//   - Raw(value)：原样返回，仅用于“值本身绝不能被改动”的列——凭据值（卡密 secret、礼品卡
//     code）、对账标识（支付 provider_ref）、纯数值/枚举/时间戳（金额、ID、status、币种）。
//
// 为什么凭据/数值列必须 Raw 而不是 Text：
//   - 礼品卡兑换码（Code）是用户拿去核销的真凭据。给它加前导 ' 会让运营复制出来的是
//     'XXXX 这样的坏值，等于把安全修复变成出货事故——这类值不可能来自可编辑文本框，
//     没有公式风险，所以必须原样导出。
//   - 金额/ID/时间戳是 FormatUint/RFC3339/decimal.String 产出，首字符恒为数字或字母，
//     永不会命中转义集；保留 Raw 既表达“这是数值/凭据列、有意不转义”，也避免无谓改动。
//
// 注意：本包只防“以 = + - @ 开头”的公式，不负责加引号——含逗号/引号/换行的字段由
// Go encoding/csv 自身按 RFC4180 转义。两层叠加后 Excel 看到形如 '="1,2" 的文本，
// 仍是安全可读的。
//
// 已知缺口（刻意取舍，勿在本包“顺手修复”）：凭据/标识列（卡密 secret、礼品卡 code、
// 支付 provider_ref）必须 Raw ⇒ CSV 公式注入的防线对这些列天然无效。这是为保证凭据与
// 对账标识字节不变的有意取舍，不是遗漏：被改坏的标识比被表格软件显示成公式更难排查。
// 事实陈述：卡密导入侧当前没有起始符/字符集校验（cardsecret/application/import.go 的
// normalizeSecrets、parseCSVSecrets 只做 TrimSpace/BOM），以 = 开头的 secret 能进库并
// 经 Raw 原样导出；导入侧已裁定不改，勿在导出端“补漏”给凭据加前缀或加拒绝式校验。
//
// 残余风险的兜底链（按导出各有不同，勿写成待办）：
//   - cardsecret：默认导出即 TXT（TXT 无注入面）；CSV 里 secret 保持字节原样，被表格
//     软件当公式的风险靠 TXT 通道规避。
//   - giftcard：TXT 分支只写 code、无注入面；CSV 里 code 原样、自由文本 Name 已转义。
//   - payment：没有 TXT 通道，不存在规避路径，只能在 payment 导出文件头把已知残余
//     风险明面化（provider_ref 若以公式符开头，表格软件打开该 CSV 时该单元格被当公式）。
//
// 复用性（务必读）：本包是所有 CSV 导出的唯一转义入口。PR #74（feat/order-export）的
// 订单导出自带一份私有 escapeCSVCell；该 PR 合并进 main 后，应在跟进的小 PR 里删掉那份
// 自用副本，把订单导出的自由文本列改调本包的 Text、凭据/数值列改调 Raw，避免两套实现漂移。
// 在此之前本包不碰 order 模块（零文件交集是硬约束）。
package csvescape

import "strings"

// formulaPrefixChars 是会被电子表格当成公式起始的 ASCII 字符集合（按字节比较）：
// = + - @ 以及制表符/回车。制表符与回车虽非可打印符号，但部分电子表格会以它们触发
// 公式或拆分单元格，故一并纳入。
const formulaPrefixChars = "=+-@\t\r"

// Text 给自由文本列做公式注入防护：若 value 的首字节命中转义集，返回前导单引号后的
// 值，否则原样返回。空串不转义（空单元格不是公式，加 ' 反而多出一个可见字符）。
// 该函数是幂等的：已带前导 ' 的值其首字节为 ' 不在转义集内，再次调用不会重复加。
func Text(value string) string {
	if NeedsEscape(value) {
		return "'" + value
	}
	return value
}

// Raw 原样返回 value，用于“绝不能被改动”的凭据值/纯数值列。它是个显式记号：调用点
// 一眼可辨“这一列有意不转义”，区别于漏加 Text。函数体只做字符串归一，不改内容。
func Raw(value string) string {
	return value
}

// NeedsEscape 报告 value 是否会被电子表格误判为公式（首字节落在转义集内）。导出为空串
// 时返回 false。供调用点与测试断言使用。
func NeedsEscape(value string) bool {
	if value == "" {
		return false
	}
	return strings.IndexByte(formulaPrefixChars, value[0]) >= 0
}
