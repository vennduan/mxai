<template>
  <div class="mx-auto w-full max-w-[1180px] px-6 pb-10 pt-[22px]">
    <!-- 账户头部 -->
    <header class="mx-panel mx-corner mb-[22px] flex flex-wrap items-center justify-between gap-[18px] rounded-md border border-border bg-card px-7 py-[26px]">
      <div class="flex min-w-0 items-center gap-4">
        <div class="mx-stat-value grid h-[62px] w-[62px] flex-none place-items-center rounded-sm border border-primary/30 bg-primary/10 text-[26px] font-extrabold text-primary">{{ displayInitial }}</div>
        <div class="min-w-0">
          <p class="mx-label">{{ t('personalCenter.title') }}</p>
          <h1 class="my-1.5 text-[26px] font-extrabold tracking-[-0.02em]">{{ userProfileStore.displayName }}</h1>
          <p class="font-mono text-[12.5px] text-muted-foreground">{{ userProfileStore.profile?.email || t('personalCenter.subtitle') }}</p>
        </div>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <Badge :variant="emailVerifiedVariant === 'success' ? 'success' : 'warning'" size="sm">{{ emailVerifiedLabel }}</Badge>
        <Badge v-if="userProfileStore.currentLevel" variant="warning" size="sm">
          <img v-if="isImagePath(userProfileStore.currentLevel?.icon)" :src="getImageUrl(userProfileStore.currentLevel!.icon)" class="h-3.5 w-3.5 object-contain" alt="" />
          <span v-else-if="userProfileStore.currentLevel?.icon">{{ userProfileStore.currentLevel.icon }}</span>
          <Crown v-else class="h-3.5 w-3.5" />
          {{ levelName(userProfileStore.currentLevel) }}
        </Badge>
      </div>
    </header>

    <div class="grid grid-cols-1 items-start gap-[22px] lg:grid-cols-[248px_1fr]">
      <!-- 侧栏 -->
      <aside class="min-w-0 sticky top-[90px] max-[900px]:static">
        <nav class="mx-panel flex flex-col gap-0.5 rounded-md border border-border bg-card p-2.5 max-[900px]:flex-row max-[900px]:overflow-x-auto">
          <button
            v-for="item in visibleSectionItems"
            :key="item.key"
            type="button"
            class="relative block w-full rounded-sm px-3.5 py-[11px] text-left font-mono text-[13px] transition-colors max-[900px]:w-auto max-[900px]:shrink-0 max-[900px]:whitespace-nowrap"
            :class="currentSection === item.key ? 'bg-primary/10 text-primary before:absolute before:inset-y-0 before:left-0 before:w-[2px] before:bg-primary' : 'text-muted-foreground hover:bg-secondary hover:text-foreground'"
            @click="switchSection(item.key)"
          >
            <span class="flex items-center gap-[11px]">
              <component :is="item.icon" class="h-[18px] w-[18px] flex-none" />
              <span>{{ t(item.label) }}</span>
            </span>
          </button>
        </nav>
      </aside>

      <!-- 内容 -->
      <section class="grid grid-cols-1 min-w-0 gap-[18px]">
        <div v-if="globalAlert" class="rounded-sm border px-3.5 py-3 font-mono text-[12px] font-semibold" :class="globalAlert.level === 'error' ? 'border-danger/40 bg-danger/10 text-danger' : (globalAlert.level === 'success' ? 'border-info/40 bg-info/10 text-info' : 'border-warning/40 bg-warning/10 text-warning')">
          {{ globalAlert.message }}
        </div>

        <!-- 概览 -->
        <template v-if="currentSection === 'overview'">
          <div class="grid gap-3.5 grid-cols-2 lg:grid-cols-4">
            <div class="mx-panel flex items-center gap-3 rounded-md border border-border bg-card p-4">
              <div class="grid h-[42px] w-[42px] flex-none place-items-center rounded-sm border border-primary/30 bg-primary/10 text-primary"><ShoppingBag class="h-5 w-5" /></div>
              <div>
                <div class="text-xs text-muted-foreground">{{ t('personalCenter.tabs.orders') }}</div>
                <div class="mx-stat-value mt-[3px] text-lg font-extrabold">{{ userProfileStore.loadingOrders ? '—' : userProfileStore.ordersTotal }}</div>
              </div>
            </div>
            <div class="mx-panel flex items-center gap-3 rounded-md border border-border bg-card p-4">
              <div class="grid h-[42px] w-[42px] flex-none place-items-center rounded-sm border border-border bg-secondary text-muted-foreground"><Crown class="h-5 w-5" /></div>
              <div>
                <div class="text-xs text-muted-foreground">{{ t('personalCenter.memberLevel.currentLevel') }}</div>
                <div class="mt-[3px] flex items-center gap-1.5 text-[15px] font-extrabold">
                  <img v-if="isImagePath(userProfileStore.currentLevel?.icon)" :src="getImageUrl(userProfileStore.currentLevel!.icon)" class="h-3.5 w-3.5 object-contain" alt="" />
                  <span>{{ levelName(userProfileStore.currentLevel) }}</span>
                </div>
              </div>
            </div>
            <div class="mx-panel flex items-center gap-3 rounded-md border border-border bg-card p-4">
              <div class="grid h-[42px] w-[42px] flex-none place-items-center rounded-sm border border-warning/30 bg-warning/10 text-warning"><Percent class="h-5 w-5" /></div>
              <div>
                <div class="text-xs text-muted-foreground">{{ t('personalCenter.memberLevel.discountRate') }}</div>
                <div class="mx-stat-value mt-[3px] text-lg font-extrabold">{{ discountText }}</div>
              </div>
            </div>
            <div class="mx-panel flex items-center gap-3 rounded-md border border-border bg-card p-4">
              <div class="grid h-[42px] w-[42px] flex-none place-items-center rounded-sm border border-info/30 bg-info/10 text-info"><ShieldCheck class="h-5 w-5" /></div>
              <div>
                <div class="text-xs text-muted-foreground">{{ t('personalCenter.overview.accountLabel') }}</div>
                <div class="mt-[3px]"><Badge :variant="emailVerifiedVariant === 'success' ? 'success' : 'warning'" size="sm">{{ emailVerifiedLabel }}</Badge></div>
              </div>
            </div>
          </div>

          <!-- 会员等级卡 -->
          <div v-if="userProfileStore.memberLevels.length > 0" class="mx-panel rounded-md border border-border bg-card p-[22px]">
            <div class="flex flex-wrap items-center justify-between gap-3.5">
              <div class="flex items-center gap-3.5">
                <div class="grid h-[46px] w-[46px] flex-none place-items-center rounded-sm border border-primary/30 bg-primary/10 text-[22px]">
                  <img v-if="isImagePath(userProfileStore.currentLevel?.icon)" :src="getImageUrl(userProfileStore.currentLevel!.icon)" class="h-7 w-7 object-contain" alt="" />
                  <span v-else>{{ userProfileStore.currentLevel?.icon || '👤' }}</span>
                </div>
                <div>
                  <p class="mx-label-dim">{{ t('personalCenter.memberLevel.currentLevel') }}</p>
                  <p class="mt-0.5 text-lg font-bold">{{ levelName(userProfileStore.currentLevel) }}</p>
                </div>
              </div>
              <div class="flex flex-wrap items-center gap-2">
                <Badge variant="accent" size="sm">
                  {{ t('personalCenter.memberLevel.discountRate') }}
                  {{ userProfileStore.currentLevel && userProfileStore.currentLevel.discount_rate < 100
                    ? t('personalCenter.memberLevel.discountOff', { n: userProfileStore.currentLevel.discount_rate / 10 })
                    : t('personalCenter.memberLevel.noDiscount') }}
                </Badge>
                <Badge v-if="!userProfileStore.nextLevel && userProfileStore.currentLevel" variant="info" size="sm">{{ t('personalCenter.memberLevel.highestLevel') }}</Badge>
              </div>
            </div>

            <div v-if="userProfileStore.nextLevel" class="mt-[18px] rounded-md border border-primary/30 bg-primary/10 p-4">
              <div class="flex items-center gap-3">
                <div class="grid h-[38px] w-[38px] flex-none place-items-center rounded-sm border border-border bg-secondary text-lg opacity-80">
                  <img v-if="isImagePath(userProfileStore.nextLevel.icon)" :src="getImageUrl(userProfileStore.nextLevel.icon)" class="h-3.5 w-3.5 object-contain" alt="" />
                  <span v-else>{{ userProfileStore.nextLevel.icon || '⭐' }}</span>
                </div>
                <div>
                  <p class="mx-label-dim">{{ t('personalCenter.memberLevel.nextLevel') }}</p>
                  <div class="flex items-center gap-2">
                    <span class="text-sm font-bold text-muted-foreground">{{ levelName(userProfileStore.nextLevel) }}</span>
                    <span v-if="userProfileStore.nextLevel.discount_rate < 100" class="font-mono text-[11.5px] font-semibold text-primary">{{ t('personalCenter.memberLevel.discountOff', { n: userProfileStore.nextLevel.discount_rate / 10 }) }}</span>
                  </div>
                </div>
              </div>

              <div v-if="userProfileStore.upgradeProgress" class="mt-3.5 grid gap-3">
                <div v-if="userProfileStore.upgradeProgress.rechargePercent !== null">
                  <div class="mb-1.5 flex justify-between text-xs">
                    <span class="text-muted-foreground">{{ t('personalCenter.memberLevel.rechargeProgress') }}</span>
                    <span class="font-mono text-muted-foreground tabular-nums">{{ userProfileStore.upgradeProgress.recharged.toFixed(2) }} / {{ userProfileStore.upgradeProgress.rechargeThreshold.toFixed(2) }}</span>
                  </div>
                  <div class="h-1.5 overflow-hidden rounded-sm bg-secondary"><div class="h-full rounded-sm bg-primary transition-[width] duration-700" :style="{ width: userProfileStore.upgradeProgress.rechargePercent + '%' }"></div></div>
                </div>
                <div v-if="userProfileStore.upgradeProgress.spendPercent !== null">
                  <div class="mb-1.5 flex justify-between text-xs">
                    <span class="text-muted-foreground">{{ t('personalCenter.memberLevel.spendProgress') }}</span>
                    <span class="font-mono text-muted-foreground tabular-nums">{{ userProfileStore.upgradeProgress.spent.toFixed(2) }} / {{ userProfileStore.upgradeProgress.spendThreshold.toFixed(2) }}</span>
                  </div>
                  <div class="h-1.5 overflow-hidden rounded-sm bg-secondary"><div class="h-full rounded-sm bg-primary transition-[width] duration-700" :style="{ width: userProfileStore.upgradeProgress.spendPercent + '%' }"></div></div>
                </div>
              </div>
            </div>
          </div>

          <!-- 我的专属价：独立于会员等级，没有专属价时不渲染 -->
          <div v-if="exclusivePriceItems.length > 0" class="mx-panel rounded-md border border-border bg-card p-[22px]">
            <div class="mb-1 flex items-center gap-2">
              <BadgePercent class="h-5 w-5 text-warning" />
              <h3 class="text-[19px] font-bold">{{ t('personalCenter.exclusivePrice.title') }}</h3>
              <span v-if="hasMoreExclusivePrices" class="text-[12.5px] text-muted-foreground">{{ t('personalCenter.exclusivePrice.total', { n: exclusivePriceItems.length }) }}</span>
            </div>
            <p class="mb-4 text-[12.5px] text-muted-foreground">{{ t('personalCenter.exclusivePrice.hint') }}</p>
            <div class="grid grid-cols-1 gap-2.5">
              <div
                v-for="item in visibleExclusivePriceItems"
                :key="item.key"
                class="flex flex-wrap items-center justify-between gap-3.5 rounded-md border border-border bg-secondary/40 p-4"
              >
                <div class="min-w-0">
                  <RouterLink
                    v-if="item.to"
                    :to="item.to"
                    class="block truncate text-sm font-bold hover:text-primary"
                  >{{ item.title }}</RouterLink>
                  <span v-else class="block truncate text-sm font-bold text-muted-foreground">{{ item.title }}</span>
                  <div v-if="item.skuText" class="mt-0.5 truncate text-[12.5px] text-muted-foreground">{{ item.skuText }}</div>
                  <div v-if="item.unavailable" class="mt-0.5 text-[12.5px] text-muted-foreground">{{ t('personalCenter.exclusivePrice.unavailable') }}</div>
                </div>
                <div class="mx-stat-value flex-none text-base font-extrabold text-warning">{{ item.priceText }}</div>
              </div>
            </div>
            <div v-if="hasMoreExclusivePrices" class="mt-3 text-center">
              <Button variant="ghost" size="sm" @click="toggleExclusivePrices">
                {{ exclusivePriceExpanded
                  ? t('personalCenter.exclusivePrice.collapse')
                  : t('personalCenter.exclusivePrice.showAll', { n: exclusivePriceItems.length }) }}
              </Button>
            </div>
          </div>

          <!-- 最近订单 -->
          <div class="mx-panel rounded-md border border-border bg-card p-[22px]">
            <div class="mb-4 flex items-center justify-between gap-3.5">
              <h3 class="text-[19px] font-bold">{{ t('personalCenter.overview.recentOrdersTitle') }}</h3>
              <Button as-child variant="ghost" size="sm"><RouterLink to="/me/orders">{{ t('personalCenter.overview.viewAllOrders') }}</RouterLink></Button>
            </div>
            <div v-if="userProfileStore.loadingOrders" class="grid gap-2.5">
              <div v-for="idx in 3" :key="idx" class="h-16 rounded-sm bg-secondary"></div>
            </div>
            <div v-else-if="userProfileStore.recentOrders.length === 0" class="rounded-md border border-dashed p-[18px] text-[13px] text-muted-foreground">{{ t('personalCenter.overview.emptyOrders') }}</div>
            <div v-else class="grid gap-2.5">
              <div v-for="order in userProfileStore.recentOrders" :key="order.order_no" class="mx-panel mx-panel-hover flex flex-wrap items-center justify-between gap-3.5 rounded-md border border-border bg-card p-4">
                <div>
                  <div class="font-mono text-[12px] text-muted-foreground">{{ t('orders.orderNo') }}：{{ order.order_no }}</div>
                  <div class="mx-stat-value my-[3px] text-base font-bold">{{ formatMoney(order.total_amount, order.currency) }}</div>
                  <div class="font-mono text-[12px] text-muted-foreground tabular-nums">{{ formatDate(order.created_at) }}</div>
                </div>
                <div class="flex flex-wrap items-center gap-2.5">
                  <Badge :variant="statusVariant(order.status)">{{ statusLabel(order.status) }}</Badge>
                  <Button as-child variant="outline" size="sm"><RouterLink :to="`/orders/${order.order_no}`">{{ t('orders.viewDetails') }}</RouterLink></Button>
                  <Button v-if="order.status === 'pending_payment'" as-child size="sm" class="mx-action"><RouterLink :to="`/pay?order_no=${order.order_no}`">{{ t('orders.payNow') }}</RouterLink></Button>
                </div>
              </div>
            </div>
          </div>
        </template>

        <!-- 其余面板：复用现有组件（shadcn 风，嵌于 vault 作用域内） -->
        <div v-else class="min-w-0">
          <ProfilePanel v-if="currentSection === 'profile'" />
          <SecurityPanel v-else-if="currentSection === 'security'" />
          <OrdersPanel v-else-if="currentSection === 'orders'" />
          <WalletPanel v-else-if="currentSection === 'wallet'" />
          <AffiliatePanel v-else-if="currentSection === 'affiliate'" />
          <div v-else-if="currentSection === 'reseller' && canAccessResellerConsole" class="mx-panel rounded-md border border-border bg-card p-[22px]">
            <h2 class="text-[19px] font-bold">{{ t('resellerConsole.title') }}</h2>
            <p class="mt-2 text-muted-foreground">{{ t('resellerConsole.dashboard.description') }}</p>
            <Button as-child size="sm" class="mt-4"><RouterLink to="/reseller">{{ t('resellerConsole.nav.dashboard') }}</RouterLink></Button>
          </div>
          <GiftCardPanel v-else-if="currentSection === 'giftCard'" />
          <ApiPanel v-else-if="currentSection === 'api'" />
          <OrdersPanel v-else />
        </div>
      </section>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { Crown, ShoppingBag, ShieldCheck, Percent, BadgePercent } from 'lucide-vue-next'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { getImageUrl } from '../../utils/image'
import ProfilePanel from '../../views/personal/ProfilePanel.vue'
import SecurityPanel from '../../views/personal/SecurityPanel.vue'
import OrdersPanel from '../../views/personal/OrdersPanel.vue'
import WalletPanel from '../../views/personal/WalletPanel.vue'
import GiftCardPanel from '../../views/personal/GiftCardPanel.vue'
import AffiliatePanel from '../../views/personal/AffiliatePanel.vue'
import ApiPanel from '../../views/personal/ApiPanel.vue'
import { usePersonalCenter, type PersonalSection } from '../../composables/usePersonalCenter'

const { t } = useI18n()

const props = withDefaults(defineProps<{ section?: PersonalSection }>(), {
  section: 'overview',
})

const {
  userProfileStore, canAccessResellerConsole, visibleSectionItems, currentSection, globalAlert,
  displayInitial, switchSection, statusLabel, statusVariant, formatMoney, formatDate,
  emailVerifiedLabel, emailVerifiedVariant, discountText, isImagePath, levelName, exclusivePriceItems,
  visibleExclusivePriceItems, hasMoreExclusivePrices, exclusivePriceExpanded, toggleExclusivePrices,
} = usePersonalCenter(() => props.section)
</script>
