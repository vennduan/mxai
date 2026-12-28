# 行为规格（docs/spec）

> 每个可验收的行为写成「**判据 = 命令 + 期望输出 + 失败判据**」，不写「应该 / 建议」。
> 判据必须能被一条命令复现并机器判定；PR 正文逐条引用节号（如「满足 §S-D9」）并贴实测输出。
> 改行为 = 改本目录对应节 + 让判据仍可通过（或按新判据红 → 修代码）。

索引（节号稳定；每节自带「判据 = 命令 + 期望输出 + 失败判据」）：

| 节号 | 主题 | 判据命令 |
| --- | --- | --- |
| [§S-D9](./s-d9-forgot-backlogin.md) | 找回密码页「返回登录」入口唯一 | `frontend/user/tests/forgotBackLoginDuplicate.test.ts` |
| [§S-SRCSET](./s-srcset-no-table.md) | 商品图 srcset 只消费显式档位表，无表不推导 | `frontend/user/tests/imageVariants.test.ts` + `go test ./internal/shared/imagevariant/ -run TestFrontendRequestsOnlyCatalogWidths` |
| [§S-MANUALFORM](./s-manual-form-guide.md) | 后台人工交付表单有引导（说明 / 一键示例 / 人话校验） | `frontend/admin/src/utils/manualFormSchema.test.ts` + `manualFormGuideWiring.test.ts` |
| [§S-LEGAL](./s-legal-entries.md) | 法律页 / 公告 / 博客入口层无死链、无空入口（入口清单 + 核对表） | `frontend/user/tests/legalEntryLinks.test.ts` |

## 明确不做（全局）
- 不改后端契约 / 数据模型 / 接口，不新增依赖，不跑迁移。
- 不在 spec 里写生产实例的当前读数（现网档位是否存在、响应码等）——只写可观察行为与代码层默认。
