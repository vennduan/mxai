<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  adminAPI,
  type AdminAuthzAdmin,
  type AdminAuthzPolicy,
  type AdminAuthzRole,
  type AdminPermissionCatalogItem,
} from '@/api/admin'
import { useAdminAuthStore } from '@/stores/auth'
import IdCell from '@/components/IdCell.vue'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { notifyError, notifySuccess } from '@/utils/notify'
import { confirmAction } from '@/utils/confirm'

const { t } = useI18n()

const formatText = (template: string, payload: Record<string, string | number>) => {
  return template.replace(/\{(\w+)\}/g, (_, key: string) => String(payload[key] ?? ''))
}

const formatDateTime = (value?: string) => {
  if (!value) {
    return t('admin.authz.unknown')
  }
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) {
    return value
  }
  return date.toLocaleString()
}

const loadingRoles = ref(false)
const loadingPolicies = ref(false)
const loadingCatalog = ref(false)
const loadingAdmins = ref(false)
const savingAdminRoles = ref(false)
const savingAdminForm = ref(false)

const roles = ref<string[]>([])
const selectedRole = ref('')
const newRole = ref('')
const policies = ref<AdminAuthzPolicy[]>([])

const catalogKeyword = ref('')
const permissionCatalog = ref<AdminPermissionCatalogItem[]>([])
const collapsedModules = ref<string[]>([])

const admins = ref<AdminAuthzAdmin[]>([])
const authStore = useAdminAuthStore()
const selectedAdminId = ref<number>(0)
const selectedAdminRoles = ref<string[]>([])
const adminKeyword = ref('')

const adminFormMode = ref<'create' | 'edit'>('create')
const adminForm = reactive({
  id: 0,
  username: '',
  password: '',
  isSuper: false,
})

const policyForm = reactive({
  object: '/admin/',
  action: 'GET',
})

const actionOptions = ['GET', 'POST', 'PUT', 'PATCH', 'DELETE', '*']
const immutableRoles = ref<Set<string>>(new Set())
const stripRolePrefix = (role: string) => role.replace(/^role:/, '')
const isRoleImmutable = (role: string) => immutableRoles.value.has(role)

const normalizedRoleOptions = computed(() => roles.value.map((item) => item.trim()).filter((item) => !!item))
const selectedRoleImmutable = computed(() => isRoleImmutable(selectedRole.value))
const selectedAdmin = computed(() => admins.value.find((item) => item.id === selectedAdminId.value) || null)
const adminFormTitle = computed(() => (adminFormMode.value === 'create' ? t('admin.authz.adminFormTitleCreate') : t('admin.authz.adminFormTitleEdit')))
const adminSubmitLabel = computed(() => (adminFormMode.value === 'create' ? t('admin.authz.adminSubmitCreate') : t('admin.authz.adminSubmitUpdate')))

const filteredAdmins = computed(() => {
  const keyword = adminKeyword.value.trim().toLowerCase()
  if (!keyword) {
    return admins.value
  }
  return admins.value.filter((item) => {
    const haystack = `${item.id} ${item.username}`.toLowerCase()
    return haystack.includes(keyword)
  })
})

const filteredCatalog = computed(() => {
  const keyword = catalogKeyword.value.trim().toLowerCase()
  if (!keyword) {
    return permissionCatalog.value
  }
  return permissionCatalog.value.filter((item) => {
    const haystack = `${item.module} ${item.method} ${item.object} ${item.permission}`.toLowerCase()
    return haystack.includes(keyword)
  })
})

const groupedCatalog = computed(() => {
  const groupMap = new Map<string, AdminPermissionCatalogItem[]>()
  filteredCatalog.value.forEach((item) => {
    const key = (item.module || 'other').trim() || 'other'
    const list = groupMap.get(key) || []
    list.push(item)
    groupMap.set(key, list)
  })
  return Array.from(groupMap.entries())
    .sort((a, b) => a[0].localeCompare(b[0]))
    .map(([module, items]) => ({ module, items }))
})

const isModuleCollapsed = (module: string) => collapsedModules.value.includes(module)

const toggleModule = (module: string) => {
  if (isModuleCollapsed(module)) {
    collapsedModules.value = collapsedModules.value.filter((item) => item !== module)
    return
  }
  collapsedModules.value = [...collapsedModules.value, module]
}

