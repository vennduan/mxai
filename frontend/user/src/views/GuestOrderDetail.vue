<template>
  <div class="min-h-screen bg-background text-foreground pt-24 pb-16">
    <div class="container mx-auto px-4">
      <div class="mb-8 flex items-center justify-between">
        <div>
          <p class="mx-label">{{ t('guestOrderDetail.title') }}</p>
          <h1 class="mt-2 text-3xl font-black tracking-tight text-foreground">{{ t('guestOrderDetail.title') }}</h1>
          <p class="mt-2 text-sm text-muted-foreground">{{ t('guestOrderDetail.subtitle') }}</p>
          <hr class="mx-divider mt-6" />
        </div>
        <Button as-child variant="link" class="h-auto p-0 font-mono text-[11px] uppercase tracking-[0.12em] text-muted-foreground hover:text-primary">
          <router-link to="/guest/orders">{{ t('guestOrderDetail.backSearch') }}</router-link>
        </Button>
      </div>

      <div v-if="viewState === 'auth'"
        class="mx-panel mb-6 p-6">
        <h2 class="mb-2 text-lg font-bold tracking-tight">{{ t('guestOrderDetail.authTitle') }}</h2>
        <p class="mb-4 font-mono text-[11px] tracking-tight text-muted-foreground">{{ t('guestOrderDetail.authHint') }}</p>
        <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
          <Input v-model="auth.email" type="email" class="h-11" :placeholder="t('guestOrders.emailPlaceholder')" />
          <Input v-model="auth.order_password" type="password" class="h-11" :placeholder="t('guestOrders.passwordPlaceholder')" />
        </div>
        <Alert v-if="authError" variant="destructive" class="mt-4">
          <AlertDescription class="font-mono text-[11px] tracking-tight">{{ authError }}</AlertDescription>
        </Alert>
        <div class="mt-4 flex items-center gap-3">
          <Button class="mx-action font-bold" @click="handleAuthSubmit">
            {{ t('guestOrderDetail.authSubmit') }}
          </Button>
          <Button type="button" variant="link" class="h-auto p-0 font-mono text-[11px] uppercase tracking-[0.12em] text-muted-foreground hover:text-primary" @click="clearAuth">
            {{ t('guestOrderDetail.authClear') }}
          </Button>
        </div>
      </div>

      <div v-else-if="viewState === 'loading'"
        class="h-40 animate-pulse rounded-sm border bg-muted">
      </div>

      <div v-else-if="viewState === 'empty'"
        class="mx-panel p-12 text-center">
        <p class="text-muted-foreground">{{ t('guestOrderDetail.notFound') }}</p>
      </div>

      <div v-else-if="viewState === 'detail' && order" class="space-y-6">
        <div class="mx-panel p-6">
          <div class="flex flex-col gap-4 md:flex-row md:items-center md:justify-between">
            <div>
              <div class="mx-label-dim">{{ t('orders.orderNo') }}</div>
              <div class="mt-1 font-mono text-sm font-semibold text-foreground">{{ order.order_no }}</div>
              <div class="mt-2 font-mono text-xs tabular-nums text-muted-foreground">{{ t('orderDetail.createdAtLabel') }}：{{ formatDate(order.created_at) }}</div>
            </div>
            <div class="flex flex-col items-start gap-2 md:items-end">
              <div class="mx-label-dim">{{ t('orderDetail.amountTotal') }}</div>
              <div class="mx-stat-value text-lg font-bold text-primary">{{ formatMoney(order.total_amount,
                order.currency) }}</div>
            </div>
            <div class="flex items-center gap-3">
              <Badge :variant="statusVariant(order.status)" size="sm">
                {{ statusLabel(order.status) }}
              </Badge>
              <Button v-if="order.status === 'pending_payment'" as-child size="sm" class="mx-action">
                <router-link :to="`/pay?guest=1&order_no=${order.order_no}`">{{ t('orders.payNow') }}</router-link>
              </Button>
              <Button
                v-if="order.status === 'pending_payment'"
                type="button"
                variant="destructive"
                size="sm"
                :disabled="canceling"
                @click="cancelOrder"
              >
                {{ t('orderDetail.cancel') }}
              </Button>
            </div>
          </div>
        </div>

        <!-- 买家留言：纯文本插值展示，禁止 v-html（访客输入，非运营富文本） -->
        <div v-if="order.buyer_note" class="mx-panel p-6">
          <h2 class="mb-3 text-lg font-bold tracking-tight">{{ t('orderDetail.buyerNoteTitle') }}</h2>
          <div class="rounded-sm border border-border bg-secondary/40 p-4 text-sm whitespace-pre-wrap break-words text-foreground">{{ order.buyer_note }}</div>
        </div>

        <div v-if="order.children && order.children.length > 0"
          class="mx-panel p-6">
          <h2 class="mb-4 text-lg font-bold tracking-tight">{{ t('orderDetail.childOrdersTitle') }}</h2>
          <div class="space-y-4">
            <div v-for="child in order.children" :key="child.id"
              class="rounded-sm border border-border p-4">
              <div class="flex flex-col gap-3 md:flex-row md:items-center md:justify-between">
                <div>
                  <div class="font-mono text-sm text-muted-foreground">{{ t('orderDetail.childOrderNo') }}：{{ child.order_no }}</div>
                  <div class="mt-1 font-mono text-xs tabular-nums text-muted-foreground">{{ t('orderDetail.childOrderAmount') }}：{{
                    formatMoney(child.total_amount, child.currency || order.currency) }}</div>
                </div>
                <Badge :variant="statusVariant(resolvedChildStatus(child))" size="sm">
                  {{ statusLabel(resolvedChildStatus(child)) }}
                </Badge>
              </div>
              <div class="mt-4">
                <h3 class="mb-3 text-sm font-semibold tracking-tight text-foreground">{{ t('orderDetail.childItemsTitle')
                  }}</h3>
                <div v-if="child.items && child.items.length" class="space-y-3">
                  <div v-for="(item, cidx) in child.items" :key="cidx"
                    class="flex flex-col gap-3 border-b border-border pb-3 text-sm text-muted-foreground sm:flex-row sm:items-start sm:justify-between sm:gap-4">
                    <div class="flex min-w-0 items-start gap-3">
                      <div class="h-14 w-14 shrink-0 overflow-hidden rounded-sm border border-border bg-black/30 transition-colors hover:border-primary/40 sm:h-16 sm:w-16">
                        <img
                          v-if="orderItemImage(item)"
                          :src="orderItemImage(item)"
                          :alt="getLocalizedText(item.title)"
                          loading="lazy"
                          decoding="async"
                          class="h-full w-full object-cover"
                        />
                        <div v-else class="flex h-full w-full items-center justify-center text-muted-foreground">
                          <ImageIcon class="h-5 w-5" :stroke-width="1.5" />
                        </div>
                      </div>
                      <div class="min-w-0">
                        <div class="text-foreground font-medium">{{ getLocalizedText(item.title) }}</div>
                        <div class="font-mono text-xs text-muted-foreground">{{ t('orderDetail.quantityLabel') }}：{{ item.quantity }}</div>
                        <div v-if="orderItemSkuText(item)" class="mt-1 font-mono text-xs text-muted-foreground">{{ t('orderDetail.itemSkuLabel') }}：{{ orderItemSkuText(item) }}</div>
                        <div class="mt-1 font-mono text-xs text-muted-foreground">
                          {{ t('orderDetail.itemFulfillmentLabel') }}：{{ fulfillmentTypeLabelText(item.fulfillment_type) }}
                        </div>
                        <div v-if="item.tags && item.tags.length" class="mt-2 flex flex-wrap gap-2">
                          <Badge v-for="(tag, index) in item.tags" :key="index" variant="neutral" size="sm">{{ tag }}</Badge>
                        </div>
                        <div v-if="manualSubmissionRows(item.manual_form_submission, item.manual_form_schema_snapshot).length"
                          class="mt-3 rounded-sm border border-border bg-black/30 p-3 font-mono text-[11px] leading-relaxed tracking-tight text-muted-foreground">
                          <div class="mb-2 font-semibold text-foreground">{{ t('orderDetail.manualSubmissionTitle') }}</div>
                          <div v-for="row in manualSubmissionRows(item.manual_form_submission, item.manual_form_schema_snapshot)" :key="row.key" class="mb-1 last:mb-0">
                            <span class="text-foreground">{{ row.label }}</span>：{{ row.value }}
                          </div>
                        </div>
                      </div>
                    </div>
                    <div class="shrink-0 space-y-1 pl-[4.25rem] text-left font-mono text-xs tabular-nums text-muted-foreground sm:pl-0 sm:text-right sm:text-sm">
                      <div>{{ t('orderDetail.unitPriceLabel') }}：{{ formatMoney(item.original_unit_price, order.currency) }}
                      </div>
                      <div>{{ t('orderDetail.totalPriceLabel') }}：{{ formatMoney(item.original_total_price, order.currency) }}
                      </div>
                      <div v-if="hasDiscountAmount(item.coupon_discount_amount)">
                        {{ t('orderDetail.couponDiscountLabel') }}：{{ formatDiscountMoney(item.coupon_discount_amount,
                        order.currency) }}
                      </div>
                      <div v-if="hasDiscountAmount(item.promotion_discount_amount)">
                        {{ t('orderDetail.promotionDiscountLabel') }}：{{ formatDiscountMoney(item.promotion_discount_amount,
                        order.currency) }}
                      </div>
                      <div v-if="hasDiscountAmount(item.member_discount_amount)">
                        {{ t('orderDetail.memberDiscountLabel') }}：{{ formatDiscountMoney(item.member_discount_amount,
                        order.currency) }}
                      </div>
                      <div v-if="hasItemDiscount(item)" class="font-medium text-danger">
                        {{ t('orderDetail.itemDiscountTotalLabel') }}：{{ formatItemDiscountTotal(item, order.currency) }}
                      </div>
                      <div class="font-medium text-primary">
                        {{ t('orderDetail.itemPaidAmountLabel') }}：{{ formatItemPaidAmount(item, order.currency) }}
                      </div>
                    </div>
                  </div>
                </div>
                <div v-else class="text-sm text-muted-foreground">{{ t('orderDetail.noItems') }}</div>
              </div>
              <div class="mt-4">
                <div class="flex items-center justify-between mb-3">
                  <h3 class="text-sm font-semibold text-foreground">{{
                    t('orderDetail.childFulfillmentTitle') }}</h3>
                  <button v-if="child.fulfillment?.status === 'delivered'"
                    class="mx-press inline-flex items-center gap-1 rounded-sm border px-3 py-1.5 font-mono text-[11px] uppercase tracking-[0.12em] transition-colors"
                    :class="fulfillmentCopied ? 'border-success/40 bg-success/10 text-success' : 'border-primary/40 bg-primary/10 text-primary hover:bg-primary/20'"
                    @click="handleCopyFulfillment(child.fulfillment)">
                    <Copy v-if="!fulfillmentCopied" class="w-3.5 h-3.5" :stroke-width="2" />
                    <Check v-else class="w-3.5 h-3.5" :stroke-width="2" />
                    {{ fulfillmentCopied ? t('orderDetail.fulfillmentCopied') : t('orderDetail.fulfillmentCopy') }}
                  </button>
                </div>
                <div v-if="child.fulfillment">
                  <div class="font-mono text-xs tracking-tight text-muted-foreground">{{ t('orderDetail.fulfillmentType') }}：{{
                    fulfillmentTypeLabelText(child.fulfillment.type) }}</div>
                  <div class="font-mono text-xs tracking-tight text-muted-foreground">{{ t('orderDetail.fulfillmentStatus') }}：{{
                    fulfillmentStatusLabelText(child.fulfillment.status) }}</div>
                  <div v-if="isFulfillmentTruncated(child.fulfillment)" class="mt-3">
                    <div class="flex items-center justify-between mb-2">
                      <span class="text-sm text-muted-foreground">{{ t('orderDetail.fulfillmentTotalLines', { count: child.fulfillment.payload_line_count }) }}</span>
                      <button class="mx-press inline-flex items-center gap-1 rounded-sm border border-primary/40 bg-primary/10 px-3 py-1.5 font-mono text-[11px] uppercase tracking-[0.12em] text-primary transition-colors hover:bg-primary/20 disabled:opacity-50"
                        :disabled="fulfillmentDownloading"
                        @click="handleDownloadFulfillment(child.order_no || order.order_no)">
                        <Download class="w-3.5 h-3.5" :stroke-width="2" />
                        {{ fulfillmentDownloading ? t('orderDetail.fulfillmentDownloading') : t('orderDetail.fulfillmentDownload') }}
                      </button>
                    </div>
                    <div class="mb-2 rounded-sm border border-warning/30 bg-warning/5 px-3 py-2 font-mono text-[11px] leading-relaxed tracking-tight text-warning">
                      {{ t('orderDetail.fulfillmentTruncatedHint') }}
                    </div>
                    <div class="max-h-48 overflow-y-auto whitespace-pre-wrap break-all rounded-sm border border-border bg-black/30 p-4 font-mono text-xs leading-relaxed text-muted-foreground">{{ child.fulfillment.payload }}</div>
                  </div>
                  <div v-else-if="fulfillmentDeliveryLines(child.fulfillment).length"
                    class="mt-3 overflow-hidden whitespace-pre-wrap break-all rounded-sm border border-border bg-black/30 p-4 font-mono text-xs leading-relaxed text-muted-foreground">
                    <div v-for="(line, index) in fulfillmentDeliveryLines(child.fulfillment)" :key="`child-fulfillment-${child.id}-${index}`">{{ line }}</div>
                  </div>
                  <div v-else-if="child.fulfillment.payload"
                    class="mt-3 overflow-hidden whitespace-pre-wrap break-all rounded-sm border border-border bg-black/30 p-4 font-mono text-xs leading-relaxed text-muted-foreground">
                    {{ child.fulfillment.payload }}
                  </div>
                  <div v-if="child.fulfillment.status === 'delivered' && instructionBlocks(child.items).length"
                    class="mt-4 space-y-3">
                    <div v-for="(block, bi) in instructionBlocks(child.items)" :key="`guest-child-inst-${child.id}-${bi}`"
                      class="rounded-sm border border-primary/25 bg-primary/5 p-4">
                      <div class="mb-2 flex items-center gap-2 font-mono text-[11px] uppercase tracking-[0.12em] text-primary">
                        <Info class="w-4 h-4" :stroke-width="2" />
                        {{ t('orderDetail.instructionsTitle') }}
                      </div>
                      <div class="prose prose-sm max-w-none dark:prose-invert text-muted-foreground break-words" v-html="block.html"></div>
                    </div>
                  </div>
                </div>
                <div v-else class="text-sm text-muted-foreground">{{ t('orderDetail.childFulfillmentEmpty') }}</div>
              </div>
            </div>
          </div>
        </div>

        <div v-if="order.fulfillment"
          class="mx-panel p-6">
          <div class="mb-4 flex items-center justify-between">
            <h2 class="text-lg font-bold tracking-tight">{{ t('orderDetail.fulfillmentTitle') }}</h2>
            <div class="flex items-center gap-2">
              <button v-if="isFulfillmentTruncated(order.fulfillment)"
                class="mx-press inline-flex items-center gap-1 rounded-sm border border-primary/40 bg-primary/10 px-4 py-2 font-mono text-[11px] uppercase tracking-[0.12em] text-primary transition-colors hover:bg-primary/20 disabled:opacity-50"
                :disabled="fulfillmentDownloading"
                @click="handleDownloadFulfillment(order.order_no)">
                <Download class="w-4 h-4" :stroke-width="2" />
                {{ fulfillmentDownloading ? t('orderDetail.fulfillmentDownloading') : t('orderDetail.fulfillmentDownload') }}
              </button>
              <button v-if="order.fulfillment.status === 'delivered' && !isFulfillmentTruncated(order.fulfillment)"
                class="mx-press inline-flex items-center gap-1 rounded-sm border px-4 py-2 font-mono text-[11px] uppercase tracking-[0.12em] transition-colors"
                :class="fulfillmentCopied ? 'border-success/40 bg-success/10 text-success' : 'border-primary/40 bg-primary/10 text-primary hover:bg-primary/20'"
                @click="handleCopyFulfillment(order.fulfillment)">
                <Copy v-if="!fulfillmentCopied" class="w-4 h-4" :stroke-width="2" />
                <Check v-else class="w-4 h-4" :stroke-width="2" />
                {{ fulfillmentCopied ? t('orderDetail.fulfillmentCopied') : t('orderDetail.fulfillmentCopy') }}
              </button>
            </div>
          </div>
          <div class="font-mono text-xs tracking-tight text-muted-foreground">{{ t('orderDetail.fulfillmentType') }}：{{
            fulfillmentTypeLabelText(order.fulfillment.type) }}</div>
          <div class="font-mono text-xs tracking-tight text-muted-foreground">{{ t('orderDetail.fulfillmentStatus') }}：{{
            fulfillmentStatusLabelText(order.fulfillment.status) }}</div>
          <div v-if="isFulfillmentTruncated(order.fulfillment)" class="mt-4">
            <div class="text-sm text-muted-foreground mb-2">{{ t('orderDetail.fulfillmentTotalLines', { count: order.fulfillment.payload_line_count }) }}</div>
            <div class="mb-2 rounded-sm border border-warning/30 bg-warning/5 px-3 py-2 font-mono text-[11px] leading-relaxed tracking-tight text-warning">
              {{ t('orderDetail.fulfillmentTruncatedHint') }}
            </div>
            <div class="max-h-64 overflow-y-auto whitespace-pre-wrap break-all rounded-sm border border-border bg-black/30 p-4 font-mono text-xs leading-relaxed text-muted-foreground">{{ order.fulfillment.payload }}</div>
          </div>
          <div v-else-if="fulfillmentDeliveryLines(order.fulfillment).length"
            class="mt-4 overflow-hidden whitespace-pre-wrap break-all rounded-sm border border-border bg-black/30 p-4 font-mono text-xs leading-relaxed text-muted-foreground">
            <div v-for="(line, index) in fulfillmentDeliveryLines(order.fulfillment)" :key="`fulfillment-${order.order_no || 'order'}-${index}`">{{ line }}</div>
          </div>
          <div v-else
            class="mt-4 overflow-hidden whitespace-pre-wrap break-all rounded-sm border border-border bg-black/30 p-4 font-mono text-xs leading-relaxed text-muted-foreground">
            {{ order.fulfillment.payload }}
          </div>
          <div v-if="order.fulfillment.status === 'delivered' && instructionBlocks(order.items).length"
            class="mt-4 space-y-3">
            <div v-for="(block, bi) in instructionBlocks(order.items)" :key="`guest-order-inst-${bi}`"
              class="rounded-sm border border-primary/25 bg-primary/5 p-4">
              <div class="mb-2 flex items-center gap-2 font-mono text-[11px] uppercase tracking-[0.12em] text-primary">
                <Info class="w-4 h-4" :stroke-width="2" />
                {{ t('orderDetail.instructionsTitle') }}
              </div>
              <div class="prose prose-sm max-w-none dark:prose-invert text-muted-foreground break-words" v-html="block.html"></div>
            </div>
          </div>
        </div>

        <div class="mx-panel p-6">
          <h2 class="mb-4 text-lg font-bold tracking-tight">{{ t('orderDetail.itemsTitle') }}</h2>
          <div v-if="order.items && order.items.length > 0" class="space-y-4">
            <div v-for="(item, idx) in order.items" :key="idx"
              class="flex flex-col gap-3 border-b border-border pb-3 sm:flex-row sm:items-start sm:justify-between sm:gap-4">
              <div class="flex min-w-0 items-start gap-3">
                <div class="h-14 w-14 shrink-0 overflow-hidden rounded-sm border border-border bg-black/30 transition-colors hover:border-primary/40 sm:h-16 sm:w-16">
                  <img
                    v-if="orderItemImage(item)"
                    :src="orderItemImage(item)"
                    :alt="getLocalizedText(item.title)"
                    loading="lazy"
                    decoding="async"
                    class="h-full w-full object-cover"
                  />
                  <div v-else class="flex h-full w-full items-center justify-center text-muted-foreground">
                    <ImageIcon class="h-5 w-5" :stroke-width="1.5" />
                  </div>
                </div>
                <div class="min-w-0">
                  <div class="text-foreground font-medium">{{ getLocalizedText(item.title) }}</div>
                  <div class="font-mono text-xs text-muted-foreground">{{ t('orderDetail.quantityLabel') }}：{{ item.quantity }}</div>
                  <div v-if="orderItemSkuText(item)" class="mt-1 font-mono text-xs text-muted-foreground">{{ t('orderDetail.itemSkuLabel') }}：{{ orderItemSkuText(item) }}</div>
                  <div class="mt-1 font-mono text-xs text-muted-foreground">
                    {{ t('orderDetail.itemFulfillmentLabel') }}：{{ fulfillmentTypeLabelText(item.fulfillment_type) }}
                  </div>
                  <div v-if="item.tags && item.tags.length" class="mt-2 flex flex-wrap gap-2">
                    <Badge v-for="(tag, index) in item.tags" :key="index" variant="neutral" size="sm">{{ tag }}</Badge>
                  </div>
                  <div v-if="manualSubmissionRows(item.manual_form_submission, item.manual_form_schema_snapshot).length"
                    class="mt-3 rounded-sm border border-border bg-black/30 p-3 font-mono text-[11px] leading-relaxed tracking-tight text-muted-foreground">
                    <div class="mb-2 font-semibold text-foreground">{{ t('orderDetail.manualSubmissionTitle') }}</div>
                    <div v-for="row in manualSubmissionRows(item.manual_form_submission, item.manual_form_schema_snapshot)" :key="row.key" class="mb-1 last:mb-0">
                      <span class="text-foreground">{{ row.label }}</span>：{{ row.value }}
                    </div>
                  </div>
                </div>
              </div>
              <div class="shrink-0 space-y-1 pl-[4.25rem] text-left font-mono text-xs tabular-nums text-muted-foreground sm:pl-0 sm:text-right sm:text-sm">
                <div>{{ t('orderDetail.unitPriceLabel') }}：{{ formatMoney(item.original_unit_price, order.currency) }}</div>
                <div>{{ t('orderDetail.totalPriceLabel') }}：{{ formatMoney(item.original_total_price, order.currency) }}</div>
                <div v-if="hasDiscountAmount(item.coupon_discount_amount)">
                  {{ t('orderDetail.couponDiscountLabel') }}：{{ formatDiscountMoney(item.coupon_discount_amount, order.currency)
                  }}
                </div>
                <div v-if="hasDiscountAmount(item.promotion_discount_amount)">
                  {{ t('orderDetail.promotionDiscountLabel') }}：{{ formatDiscountMoney(item.promotion_discount_amount,
                  order.currency) }}
                </div>
                <div v-if="hasDiscountAmount(item.wholesale_discount_amount)">
                  {{ t('orderDetail.wholesaleDiscountLabel') }}：{{ formatDiscountMoney(item.wholesale_discount_amount,
                  order.currency) }}
                </div>
                <div v-if="hasDiscountAmount(item.member_discount_amount)">
                  {{ t('orderDetail.memberDiscountLabel') }}：{{ formatDiscountMoney(item.member_discount_amount, order.currency) }}
                </div>
                <div v-if="hasItemDiscount(item)" class="font-medium text-danger">
                  {{ t('orderDetail.itemDiscountTotalLabel') }}：{{ formatItemDiscountTotal(item, order.currency) }}
                </div>
                <div class="font-medium text-primary">
                  {{ t('orderDetail.itemPaidAmountLabel') }}：{{ formatItemPaidAmount(item, order.currency) }}
                </div>
              </div>
            </div>
          </div>
          <div v-else class="text-sm text-muted-foreground">{{ t('orderDetail.noItems') }}</div>
        </div>

        <div class="mx-panel p-6">
          <h2 class="mb-4 text-lg font-bold tracking-tight">{{ t('orderDetail.amountTitle') }}</h2>
          <div class="grid grid-cols-1 gap-4 text-sm md:grid-cols-3">
            <div class="rounded-sm border border-border bg-card p-4">
              <div class="mx-label-dim">{{ t('orderDetail.amountOriginal') }}</div>
              <div class="mx-stat-value mt-1 text-foreground">{{ formatMoney(order.original_amount,
                order.currency) }}</div>
            </div>
            <div class="rounded-sm border border-border bg-card p-4">
              <div class="mx-label-dim">{{ t('orderDetail.amountDiscount') }}</div>
              <div
                class="mx-stat-value mt-1"
                :class="hasDiscountAmount(order.discount_amount) ? 'text-danger' : 'text-foreground'"
              >
                {{ formatDiscountMoney(order.discount_amount, order.currency) }}
              </div>
            </div>
            <div class="rounded-sm border border-primary/30 bg-primary/5 p-4">
              <div class="mx-label">{{ t('orderDetail.amountTotal') }}</div>
              <div class="mx-stat-value mt-1 text-primary">{{ formatMoney(order.total_amount,
                order.currency) }}</div>
            </div>
            <div v-if="hasDiscountAmount(order.member_discount_amount)" class="rounded-sm border border-warning/30 bg-warning/5 p-4">
              <div class="mx-label-dim text-warning">{{ t('orderDetail.amountMemberDiscount') }}</div>
              <div class="mx-stat-value mt-1 text-warning">{{ formatDiscountMoney(order.member_discount_amount,
                order.currency) }}</div>
            </div>
            <div v-if="hasDiscountAmount(order.wholesale_discount_amount)" class="rounded-sm border border-success/30 bg-success/5 p-4">
              <div class="mx-label-dim text-success">{{ t('orderDetail.amountWholesaleDiscount') }}</div>
              <div class="mx-stat-value mt-1 text-success">{{ formatDiscountMoney(order.wholesale_discount_amount,
                order.currency) }}</div>
            </div>
          </div>
        </div>

        <div v-if="showRefundRecordsCard" class="mx-panel p-6">
          <h2 class="mb-4 text-lg font-bold tracking-tight">{{ t('orderDetail.refundRecordsTitle') }}</h2>
          <div v-if="refundRecords.length > 0" class="overflow-x-auto rounded-sm border">
            <Table>
              <TableHeader>
                <TableRow class="bg-muted/50">
                  <TableHead class="px-4">{{ t('orderDetail.refundRecordTime') }}</TableHead>
                  <TableHead class="px-4 text-right">{{ t('orderDetail.refundRecordAmount') }}</TableHead>
                  <TableHead class="px-4">{{ t('orderDetail.refundRecordReason') }}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                <TableRow
                  v-for="(record, idx) in refundRecords"
                  :key="`refund-record-row-${idx}`"
                >
                  <TableCell class="px-4 text-xs text-muted-foreground whitespace-nowrap">{{ formatDate(record.created_at) }}</TableCell>
                  <TableCell class="px-4 whitespace-nowrap text-right font-mono text-sm tabular-nums text-foreground">{{ formatMoney(record.amount, record.currency || order.currency) }}</TableCell>
                  <TableCell class="px-4 whitespace-pre-wrap break-words font-mono text-[11px] tracking-tight text-muted-foreground">{{ refundReasonText(record.remark) }}</TableCell>
                </TableRow>
              </TableBody>
            </Table>
          </div>
          <div v-else class="text-sm text-muted-foreground">{{ t('orderDetail.refundRecordsEmpty') }}</div>
        </div>

        <div v-if="showTimeCard" class="mx-panel p-6">
          <h2 class="mb-4 text-lg font-bold tracking-tight">{{ t('orderDetail.timeTitle') }}</h2>
          <div class="grid grid-cols-1 gap-4 text-sm md:grid-cols-3">
            <div class="rounded-sm border border-border bg-card p-4">
              <div class="mx-label-dim">{{ t('orderDetail.createdAtLabel') }}</div>
              <div class="mx-stat-value mt-1 text-foreground">{{ formatDate(order.created_at) }}</div>
            </div>
            <div v-if="order.paid_at" class="rounded-sm border border-border bg-card p-4">
              <div class="mx-label-dim">{{ t('orderDetail.paidAtLabel') }}</div>
              <div class="mx-stat-value mt-1 text-foreground">{{ formatDate(order.paid_at) }}</div>
            </div>
            <div v-if="order.expires_at" class="rounded-sm border border-border bg-card p-4">
              <div class="mx-label-dim">{{ t('orderDetail.expiresAtLabel') }}</div>
              <div class="mx-stat-value mt-1 text-foreground">{{ formatDate(order.expires_at) }}</div>
            </div>
            <div v-if="order.canceled_at" class="rounded-sm border border-border bg-card p-4">
              <div class="mx-label-dim">{{ t('orderDetail.canceledAtLabel') }}</div>
              <div class="mx-stat-value mt-1 text-foreground">{{ formatDate(order.canceled_at) }}</div>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { Copy, Check, Download, Info, Image as ImageIcon } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { useGuestOrderDetail } from '../composables/useGuestOrderDetail'

const { t } = useI18n()

const {
  order, authError, auth, viewState, handleAuthSubmit, clearAuth,
  fulfillmentDownloading, handleDownloadFulfillment, canceling, cancelOrder,
  statusLabel, statusVariant, fulfillmentTypeLabelText, fulfillmentStatusLabelText,
  formatDate, getLocalizedText, formatMoney, formatDiscountMoney, hasDiscountAmount,
  refundReasonText, showRefundRecordsCard, refundRecords, showTimeCard,
  orderItemImage, orderItemSkuText, manualSubmissionRows,
  hasItemDiscount, formatItemDiscountTotal, formatItemPaidAmount, resolvedChildStatus,
  fulfillmentDeliveryLines, instructionBlocks, isFulfillmentTruncated,
  fulfillmentCopied, handleCopyFulfillment,
} = useGuestOrderDetail()
</script>
