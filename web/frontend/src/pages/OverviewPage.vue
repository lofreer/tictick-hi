<template>
  <section class="page overview-page">
    <header class="page-header">
      <div>
        <h1 class="page-title">{{ t("page.overview.title") }}</h1>
        <p class="page-subtitle">{{ t("page.overview.subtitle") }}</p>
      </div>
      <NButton :loading="loading" @click="refreshOverview">
        <template #icon>
          <RefreshCw :size="16" />
        </template>
        {{ t("marketData.refresh") }}
      </NButton>
    </header>

    <div class="overview-metrics">
      <RouterLink v-for="card in summaryCards" :key="card.key" class="surface overview-metric" :to="card.to" :aria-label="t('overview.openMetric', { target: card.label })">
        <span>{{ card.label }}</span>
        <template v-if="ready.has(card.key)">
          <strong>{{ card.value }}</strong>
          <p>{{ card.detail }}</p>
        </template>
        <NSkeleton v-else-if="loading" text :repeat="2" />
        <strong v-else>—</strong>
        <ChevronRight class="overview-metric__icon" :size="16" aria-hidden="true" />
      </RouterLink>
    </div>

    <OverviewMarketPanel :refresh-key="marketRefreshKey" />

    <ErrorState v-if="error" :title="error" retryable @retry="refreshOverview" />
    <template v-else-if="hasLoaded">
      <div class="overview-grid">
        <section class="surface overview-panel">
          <div class="overview-panel__header">
            <h2>{{ t("overview.systemHealth") }}</h2>
            <NTag :type="healthTagType">{{ health?.status ?? "-" }}</NTag>
          </div>
          <dl class="overview-health-summary">
            <dt>{{ t("system.database") }}</dt>
            <dd>{{ health?.database ?? "-" }}</dd>
            <dt>{{ t("system.checkedAt") }}</dt>
            <dd>{{ formatDate(health?.checkedAt) }}</dd>
          </dl>
          <div class="overview-service-list">
            <div v-for="service in services" :key="service.name" class="overview-service">
              <div>
                <strong>{{ service.name }}</strong>
                <span>{{ service.detail || serviceSummary(service) }}</span>
              </div>
              <NTag :type="service.status === 'ok' ? 'success' : 'warning'" size="small">
                {{ service.status }}
              </NTag>
            </div>
          </div>
        </section>

        <section class="surface overview-panel">
          <div class="overview-panel__header">
            <h2>{{ t("overview.alerts") }}</h2>
            <NTag :type="alerts.length ? 'warning' : quality === 'ready' && !factsLoading ? 'success' : 'default'">
              {{ alerts.length || (quality === "ready" && !factsLoading ? 0 : "—") }}
            </NTag>
          </div>
          <div v-if="quality !== 'ready'" ref="qualityNotice" class="overview-quality" role="status">
            {{ t(`research.candleCheck.${quality}`) }}
            <NButton v-if="quality === 'failed'" size="small" @click="inspectCandles">{{ t("common.retry") }}</NButton>
          </div>
          <EmptyState v-if="!alerts.length && quality === 'ready' && !factsLoading" :title="t('overview.noAlerts')" />
          <div v-if="alerts.length" class="overview-alert-list">
            <RouterLink v-for="alert in alerts" :key="alert.key" class="overview-alert" :to="alert.to">
              <NTag :type="alert.type" size="small">{{ alert.label }}</NTag>
              <div>
                <strong>{{ alert.title }}</strong>
                <span>{{ alert.detail }}</span>
              </div>
            </RouterLink>
          </div>
        </section>

        <section class="surface overview-panel overview-panel--wide">
          <div class="overview-panel__header">
            <h2>{{ t("overview.recentActivity") }}</h2>
            <div class="overview-panel__actions">
              <NRadioGroup :value="recentActivityWindow" size="small" :aria-label="t('overview.recentActivityWindow')" @update:value="setRecentActivityWindow">
                <NRadioButton v-for="option in recentActivityWindowOptions" :key="option.value" :value="option.value">
                  {{ option.label }}
                </NRadioButton>
              </NRadioGroup>
              <NTag v-if="factsError" type="warning" size="small" :title="factsError">{{ t("overview.degraded") }}</NTag>
              <NTag v-if="!factsLoading" size="small">{{ recentActivities.length }}</NTag>
            </div>
          </div>
          <LoadingState v-if="factsLoading" />
          <EmptyState v-else-if="recentActivities.length === 0" :title="t('common.noData')" />
          <div v-else class="overview-activity-list">
            <RouterLink
              v-for="activity in recentActivities"
              :key="activity.key"
              class="overview-activity"
              :to="activity.to"
            >
              <div>
                <strong>{{ activity.title }}</strong>
                <span>{{ activity.detail }}</span>
              </div>
              <div class="overview-activity__meta">
                <NTag :type="activity.statusType" size="small">{{ activity.status }}</NTag>
                <time>{{ formatDate(activity.at) }}</time>
              </div>
            </RouterLink>
          </div>
        </section>
      </div>
      <details class="surface overview-operations" @toggle="toggleOperations">
        <summary>
          {{ t("overview.operationsDetails") }}
          <ChevronDown :size="16" aria-hidden="true" />
        </summary>
        <div v-if="operationsOpen" class="overview-operations__content">
          <section class="surface overview-banner">
            <div>
              <h2>{{ t("overview.projectLevel") }}</h2>
              <p>{{ t("overview.projectLevelDetail") }}</p>
            </div>
            <NTag type="warning">scaffold</NTag>
          </section>

          <LoadingState v-if="trendsLoading" />
          <OverviewTrendPanel
            v-else
            :error="trendsError"
            :has-trend-data="hasTrendData"
            :loading="trendsLoading"
            :points="trendPoints"
            :totals="trendTotals"
            @retry="loadOverviewTrends"
          />

          <OverviewDepthMetricsPanel :items="depthMetrics" />

          <OverviewMonitoringContextPanel
            v-if="!trendsLoading && !factsLoading"
            :alert-count="alerts.length"
            :quality-pending="quality !== 'ready'"
            :facts-error="factsError"
            :format-date="formatDate"
            :has-trend-data="hasTrendData"
            :health="health"
            :service-count="services.length"
            :trend-point-count="trendPoints.length"
            :trends-error="trendsError"
          />
        </div>
      </details>
    </template>
  </section>
