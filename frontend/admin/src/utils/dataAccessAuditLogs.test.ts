import { describe, expect, it } from 'vitest'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'

// 敏感数据访问审计页是只读查询口：页面只能显示访问事实（谁、取了哪类/哪个编号的数据、
// 多少行、何时），不得渲染任何被取走的内容本身（payload / 明文）。后端 audit 表本就
// 没有内容列，这里钉住前端也不去声明/渲染此类字段，避免日后有人"顺手加个内容列"。
//
// 同文件还校验路由 / 菜单 / API 三处权限字面量一致，都必须指向 GET:/admin/data-access-logs，
// 与 internal/authz/bootstrap.go 的 system_admin 种子逐字对应（route path 与 seed 不一致
// 会在后端 rbac_coverage_test 构建期失败；这里钉前端侧的一致）。
const here = dirname(fileURLToPath(import.meta.url))

const view = readFileSync(
  join(here, '..', 'views', 'admin', 'DataAccessAuditLogs.vue'),
  'utf8',
)
const template = view.match(/<template>([\s\S]*)<\/template>/)?.[1] ?? ''
const api = readFileSync(join(here, '..', 'api', 'admin.ts'), 'utf8')
const router = readFileSync(join(here, '..', 'router', 'index.ts'), 'utf8')
const layout = readFileSync(join(here, '..', 'layouts', 'AdminLayout.vue'), 'utf8')

describe('admin data access audit logs page', () => {
  it('api endpoint matches the backend route literally', () => {
    expect(api).toMatch(/listDataAccessLogs:\s*\(params\?:[^)]*\)\s*=>\s*api\.get\(["']\/admin\/data-access-logs["']/)
  })

  it('router and nav guard the page with GET:/admin/data-access-logs', () => {
    expect(router).toMatch(/path:\s*'data-access-audit-logs'[\s\S]*?permission:\s*'GET:\/admin\/data-access-logs'/)
    expect(layout).toMatch(/to:\s*'\/data-access-audit-logs'[\s\S]*?permission:\s*'GET:\/admin\/data-access-logs'/)
  })

  it('declares only audit metadata fields, no content/payload/detail columns', () => {
    const iface = api.match(/export interface AdminDataAccessLog \{([\s\S]*?)\}/)?.[1] ?? ''
    expect(iface).toMatch(/\bid:/)
    expect(iface).toMatch(/\bresource_type:/)
    expect(iface).toMatch(/\bresource_no:/)
    expect(iface).toMatch(/\boperator_username:/)
    expect(iface).toMatch(/\brecord_count:/)
    expect(iface).toMatch(/\bcreated_at:/)
    expect(iface).not.toMatch(/\bpayload\b/i)
    expect(iface).not.toMatch(/\bdetail\b/i)
    expect(iface).not.toMatch(/\bsecret\b/i)
  })

  it('template never renders content via v-html or payload/detail fields', () => {
    expect(template).not.toMatch(/v-html/)
    expect(template).not.toMatch(/\bpayload\b/i)
    expect(template).not.toMatch(/\bdetail\b/i)
  })
})
