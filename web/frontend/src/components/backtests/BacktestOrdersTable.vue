<template>
  <div class="backtest-orders-wrap">
    <table class="backtest-orders" :aria-label="t('backtests.orders')">
      <thead>
        <tr>
          <th scope="col">{{ t("backtests.orderTime") }}</th>
          <th scope="col">{{ t("backtests.orderSide") }}</th>
          <th scope="col" class="backtest-orders__number">{{ t("backtests.orderPrice") }}</th>
          <th scope="col" class="backtest-orders__number">{{ t("backtests.orderQuantity") }}</th>
          <th scope="col">{{ t("system.status") }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="order in orders" :key="order.id">
          <td>{{ formatDate(order.occurredAt) }}</td>
          <td>
            <NTag :type="order.side === 'buy' ? 'success' : 'error'" size="small" :bordered="false">
              {{ order.side === "buy" ? t("backtests.orderBuy") : t("backtests.orderSell") }}
            </NTag>
          </td>
          <td class="backtest-orders__number">{{ formatAmount(order.price) }}</td>
          <td class="backtest-orders__number">{{ formatQuantity(order.quantity) }}</td>
          <td>{{ order.status === "filled" ? t("backtests.orderFilled") : order.status }}</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>

<script setup lang="ts">
import { NTag } from "naive-ui";
import { useI18n } from "vue-i18n";

import type { BacktestOrder } from "@/types/app";
import { formatAmount, formatQuantity } from "@/utils/formatDecimal";

defineProps<{ orders: BacktestOrder[] }>();
const { d, t } = useI18n();

function formatDate(value: string) {
  return d(new Date(value), {
    year: "numeric", month: "2-digit", day: "2-digit",
    hour: "2-digit", minute: "2-digit", second: "2-digit",
  });
}
</script>

<style scoped>
.backtest-orders-wrap {
  max-height: min(480px, 60vh);
  overflow: auto;
  border: 1px solid var(--tt-line-soft);
  border-radius: 8px;
}

.backtest-orders {
  width: 100%;
  min-width: 460px;
  border-spacing: 0;
  font-size: var(--tt-font-sm);
  font-variant-numeric: tabular-nums;
}

.backtest-orders :is(th, td) {
  padding: 7px 12px;
  border-bottom: 1px solid var(--tt-line-soft);
  text-align: left;
  white-space: nowrap;
}

.backtest-orders th {
  position: sticky;
  top: 0;
  z-index: 1;
  color: var(--tt-text);
  background: var(--tt-surface-subtle);
  font-weight: 600;
}

.backtest-orders tbody tr:last-child td {
  border-bottom: 0;
}

.backtest-orders tbody tr:hover {
  background: color-mix(in srgb, var(--tt-primary-soft) 28%, transparent);
}

.backtest-orders .backtest-orders__number {
  text-align: right;
}
</style>