const expandAllModules = () => {
  collapsedModules.value = []
}

const collapseAllModules = () => {
  collapsedModules.value = groupedCatalog.value.map((item) => item.module)
}

const resetAdminForm = () => {
  adminFormMode.value = 'create'
  adminForm.id = 0
  adminForm.username = ''
  adminForm.password = ''
  adminForm.isSuper = false
}

const openAdminEditForm = (admin: AdminAuthzAdmin) => {
  adminFormMode.value = 'edit'
  adminForm.id = admin.id
  adminForm.username = admin.username
  adminForm.password = ''
  adminForm.isSuper = Boolean(admin.is_super)
}

const pickAdminForRoles = (admin: AdminAuthzAdmin) => {
  selectedAdminId.value = admin.id
}

const fetchRoles = async () => {
  loadingRoles.value = true
  try {
    const res = await adminAPI.listAuthzRoles()
    const items: AdminAuthzRole[] = Array.isArray(res.data.data) ? res.data.data : []
    roles.value = items.map((item) => item.role.trim()).filter((item) => !!item)
    immutableRoles.value = new Set(
      items
        .filter((item) => item.immutable)
        .map((item) => item.role.trim())
        .filter((item) => !!item),
    )
    if (selectedRole.value && !roles.value.includes(selectedRole.value)) {
      selectedRole.value = ''
      policies.value = []
    }
    if (!selectedRole.value && roles.value.length) {
      selectedRole.value = roles.value[0] ?? ''
    }
  } catch (err: any) {
    notifyError(err?.message || t('admin.authz.fetchRolesFailed'))
  } finally {
    loadingRoles.value = false
  }
}

const fetchRolePolicies = async () => {
  if (!selectedRole.value) {
    policies.value = []
    return
  }
  loadingPolicies.value = true
  try {
    const res = await adminAPI.getAuthzRolePolicies(selectedRole.value)
    policies.value = Array.isArray(res.data.data) ? res.data.data : []
  } catch (err: any) {
    policies.value = []
    notifyError(err?.message || t('admin.authz.fetchPoliciesFailed'))
  } finally {
    loadingPolicies.value = false
  }
}

const fetchPermissionCatalog = async () => {
  loadingCatalog.value = true
  try {
    const res = await adminAPI.listAuthzPermissionCatalog()
    permissionCatalog.value = Array.isArray(res.data.data) ? res.data.data : []
  } catch (err: any) {
    permissionCatalog.value = []
    notifyError(err?.message || t('admin.authz.fetchCatalogFailed'))
  } finally {
    loadingCatalog.value = false
  }
}

const fetchAdmins = async () => {
  loadingAdmins.value = true
  try {
    const res = await adminAPI.listAuthzAdmins()
    admins.value = Array.isArray(res.data.data) ? res.data.data : []

    if (selectedAdminId.value && !admins.value.some((item) => item.id === selectedAdminId.value)) {
      selectedAdminId.value = 0
    }
    if (!selectedAdminId.value && admins.value.length) {
      selectedAdminId.value = admins.value[0]?.id ?? 0
    }

    if (adminFormMode.value === 'edit' && adminForm.id && !admins.value.some((item) => item.id === adminForm.id)) {
      resetAdminForm()
    }
  } catch (err: any) {
    notifyError(err?.message || t('admin.authz.fetchAdminsFailed'))
  } finally {
    loadingAdmins.value = false
  }
}

const fetchSelectedAdminRoles = async () => {
  if (!selectedAdminId.value) {
    selectedAdminRoles.value = []
    return
  }
  try {
    const res = await adminAPI.getAuthzAdminRoles(selectedAdminId.value)
    selectedAdminRoles.value = Array.isArray(res.data.data) ? res.data.data : []
  } catch (err: any) {
    selectedAdminRoles.value = []
    notifyError(err?.message || t('admin.authz.fetchAdminRolesFailed'))
  }
}

const isRoleChecked = (role: string) => selectedAdminRoles.value.includes(role)

const toggleAdminRole = (role: string, v: boolean | 'indeterminate') => {
  const next = new Set(selectedAdminRoles.value)
  if (v === true) {
    next.add(role)
  } else {
    next.delete(role)
  }
  selectedAdminRoles.value = Array.from(next)
}

