# 行为规格（docs/spec）

> 每个可验收的行为写成「**判据 = 命令 + 期望输出 + 失败判据**」，不写「应该 / 建议」。
> 判据必须能被一条命令复现并机器判定；PR 正文逐条引用节号（如「满足 §S-D9」）并贴实测输出。
> 改行为 = 改本目录对应节 + 让判据仍可通过（或按新判据红 → 修代码）。

索引（节号稳定，文件各自随对应 PR 落地）：

| 节号 | 主题 | 判据命令所在 |
| --- | --- | --- |
| [§S-D9](./s-d9-forgot-backlogin.md) | 找回密码页「返回登录」入口唯一 | `frontend/user/tests/forgotBackLoginDuplicate.test.ts` |
| [§S-SRCSET](./s-srcset-no-table.md) | 商品图 srcset 只消费显式档位表，无表不推导 | `frontend/user/tests/imageVariants.test.ts` |
| [§S-MANUALFORM](./s-manual-form-guide.md) | 后台人工交付表单有引导（说明 / 一键示例 / 人话校验） | `frontend/admin/tests/manualFormGuide.test.ts` |
| [§S-LEGAL](./s-legal-entries.md) | 前台法律页 / 公告入口无死链、无空入口 | `frontend/user/tests/legalEntries.test.ts` |
