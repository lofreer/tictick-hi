<!-- 分页读取模拟订单或策略意图，在同一套表格中展示对应的交易明细。 -->
<template>
  <ErrorState v-if="error" :title="error" retryable @retry="load(page)" />
  <LoadingState v-else-if="loading && !rows.length" />
  <EmptyState v-else-if="!rows.length" :title="t(isIntent ? 'backtests.noIntents' : 'backtests.noOrders')" />
  <template v-else>
    <div ref="viewport" class="facts-viewport" :aria-busy="loading">
      <table :aria-label="t(isIntent ? 'backtests.intents' : 'backtests.orders')">
        <thead>
          <tr>
            <th scope="col">{{ t(isIntent ? "backtests.signalTime" : "backtests.orderTime") }}</th>
            <th scope="col">{{ t("backtests.orderSide") }}</th>
            <th scope="col" class="number">{{ t(isIntent ? "backtests.signalPrice" : "backtests.orderPrice") }}</th>
            <th scope="col" class="number">{{ t("backtests.orderQuantity") }}</th>
            <th v-if="isIntent" class="intent-detail" scope="col">{{ t("backtests.intentType") }}</th>
            <th v-if="isIntent" class="intent-detail" scope="col">{{ t("backtests.intentPolicy") }}</th>
            <th scope="col">{{ t("system.status") }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="row in rows" :key="row.id">
            <td>
              <time :datetime="row.time">
                {{ d(new Date(row.time), { year: "numeric", month: "2-digit", day: "2-digit" }) }}
                <span>{{ d(new Date(row.time), { hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false }) }}</span>
              </time>
            </td>
            <td>
              <strong v-if="row.side === 'buy'" class="buy">{{ t("backtests.orderBuy") }}</strong>
              <strong v-else-if="row.side === 'sell'" class="sell">{{ t("backtests.orderSell") }}</strong>
              <template v-else>{{ row.side || "—" }}</template>
              <span v-if="isIntent" class="secondary">{{ label(row.type) }}</span>
            </td>
            <td class="number">{{ groupedAmount(row.price) }}</td>
            <td class="number">{{ formatQuantity(String(row.quantity ?? "—")) }}</td>
            <td v-if="isIntent" class="intent-detail">{{ label(row.type) }}</td>
            <td v-if="isIntent" class="intent-detail">{{ label(row.policy) }}</td>
            <td>
              {{ label(row.status) }}
              <span v-if="isIntent" class="secondary">{{ label(row.policy) }}</span>
              <span v-if="row.skipped" class="skipped">{{ t("backtests.gapSkipped") }}</span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </template>
  <footer v-if="total != null && total > pageSize">
    <span aria-live="polite">
      <template v-if="loading">{{ t("common.loading") }}…</template>
      <template v-else-if="rows.length && !error">{{ n(offset + 1) }}–{{ n(offset + rows.length) }} / {{ n(total) }}</template>
    </span>
    <NPagination simple :page="page" :page-size="pageSize" :item-count="total" :disabled="loading" @update:page="load" />
  </footer>
</template>

<script setup lang="ts">
import { NPagination } from "naive-ui";
import { computed, onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";

import EmptyState from "@/components/common/EmptyState.vue";
import ErrorState from "@/components/common/ErrorState.vue";
import LoadingState from "@/components/common/LoadingState.vue";
import { backtestsApi } from "@/services/api/backtests";
import type { StrategyIntent } from "@/types/app";
import { formatQuantity, groupedAmount } from "@/utils/formatDecimal";

const props = defineProps<{ taskId: string; kind: "intents" | "orders"; total?: number }>();
const { d, n, t, te } = useI18n();
const isIntent = computed(() => props.kind === "intents");
const viewport = ref<HTMLElement>();
const pageSize = 50;
const page = ref(1);
const offset = computed(() => (page.value - 1) * pageSize);
const loading = ref(false);
const error = ref("");
const rows = ref<{
  id: string; time: string; side: unknown; price: unknown; quantity: unknown;
  status: string; type?: string; policy?: string; skipped?: boolean;
}[]>([]);

onMounted(() => {
  if (props.total !== 0) void load(1);
});

async function load(next: number) {
  if (loading.value) return;
  loading.value = true;
  error.value = "";
  page.value = next;
  const query = { limit: pageSize, offset: offset.value };
  try {
    rows.value = isIntent.value
      ? (await backtestsApi.listIntents(props.taskId, query)).map(intentRow)
      : (await backtestsApi.listOrders(props.taskId, query)).map(order => ({ ...order, time: order.occurredAt }));
    if (viewport.value) viewport.value.scrollTop = 0;
  } catch (reason) {
    error.value = reason instanceof Error && reason.message
      ? reason.message : t(isIntent.value ? "backtests.intentsLoadFailed" : "backtests.ordersLoadFailed");
  } finally {
    loading.value = false;
  }
}

function intentRow(intent: StrategyIntent) {
  const { occurredAt, side, price, quantity, filledMinutes } = intent.payload ?? {};
  return {
    id: intent.id, side, price, quantity, status: intent.status, type: intent.intentType, policy: intent.policy,
    time: typeof occurredAt === "string" && Number.isFinite(Date.parse(occurredAt)) ? occurredAt : intent.createdAt,
    skipped: intent.intentType === "order" && Number(filledMinutes) > 0,
  };
}

function label(value?: string) {
  if (value === "filled") return t("backtests.orderFilled");
  const key = `backtests.fact.${value}`;
  return te(key) ? t(key) : value || "—";
}
</script>

<style scoped>
.facts-viewport {
  max-height: min(480px, 57dvh);
  overflow: auto;
}

.facts-viewport[aria-busy="true"] { opacity: 0.6; }

table {
  width: 100%;
  border-spacing: 0;
  font-size: 13px;
}

th, td {
  padding: 9px 12px;
  border-bottom: 1px solid var(--tt-line-soft);
  text-align: left;
  white-space: nowrap;
}

th {
  position: sticky;
  top: 0;
  z-index: 1;
  color: var(--tt-text-soft);
  background: var(--tt-surface-raised);
  font-weight: 500;
  font-size: 12px;
  border-bottom-color: var(--tt-line);
}

:is(th, td):first-child { padding-left: var(--result-inset); }
:is(th, td):last-child { padding-right: var(--result-inset); }
.number, :is(th, td):last-child { text-align: right; }
tbody tr:last-child td { border-bottom: 0; }
tbody tr:hover { background: var(--tt-surface-raised); }
.buy { color: color-mix(in srgb, var(--tt-success) 80%, var(--tt-text)); }
.sell { color: var(--tt-danger); }
.secondary { display: none; }
.skipped { margin-left: 6px; color: var(--tt-text-soft); }

footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px;
  border-top: 1px solid var(--tt-line);
  color: var(--tt-text-soft);
  font-size: 12px;
  padding: 10px var(--result-inset);
}

@container (max-width: 600px) {
  .facts-viewport, footer { --result-inset: 12px; }
  table { font-size: 12px; }
  th, td { padding: 7px 4px; }
  .facts-viewport { max-height: clamp(240px, 100dvh - 602px, 398px); }
  .intent-detail { display: none; }
  time span, .secondary { display: block; color: var(--tt-text-soft); }
  .skipped { display: block; margin: 0; white-space: normal; }
}
</style>
