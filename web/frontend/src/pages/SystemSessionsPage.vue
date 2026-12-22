<template>
  <section class="page">
    <header class="page-header">
      <div>
        <h1 class="page-title">{{ t("page.sessions.title") }}</h1>
        <p class="page-subtitle">{{ t("system.sessionsSubtitle") }}</p>
      </div>
      <NSpace class="session-actions" :size="8">
        <NButton secondary :loading="loading" @click="loadSessions">
          <template #icon><RefreshCw :size="16" /></template>
          {{ t("marketData.refresh") }}
        </NButton>
        <NPopconfirm
          :positive-text="t('common.confirm')"
          :negative-text="t('common.cancel')"
          :style="{ maxWidth: 'min(320px, calc(100vw - 40px))' }"
          @positive-click="revokeOthers"
        >
          <template #trigger>
            <NButton class="revoke-others" :disabled="loading || !!revokingSessionId || !hasOthers" :loading="revokingOthers">
              {{ t("session.signOutOthers") }}
            </NButton>
          </template>
          {{ t("session.confirmOthers") }}
        </NPopconfirm>
        <NButton type="primary" class="open-password-dialog" @click="openPasswordDialog">
          <template #icon><KeyRound :size="16" /></template>
          {{ t("system.changePassword") }}
        </NButton>
      </NSpace>
    </header>
    <AuthenticatorPanel @changed="loadSessions" />

    <NModal
      :show="passwordDialogOpen"
      preset="card"
      :title="t('system.changePassword')"
      :closable="!changingPassword"
      :mask-closable="!changingPassword"
      :close-on-esc="!changingPassword"
      class="password-dialog"
      style="width: min(420px, calc(100vw - 32px))"
      @update:show="setPasswordDialogOpen"
    >
      <p class="password-summary">{{ t("system.changePasswordSubtitle") }}</p>
      <NForm class="password-form" :show-feedback="false" @submit.prevent="changePassword">
        <NFormItem :label="t('system.currentPassword')">
          <NInput
            v-model:value="passwordForm.currentPassword"
            type="password"
            show-password-on="mousedown"
            :input-props="{ autocomplete: 'current-password', 'aria-label': t('system.currentPassword') }"
          />
        </NFormItem>
        <NFormItem :label="t('system.newPassword')">
          <NInput
            v-model:value="passwordForm.newPassword"
            type="password"
            show-password-on="mousedown"
            :input-props="{ autocomplete: 'new-password', 'aria-label': t('system.newPassword') }"
          />
        </NFormItem>
        <NFormItem :label="t('system.confirmNewPassword')">
          <NInput
            v-model:value="passwordForm.confirmPassword"
            type="password"
            show-password-on="mousedown"
            :input-props="{ autocomplete: 'new-password', 'aria-label': t('system.confirmNewPassword') }"
          />
        </NFormItem>
        <p v-if="passwordError" class="password-error" role="alert">{{ passwordError }}</p>
        <div class="password-actions">
          <NButton :disabled="changingPassword" @click="setPasswordDialogOpen(false)">{{ t("common.cancel") }}</NButton>
          <NButton type="primary" attr-type="submit" :loading="changingPassword">
            {{ t("system.changePassword") }}
          </NButton>
        </div>
      </NForm>
    </NModal>

    <section class="surface system-panel">
      <LoadingState v-if="loading" />
      <ErrorState v-else-if="error" :title="error" retryable @retry="loadSessions" />
      <EmptyState v-else-if="sessions.length === 0" :title="t('system.noSessions')" />
      <div v-else class="system-table-wrap">
        <table class="system-table table-pin-left sessions-table">
          <thead>
            <tr>
              <th class="pin-primary">{{ t("system.sessionId") }}</th>
              <th class="pin-secondary">{{ t("system.status") }}</th>
              <th>{{ t("system.remoteAddr") }}</th>
              <th>{{ t("system.userAgent") }}</th>
              <th>{{ t("backtests.createdAt") }}</th>
              <th>{{ t("session.deadline") }}</th>
              <th class="table-actions">{{ t("research.actions") }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="session in visibleSessions" :key="session.id">
              <td class="pin-primary"><span class="session-id" :title="session.id">{{ session.id }}</span></td>
              <td class="pin-secondary">
                <NTag :type="session.current ? 'success' : 'default'" size="small">
                  {{ session.current ? t("system.currentSession") : t("system.activeSession") }}
                </NTag>
              </td>
              <td :data-label="t('system.remoteAddr')">
                <div class="session-context-cell">
                  <span class="session-remote-addr">{{ emptyText(session.remoteAddr) }}</span>
                  <NTag v-if="session.remoteAddrChanged" type="warning" size="small">
                    {{ t("system.contextChanged") }}
                  </NTag>
                </div>
              </td>
              <td :data-label="t('system.userAgent')">
                <div class="session-context-cell">
                  <span class="session-user-agent" :title="session.userAgent || undefined">
                    {{ emptyText(session.userAgent) }}
                  </span>
                  <NTag v-if="session.userAgentChanged" type="warning" size="small">
                    {{ t("system.contextChanged") }}
                  </NTag>
                </div>
              </td>
              <td :data-label="t('backtests.createdAt')">{{ formatDate(session.createdAt) }}</td>
              <td :data-label="t('session.deadline')">{{ formatDate(session.current ? auth.operator?.sessionExpiresAt ?? session.expiresAt : session.expiresAt) }}</td>
              <td class="table-actions">
                <NButton
                  size="small"
                  type="error"
                  secondary
                  :disabled="session.current || revokingOthers"
                  :loading="revokingSessionId === session.id"
                  @click="revokeSession(session)"
                >
                  {{ t("system.revokeSession") }}
                </NButton>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <div v-if="!loading && !error && sessions.length > pageSize" class="sessions-pagination">
        <span>{{ t("system.sessionCount", { count: sessions.length }) }}</span>
        <NPagination v-model:page="page" :page-size="pageSize" :item-count="sessions.length" />
      </div>
    </section>
  </section>
</template>

<script setup lang="ts">
import { KeyRound, RefreshCw } from "@lucide/vue";
import { NButton, NForm, NFormItem, NInput, NModal, NPagination, NPopconfirm, NSpace, NTag, useMessage } from "naive-ui";
import { computed, onBeforeUnmount, onMounted, reactive, ref } from "vue";
import { useI18n } from "vue-i18n";

import EmptyState from "@/components/common/EmptyState.vue";
import ErrorState from "@/components/common/ErrorState.vue";
import AuthenticatorPanel from "@/pages/system/AuthenticatorPanel.vue";
import LoadingState from "@/components/common/LoadingState.vue";
import { useAuthStore } from "@/stores/auth";
import { authApi } from "@/services/api/auth";
import type { OperatorSession } from "@/types/app";

const { t } = useI18n();
const message = useMessage();
const auth = useAuthStore();
const sessions = ref<OperatorSession[]>([]);
const hasOthers = computed(() => sessions.value.some((session) => !session.current));
const revokingOthers = ref(false);
let refreshTimer: number | undefined;
let disposed = false;
onBeforeUnmount(() => {
  disposed = true;
  window.clearTimeout(refreshTimer);
});
const loading = ref(false);
const error = ref("");
const revokingSessionId = ref("");
const changingPassword = ref(false);
const passwordDialogOpen = ref(false);
const passwordError = ref("");
const page = ref(1);
const pageSize = 10;
const visibleSessions = computed(() => {
  const sorted = [...sessions.value].sort((left, right) => Number(right.current) - Number(left.current));
  const first = (page.value - 1) * pageSize;
  return sorted.slice(first, first + pageSize);
});
const passwordForm = reactive({ currentPassword: "", newPassword: "", confirmPassword: "" });

onMounted(() => {
  void loadSessions();
});

async function loadSessions() {
  window.clearTimeout(refreshTimer);
  loading.value = true;
  error.value = "";
  try {
    sessions.value = await authApi.listSessions();
    const nextExpiry = Math.min(...sessions.value.filter((s) => !s.current).map((s) => Date.parse(s.expiresAt)));
    const delay = nextExpiry - Date.now();
    if (!disposed && Number.isFinite(delay) && delay > 0) refreshTimer = window.setTimeout(loadSessions, delay + 500);
    page.value = Math.min(page.value, Math.max(1, Math.ceil(sessions.value.length / pageSize)));
  } catch (loadError) {
    sessions.value = [];
    error.value = errorMessage(loadError, t("system.sessionsLoadFailed"));
  } finally {
    loading.value = false;
  }
}

async function revokeOthers() {
  if (revokingOthers.value || !hasOthers.value) return;
  revokingOthers.value = true;
  try {
    const result = await authApi.revokeOthers();
    message.success(t("session.signedOut", { count: result.revokedSessionCount }));
    await loadSessions();
  } catch (err) {
    message.error(errorMessage(err, t("system.sessionRevokeFailed")));
  } finally {
    revokingOthers.value = false;
  }
}

async function revokeSession(session: OperatorSession) {
  if (session.current) return;
  revokingSessionId.value = session.id;
  try {
    await authApi.revokeSession(session.id);
    message.success(t("system.sessionRevoked"));
    await loadSessions();
  } catch (loadError) {
    message.error(errorMessage(loadError, t("system.sessionRevokeFailed")));
  } finally {
    revokingSessionId.value = "";
  }
}

function openPasswordDialog() {
  resetPasswordForm();
  passwordDialogOpen.value = true;
}

function setPasswordDialogOpen(show: boolean) {
  if (!show && changingPassword.value) return;
  passwordDialogOpen.value = show;
  if (!show) resetPasswordForm();
}

async function changePassword() {
  if (changingPassword.value) return;
  passwordError.value = "";
  if (
    passwordForm.currentPassword.trim() === "" ||
    passwordForm.newPassword.trim() === "" ||
    passwordForm.confirmPassword.trim() === ""
  ) {
    passwordError.value = t("system.passwordChangeRequired");
    return;
  }
  if (passwordForm.newPassword !== passwordForm.confirmPassword) {
    passwordError.value = t("system.passwordConfirmMismatch");
    return;
  }
  changingPassword.value = true;
  try {
    await authApi.changePassword({
      currentPassword: passwordForm.currentPassword,
      newPassword: passwordForm.newPassword,
    });
    resetPasswordForm();
    passwordDialogOpen.value = false;
    message.success(t("system.passwordChanged"));
    await loadSessions();
  } catch (loadError) {
    passwordError.value = errorMessage(loadError, t("system.passwordChangeFailed"));
  } finally {
    changingPassword.value = false;
  }
}

function resetPasswordForm() {
  passwordError.value = "";
  passwordForm.currentPassword = "";
  passwordForm.newPassword = "";
  passwordForm.confirmPassword = "";
}

function formatDate(value?: string) {
  return value ? new Date(value).toLocaleString() : "-";
}

function emptyText(value?: string) {
  return value || "-";
}

function errorMessage(loadError: unknown, fallback: string) {
  return loadError instanceof Error && loadError.message ? loadError.message : fallback;
}
</script>

<style scoped src="./system/sessionMobile.css"></style>
<style scoped>
.system-panel {
  overflow: hidden;
}

.password-summary {
  margin: 0 0 16px;
  color: var(--tt-text-soft);
  font-size: var(--tt-font-sm);
  line-height: 1.5;
}

.password-form {
  display: grid;
  gap: 12px;
}

.password-error {
  margin: 0;
  color: var(--tt-danger);
  font-size: var(--tt-font-sm);
}

.password-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  margin-top: 4px;
}