const hasCoveredPolicy = (item: AdminPermissionCatalogItem) => {
  return policies.value.some((policy) => {
    if (policy.object !== item.object) {
      return false
    }
    if (item.method === '*') {
      return policy.action === '*'
    }
    return policy.action === item.method || policy.action === '*'
  })
}

const handleCreateRole = async () => {
  const role = newRole.value.trim()
  if (!role) {
    notifyError(t('admin.authz.roleRequired'))
    return
  }
  try {
    await adminAPI.createAuthzRole({ role })
    newRole.value = ''
    await fetchRoles()
    selectedRole.value = `role:${role}`
    await fetchRolePolicies()
    notifySuccess(t('admin.authz.roleCreated'))
  } catch (err: any) {
    notifyError(err?.message || t('admin.authz.createRoleFailed'))
  }
}

const handleDeleteRole = async (role: string) => {
  if (isRoleImmutable(role)) {
    notifyError(t('admin.authz.immutableRoleHint'))
    return
  }
  const confirmed = await confirmAction({
    description: formatText(t('admin.authz.confirmDeleteRole'), { role: stripRolePrefix(role) }),
    confirmText: t('admin.authz.delete'),
    variant: 'destructive',
  })
  if (!confirmed) {
    return
  }
  try {
    await adminAPI.deleteAuthzRole(role)
    if (selectedRole.value === role) {
      selectedRole.value = ''
    }
    await fetchRoles()
    await fetchRolePolicies()
    await fetchSelectedAdminRoles()
    notifySuccess(t('admin.authz.roleDeleted'))
  } catch (err: any) {
    notifyError(err?.message || t('admin.authz.deleteRoleFailed'))
  }
}

const handleGrantPolicy = async () => {
  if (!selectedRole.value) {
    notifyError(t('admin.authz.selectRoleFirst'))
    return
  }
  if (selectedRoleImmutable.value) {
    notifyError(t('admin.authz.immutableRoleHint'))
    return
  }
  const object = policyForm.object.trim()
  if (!object) {
    notifyError(t('admin.authz.objectRequired'))
    return
  }
  try {
    await adminAPI.grantAuthzPolicy({
      role: selectedRole.value,
      object,
      action: policyForm.action,
    })
    await fetchRolePolicies()
    notifySuccess(t('admin.authz.policyGranted'))
  } catch (err: any) {
    notifyError(err?.message || t('admin.authz.grantPolicyFailed'))
  }
}

const handleGrantCatalogPolicy = async (item: AdminPermissionCatalogItem) => {
  if (!selectedRole.value) {
    notifyError(t('admin.authz.selectRoleFirst'))
    return
  }
  if (selectedRoleImmutable.value) {
    notifyError(t('admin.authz.immutableRoleHint'))
    return
  }
  if (hasCoveredPolicy(item)) {
    return
  }
  try {
    await adminAPI.grantAuthzPolicy({
      role: selectedRole.value,
      object: item.object,
      action: item.method,
    })
    policyForm.object = item.object
    policyForm.action = item.method
    await fetchRolePolicies()
    notifySuccess(t('admin.authz.policyGranted'))
  } catch (err: any) {
    notifyError(err?.message || t('admin.authz.grantPolicyFailed'))
  }
}

const handleRevokePolicy = async (item: AdminAuthzPolicy) => {
  if (selectedRoleImmutable.value) {
    notifyError(t('admin.authz.immutableRoleHint'))
    return
  }
  const confirmed = await confirmAction({
    description: formatText(t('admin.authz.confirmRevokePolicy'), { object: item.object, action: item.action }),
    confirmText: t('admin.authz.delete'),
    variant: 'destructive',
  })
  if (!confirmed) {
    return
  }
  try {
    await adminAPI.revokeAuthzPolicy({
      role: selectedRole.value,
      object: item.object,
      action: item.action,
    })
    await fetchRolePolicies()
    notifySuccess(t('admin.authz.policyRevoked'))
  } catch (err: any) {
    notifyError(err?.message || t('admin.authz.revokePolicyFailed'))
  }
}