</template>

<script setup lang="ts">
import { ChevronDown, ChevronRight, RefreshCw } from "@lucide/vue";
import { NButton, NRadioButton, NRadioGroup, NSkeleton, NTag } from "naive-ui";
import { ref, watch } from "vue";

import EmptyState from "@/components/common/EmptyState.vue";
import ErrorState from "@/components/common/ErrorState.vue";
import LoadingState from "@/components/common/LoadingState.vue";
import OverviewDepthMetricsPanel from "@/components/overview/OverviewDepthMetricsPanel.vue";
import OverviewMarketPanel from "@/components/overview/OverviewMarketPanel.vue";
import OverviewMonitoringContextPanel from "@/components/overview/OverviewMonitoringContextPanel.vue";
import OverviewTrendPanel from "@/components/overview/OverviewTrendPanel.vue";
import { useOverviewTrends } from "@/composables/useOverviewTrends";
import { useOverviewWorkspace } from "@/composables/useOverviewWorkspace";

const {
  alerts,
  depthMetrics,
  error,
  factsError,
  factsLoading,
  formatDate,
  hasLoaded,
  health,
  healthTagType,
  inspectCandles,
  loadOverview,
  loading,
  quality,
  ready,
  recentActivities,
  recentActivityWindow,
  recentActivityWindowOptions,
  serviceSummary,
  setRecentActivityWindow,
  services,
  summaryCards,
  t,
} = useOverviewWorkspace();

const {
  error: trendsError,
  hasTrendData,
  loadOverviewTrends,
  loading: trendsLoading,
  trendPoints,
  trendTotals,
} = useOverviewTrends();

const marketRefreshKey = ref(0);
const operationsOpen = ref(false);
const qualityNotice = ref<HTMLElement>();

// The full scan can read millions of candles. Start only when its results are in view.
watch([qualityNotice, loading], ([notice, busy], _, onCleanup) => {
  if (!notice || busy || quality.value !== "idle") return;
  if (operationsOpen.value || typeof IntersectionObserver === "undefined") {
    void inspectCandles();
    return;
  }
  const observer = new IntersectionObserver(([entry]) => {
    if (entry.isIntersecting) {
      observer.disconnect();
      void inspectCandles();
    }
  });
  observer.observe(notice);
  onCleanup(() => observer.disconnect());
}, { flush: "post" });

function toggleOperations(event: Event) {
  operationsOpen.value = (event.target as HTMLDetailsElement).open;
  if (operationsOpen.value) {
    void loadOverviewTrends();
    if (quality.value === "idle") void inspectCandles();
  }
}

function refreshOverview() {
  marketRefreshKey.value++;
  void loadOverview();
  if (operationsOpen.value) void loadOverviewTrends();
}
</script>

<style scoped src="./OverviewPage.css"></style>