@media (max-width: 700px) {
  .sessions-table {
    --pin-primary-width: 150px;
  }
}

.session-actions {
  flex-shrink: 0;
}

@media (max-width: 620px) {
  .session-actions :deep(.n-button) {
    padding-inline: 9px;
    min-height: 38px;
  }
}

.sessions-pagination {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 12px 18px;
  border-top: 1px solid var(--tt-line-soft);
  color: var(--tt-text-soft);
  font-size: var(--tt-font-sm);
}

.system-table-wrap {
  overflow-x: auto;
}

.system-table {
  width: 100%;
  --pin-primary-width: 190px;
  --pin-secondary-width: 110px;
  min-width: 1080px;
}

.system-table th,
.system-table td {
  padding: 12px 14px;
  border-bottom: 1px solid var(--tt-line);
  font-size: 13px;
  line-height: 1.5;
  text-align: left;
  vertical-align: middle;
}

.system-table th {
  color: var(--tt-muted);
  font-weight: 720;
}

.sessions-table th:nth-child(3) {
  width: 150px;
}

.sessions-table th:nth-child(5),
.sessions-table th:nth-child(6) {
  width: 180px;
}

.sessions-table th.table-actions {
  width: 104px;
}

.sessions-table td:nth-child(3) {
  white-space: normal;
}

.system-table tbody tr:last-child td {
  border-bottom: 0;
}

.session-id {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  font-family: var(--font-mono, ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, "Liberation Mono", monospace);
  color: var(--tt-muted);
}

.session-remote-addr {
  min-width: 0;
  overflow-wrap: anywhere;
  font-family: var(--font-mono, ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, "Liberation Mono", monospace);
}

.session-context-cell {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 8px;
}

.session-user-agent {
  display: inline-block;
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  vertical-align: bottom;
  white-space: nowrap;
}
</style>