const handleSubmitAdminForm = async () => {
  const username = adminForm.username.trim()
  if (!username) {
    notifyError(t('admin.authz.adminUsernameRequired'))
    return
  }

  if (adminFormMode.value === 'create') {
    const password = adminForm.password.trim()
    if (!password) {
      notifyError(t('admin.authz.adminPasswordRequired'))
      return
    }

    savingAdminForm.value = true
    try {
      const res = await adminAPI.createAuthzAdmin({
        username,
        password,
        is_super: adminForm.isSuper,
      })
      const createdAdminID = Number(res.data?.data?.id || 0)
      await fetchAdmins()
      if (createdAdminID > 0) {
        selectedAdminId.value = createdAdminID
      }
      await fetchSelectedAdminRoles()
      resetAdminForm()
      notifySuccess(t('admin.authz.adminCreated'))
    } catch (err: any) {
      notifyError(err?.message || t('admin.authz.createAdminFailed'))
    } finally {
      savingAdminForm.value = false
    }
    return
  }

  if (!adminForm.id) {
    notifyError(t('admin.authz.selectAdminFirst'))
    return
  }

  savingAdminForm.value = true
  try {
    const payload: { username?: string; password?: string; is_super?: boolean } = {
      username,
      is_super: adminForm.isSuper,
    }
    const password = adminForm.password.trim()
    if (password) {
      payload.password = password
    }

    await adminAPI.updateAuthzAdmin(adminForm.id, payload)
    await fetchAdmins()
    if (selectedAdminId.value === adminForm.id) {
      await fetchSelectedAdminRoles()
    }
    resetAdminForm()
    notifySuccess(t('admin.authz.adminUpdated'))
  } catch (err: any) {
    notifyError(err?.message || t('admin.authz.updateAdminFailed'))
  } finally {
    savingAdminForm.value = false
  }
}

const handleDeleteAdmin = async (admin: AdminAuthzAdmin) => {
  const confirmed = await confirmAction({
    description: formatText(t('admin.authz.confirmDeleteAdmin'), { username: admin.username }),
    confirmText: t('admin.authz.delete'),
    variant: 'destructive',
  })
  if (!confirmed) {
    return
  }

  try {
    await adminAPI.deleteAuthzAdmin(admin.id)
    if (selectedAdminId.value === admin.id) {
      selectedAdminId.value = 0
      selectedAdminRoles.value = []
    }
    if (adminFormMode.value === 'edit' && adminForm.id === admin.id) {
      resetAdminForm()
    }
    await fetchAdmins()
    if (selectedAdminId.value) {
      await fetchSelectedAdminRoles()
    }
    notifySuccess(t('admin.authz.adminDeleted'))
  } catch (err: any) {
    notifyError(err?.message || t('admin.authz.deleteAdminFailed'))
  }
}

const resetAdmin2FA = async (admin: AdminAuthzAdmin) => {
  const confirmed = await confirmAction({
    description: formatText(t('admin.authz.adminTotpResetConfirm'), { name: admin.username }),
    variant: 'destructive',
  })
  if (!confirmed) return
  try {
    await adminAPI.resetAdmin2FA(admin.id)
    notifySuccess(t('admin.authz.adminTotpResetSuccess'))
    await fetchAdmins()
  } catch (err: any) {
    if (!err?.__notified) {
      notifyError(t('admin.authz.adminTotpResetFailed'))
    }
  }
}

const handleSaveAdminRoles = async () => {
  if (!selectedAdminId.value) {
    notifyError(t('admin.authz.selectAdminFirst'))
    return
  }
  savingAdminRoles.value = true
  try {
    await adminAPI.setAuthzAdminRoles(selectedAdminId.value, { roles: selectedAdminRoles.value })
    await fetchSelectedAdminRoles()
    await fetchAdmins()
    notifySuccess(t('admin.authz.adminRolesSaved'))
  } catch (err: any) {
    notifyError(err?.message || t('admin.authz.saveAdminRolesFailed'))
  } finally {
    savingAdminRoles.value = false
  }
}

watch(selectedRole, () => {
  fetchRolePolicies()
})

watch(selectedAdminId, () => {
  fetchSelectedAdminRoles()
})

watch(catalogKeyword, () => {
  expandAllModules()
})

onMounted(async () => {
  await Promise.all([fetchRoles(), fetchAdmins(), fetchPermissionCatalog()])
  await Promise.all([fetchRolePolicies(), fetchSelectedAdminRoles()])
})
</script>

<template>
  <div class="space-y-6">
    <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
      <div class="min-w-0">
        <p class="mx-label">{{ t('admin.navItems.authz') }}</p>
        <h1 class="mt-1.5 text-2xl font-bold tracking-tight">{{ t('admin.authz.title') }}</h1>
        <p class="text-sm text-muted-foreground mt-1">{{ t('admin.authz.subtitle') }}</p>
      </div>
    </div>

    <section class="mx-panel p-5 space-y-4">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 class="text-base font-medium">{{ t('admin.authz.adminManageTitle') }}</h2>
          <p class="text-xs text-muted-foreground mt-1">{{ t('admin.authz.adminManageHint') }}</p>
        </div>
        <span class="text-xs text-muted-foreground">{{ admins.length }}</span>
      </div>

      <div class="grid grid-cols-1 xl:grid-cols-[1fr_360px] gap-4">
        <div class="min-w-0 space-y-3">
          <Input v-model="adminKeyword" :placeholder="t('admin.authz.adminSearchPlaceholder')" class="h-9" />
          <div class="rounded-md border border-border overflow-x-auto">
            <Table class="min-w-[900px]">
              <TableHeader class="border-b border-border bg-muted/20">
                <TableRow>
                  <TableHead class="px-4 py-3">{{ t('admin.authz.adminTableId') }}</TableHead>
                  <TableHead class="min-w-[140px] px-4 py-3">{{ t('admin.authz.adminTableUsername') }}</TableHead>
                  <TableHead class="min-w-[160px] px-4 py-3">{{ t('admin.authz.adminTableRoles') }}</TableHead>
                  <TableHead class="min-w-[90px] px-4 py-3">{{ t('admin.authz.adminTableSuper') }}</TableHead>
                  <TableHead class="min-w-[90px] px-4 py-3">{{ t('admin.authz.adminTableTotp') }}</TableHead>
                  <TableHead class="min-w-[140px] px-4 py-3">{{ t('admin.authz.adminTableCreatedAt') }}</TableHead>
                  <TableHead class="min-w-[140px] px-4 py-3">{{ t('admin.authz.adminTableLastLoginAt') }}</TableHead>
                  <TableHead class="min-w-[160px] px-4 py-3 text-right">{{ t('admin.authz.tableOperation') }}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody class="divide-y divide-border">
                <TableRow v-if="loadingAdmins">
                  <TableCell colspan="7" class="px-4 py-6 text-center text-muted-foreground">{{ t('admin.authz.loading') }}</TableCell>
                </TableRow>
                <TableRow v-else-if="filteredAdmins.length === 0">
                  <TableCell colspan="7" class="px-4 py-6 text-center text-muted-foreground">{{ t('admin.authz.adminListEmpty') }}</TableCell>
                </TableRow>
                <TableRow
                  v-for="item in filteredAdmins"
                  :key="item.id"
                  class="hover:bg-muted/30"
                  :class="selectedAdminId === item.id ? 'bg-primary/5' : ''"
                >
                  <TableCell class="px-4 py-3">
                    <IdCell :value="item.id" />
                  </TableCell>
                  <TableCell class="min-w-[140px] px-4 py-3 font-medium break-words">{{ item.username }}</TableCell>
                  <TableCell class="min-w-[160px] px-4 py-3 text-xs text-muted-foreground break-words">
                    <span v-if="item.roles && item.roles.length">{{ item.roles.map((role) => stripRolePrefix(role)).join(', ') }}</span>
                    <span v-else>{{ t('admin.authz.adminRolesEmpty') }}</span>
                  </TableCell>
                  <TableCell class="min-w-[90px] px-4 py-3 text-xs">
                    <span :class="item.is_super ? 'text-success' : 'text-muted-foreground'">{{ item.is_super ? t('admin.authz.yes') : t('admin.authz.no') }}</span>
                  </TableCell>
                  <TableCell class="min-w-[90px] px-4 py-3 text-xs">
                    <span :class="item.totp_enabled ? 'text-success' : 'text-muted-foreground'">{{ item.totp_enabled ? t('admin.authz.adminTotpEnabled') : t('admin.authz.adminTotpDisabled') }}</span>
                  </TableCell>
                  <TableCell class="min-w-[140px] px-4 py-3 text-xs text-muted-foreground">{{ formatDateTime(item.created_at) }}</TableCell>
                  <TableCell class="min-w-[140px] px-4 py-3 text-xs text-muted-foreground">{{ formatDateTime(item.last_login_at) }}</TableCell>
                  <TableCell class="min-w-[160px] px-4 py-3">
                    <div class="flex flex-wrap items-center justify-end gap-2">
                      <Button size="sm" variant="outline" @click="pickAdminForRoles(item)">
                        {{ selectedAdminId === item.id ? t('admin.authz.adminRoleTargetSelected') : t('admin.authz.adminSelectRoleTarget') }}
                      </Button>
                      <Button size="sm" variant="outline" @click="openAdminEditForm(item)">
                        {{ t('admin.authz.edit') }}
                      </Button>
                      <Button
                        v-if="authStore.isSuper && item.totp_enabled"
                        size="sm"
                        variant="outline"
                        @click="resetAdmin2FA(item)"
                      >
                        {{ t('admin.authz.adminTotpReset') }}
                      </Button>
                      <Button size="sm" variant="outline" class="text-destructive" @click="handleDeleteAdmin(item)">
                        {{ t('admin.authz.delete') }}
                      </Button>
                    </div>
                  </TableCell>
                </TableRow>
              </TableBody>
            </Table>
          </div>
        </div>

        <div class="rounded-md border border-border p-4 space-y-3">
          <div class="flex items-center justify-between gap-2">
            <h3 class="text-sm font-medium">{{ adminFormTitle }}</h3>
            <Button size="sm" variant="ghost" @click="resetAdminForm">{{ t('admin.authz.adminFormReset') }}</Button>
          </div>
          <div class="space-y-2">
            <label class="text-xs text-muted-foreground">{{ t('admin.authz.adminUsername') }}</label>
            <Input v-model="adminForm.username" :placeholder="t('admin.authz.adminUsernamePlaceholder')" />
          </div>
          <div class="space-y-2">
            <label class="text-xs text-muted-foreground">{{ t('admin.authz.adminPassword') }}</label>
            <Input
              v-model="adminForm.password"
              type="password"
              :placeholder="adminFormMode === 'create' ? t('admin.authz.adminPasswordPlaceholderCreate') : t('admin.authz.adminPasswordPlaceholderEdit')"
            />
          </div>
          <Label class="flex items-center gap-2 rounded-md border border-border px-3 py-2 text-sm cursor-pointer">
            <Switch v-model="adminForm.isSuper" />
            <span>{{ t('admin.authz.adminIsSuper') }}</span>
          </Label>
          <Button class="w-full" :disabled="savingAdminForm" @click="handleSubmitAdminForm">
            {{ savingAdminForm ? t('admin.authz.loading') : adminSubmitLabel }}
          </Button>
        </div>
      </div>
    </section>

    <div class="grid grid-cols-1 xl:grid-cols-3 gap-6">
      <section class="mx-panel p-5 space-y-4">
        <div class="flex items-center justify-between">
          <h2 class="text-base font-medium">{{ t('admin.authz.rolesTitle') }}</h2>
          <span class="text-xs text-muted-foreground">{{ roles.length }}</span>
        </div>
        <div class="flex gap-2">
          <Input v-model="newRole" :placeholder="t('admin.authz.rolePlaceholder')" />
          <Button @click="handleCreateRole">{{ t('admin.authz.create') }}</Button>
        </div>
        <div class="space-y-2 max-h-[420px] overflow-auto pr-1">
          <div v-if="loadingRoles" class="text-sm text-muted-foreground">{{ t('admin.authz.loading') }}</div>
          <div v-else-if="roles.length === 0" class="text-sm text-muted-foreground">{{ t('admin.authz.rolesEmpty') }}</div>
          <button
            v-for="role in roles"
            :key="role"
            type="button"
            class="w-full rounded-md border px-3 py-2 text-left text-sm transition-colors"
            :class="selectedRole === role ? 'border-primary bg-primary/5 text-foreground' : 'border-border hover:bg-muted/40 text-muted-foreground'"
            @click="selectedRole = role"
          >
            <div class="flex items-center justify-between gap-2">
              <span class="font-medium">{{ stripRolePrefix(role) }}</span>
              <Button
                size="sm"
                variant="ghost"
                class="h-7 px-2 text-destructive"
                :disabled="isRoleImmutable(role)"
                @click.stop="handleDeleteRole(role)"
              >
                {{ t('admin.authz.delete') }}
              </Button>
            </div>
          </button>
        </div>
      </section>

      <section class="min-w-0 mx-panel p-5 space-y-4 xl:col-span-2">
        <div class="flex items-center justify-between">
          <h2 class="text-base font-medium">{{ t('admin.authz.policiesTitle') }}</h2>
          <span class="text-xs text-muted-foreground" v-if="selectedRole">{{ stripRolePrefix(selectedRole) }}</span>
        </div>

        <div v-if="!selectedRole" class="text-sm text-muted-foreground">{{ t('admin.authz.selectRoleHint') }}</div>

        <template v-else>
          <div v-if="selectedRoleImmutable" class="rounded-md border border-border bg-muted/40 px-3 py-2 text-sm text-muted-foreground">
            {{ t('admin.authz.immutableRoleHint') }}
          </div>
          <div class="grid grid-cols-1 md:grid-cols-[1fr_140px_auto] gap-2">
            <Input v-model="policyForm.object" :placeholder="t('admin.authz.objectPlaceholder')" :disabled="selectedRoleImmutable" />
            <Select v-model="policyForm.action" :disabled="selectedRoleImmutable">
              <SelectTrigger class="h-10">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem v-for="action in actionOptions" :key="action" :value="action">{{ action }}</SelectItem>
              </SelectContent>
            </Select>
            <Button :disabled="selectedRoleImmutable" @click="handleGrantPolicy">{{ t('admin.authz.addPolicy') }}</Button>
          </div>

          <div class="rounded-md border border-border p-3 space-y-3">
            <div class="flex items-center justify-between gap-2">
              <div>
                <div class="text-sm font-medium">{{ t('admin.authz.catalogTitle') }}</div>
                <div class="text-xs text-muted-foreground">{{ t('admin.authz.catalogHint') }}</div>
              </div>
              <div class="text-xs text-muted-foreground">{{ filteredCatalog.length }}/{{ permissionCatalog.length }}</div>
            </div>
            <div class="grid grid-cols-1 md:grid-cols-[1fr_auto_auto] gap-2">
              <Input v-model="catalogKeyword" :placeholder="t('admin.authz.catalogSearch')" class="h-9" />
              <Button size="sm" variant="outline" @click="expandAllModules">{{ t('admin.authz.catalogExpandAll') }}</Button>
              <Button size="sm" variant="outline" @click="collapseAllModules">{{ t('admin.authz.catalogCollapseAll') }}</Button>
            </div>
            <div class="max-h-56 overflow-auto space-y-2 pr-1">
              <div v-if="loadingCatalog" class="text-xs text-muted-foreground">{{ t('admin.authz.loading') }}</div>
              <div v-else-if="groupedCatalog.length === 0" class="text-xs text-muted-foreground">{{ t('admin.authz.catalogEmpty') }}</div>
              <div v-for="group in groupedCatalog" :key="group.module" class="space-y-2">
                <button
                  type="button"
                  class="w-full flex items-center justify-between rounded-md border border-border bg-muted/30 px-3 py-2 text-left"
                  @click="toggleModule(group.module)"
                >
                  <span class="text-xs font-semibold uppercase tracking-wide">{{ group.module }}</span>
                  <span class="text-xs text-muted-foreground">{{ group.items.length }} · {{ isModuleCollapsed(group.module) ? '+' : '-' }}</span>
                </button>
                <div v-if="!isModuleCollapsed(group.module)" class="space-y-2 pl-1">
                  <div
                    v-for="item in group.items"
                    :key="item.permission"
                    class="flex items-center justify-between rounded-md border border-border px-3 py-2"
                  >
                    <div class="min-w-0">
                      <div class="text-[11px] text-muted-foreground uppercase tracking-wide">{{ item.module }}</div>
                      <div class="break-all text-xs font-mono">{{ item.method }} {{ item.object }}</div>
                    </div>
                    <Button
                      size="sm"
                      :variant="hasCoveredPolicy(item) ? 'outline' : 'default'"
                      :disabled="selectedRoleImmutable || hasCoveredPolicy(item)"
                      @click="handleGrantCatalogPolicy(item)"
                    >
                      {{ hasCoveredPolicy(item) ? t('admin.authz.catalogAdded') : t('admin.authz.catalogAdd') }}
                    </Button>
                  </div>
                </div>
              </div>
            </div>
          </div>

          <div class="rounded-md border border-border overflow-x-auto">
            <Table class="min-w-[720px]">
              <TableHeader class="border-b border-border bg-muted/20">
                <TableRow>
                  <TableHead class="min-w-[320px] px-4 py-3">{{ t('admin.authz.tableObject') }}</TableHead>
                  <TableHead class="min-w-[140px] px-4 py-3">{{ t('admin.authz.tableAction') }}</TableHead>
                  <TableHead class="min-w-[140px] px-4 py-3 text-right">{{ t('admin.authz.tableOperation') }}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody class="divide-y divide-border">
                <TableRow v-if="loadingPolicies">
                  <TableCell colspan="3" class="px-4 py-6 text-center text-muted-foreground">{{ t('admin.authz.loading') }}</TableCell>
                </TableRow>
                <TableRow v-else-if="policies.length === 0">
                  <TableCell colspan="3" class="px-4 py-6 text-center text-muted-foreground">{{ t('admin.authz.policiesEmpty') }}</TableCell>
                </TableRow>
                <TableRow v-for="item in policies" :key="`${item.object}:${item.action}`" class="hover:bg-muted/30">
                  <TableCell class="min-w-[320px] px-4 py-3 font-mono text-xs text-muted-foreground break-all">{{ item.object }}</TableCell>
                  <TableCell class="min-w-[140px] px-4 py-3 font-medium break-words">{{ item.action }}</TableCell>
                  <TableCell class="min-w-[140px] px-4 py-3 text-right">
                    <Button size="sm" variant="outline" :disabled="selectedRoleImmutable" @click="handleRevokePolicy(item)">
                      {{ t('admin.authz.delete') }}
                    </Button>
                  </TableCell>
                </TableRow>
              </TableBody>
            </Table>
          </div>
        </template>
      </section>
    </div>

    <section class="mx-panel p-5 space-y-4">
      <div class="flex items-center justify-between">
        <h2 class="text-base font-medium">{{ t('admin.authz.adminRolesTitle') }}</h2>
      </div>

      <div class="grid grid-cols-1 lg:grid-cols-[320px_1fr] gap-4">
        <div class="space-y-2">
          <label class="text-sm text-muted-foreground">{{ t('admin.authz.adminLabel') }}</label>
          <Select :model-value="String(selectedAdminId)" @update:model-value="selectedAdminId = Number($event)">
            <SelectTrigger class="h-10 w-full">
              <SelectValue :placeholder="t('admin.authz.selectAdmin')" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="0">{{ t('admin.authz.selectAdmin') }}</SelectItem>
              <SelectItem v-for="admin in admins" :key="admin.id" :value="String(admin.id)">
                {{ admin.username }}{{ admin.is_super ? ' (super)' : '' }}
              </SelectItem>
            </SelectContent>
          </Select>
          <div v-if="loadingAdmins" class="text-xs text-muted-foreground">{{ t('admin.authz.loading') }}</div>
          <div v-else-if="selectedAdmin" class="rounded-md border border-border px-3 py-2 text-xs text-muted-foreground space-y-1">
            <div class="flex items-center justify-between">
              <span>{{ t('admin.authz.adminId') }}</span>
              <IdCell :value="selectedAdmin.id" />
            </div>
            <div class="flex items-center justify-between">
              <span>{{ t('admin.authz.superAdmin') }}</span>
              <span>{{ selectedAdmin.is_super ? t('admin.authz.yes') : t('admin.authz.no') }}</span>
            </div>
          </div>
        </div>

        <div class="min-w-0 space-y-3">
          <div class="text-sm text-muted-foreground">{{ t('admin.authz.rolesLabel') }}</div>
          <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-2">
            <Label
              v-for="role in normalizedRoleOptions"
              :key="`admin-role-${role}`"
              class="flex items-center gap-2 rounded-md border border-border px-3 py-2 text-sm cursor-pointer"
            >
              <Checkbox
                :model-value="isRoleChecked(role)"
                @update:model-value="(v) => toggleAdminRole(role, v)"
              />
              <span>{{ stripRolePrefix(role) }}</span>
            </Label>
          </div>
          <div class="flex items-center justify-end">
            <Button :disabled="savingAdminRoles" @click="handleSaveAdminRoles">
              {{ savingAdminRoles ? t('admin.authz.loading') : t('admin.authz.saveRoles') }}
            </Button>
          </div>
        </div>
      </div>
    </section>
  </div>
</template>
