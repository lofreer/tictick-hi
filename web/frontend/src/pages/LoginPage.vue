<template>
  <section class="login-page">
    <NCard class="login-panel" :bordered="false">
      <NSpace vertical :size="22">
        <BrandMark />
        <div>
          <h1 class="page-title">{{ t(challenge ? "mfa.title" : "auth.loginTitle") }}</h1>
          <p class="page-subtitle">{{ t(challenge ? "mfa.loginHint" : "auth.loginSubtitle") }}</p>
        </div>
        <NForm @submit.prevent="submit">
          <NFormItem v-if="!challenge" :label="t('auth.username')">
            <NInput v-model:value="username" :placeholder="t('auth.usernamePlaceholder')" />
          </NFormItem>
          <NFormItem v-if="!challenge" :label="t('auth.password')">
            <NInput
              v-model:value="password"
              type="password"
              show-password-on="click"
              :placeholder="t('auth.passwordPlaceholder')"
            />
          </NFormItem>
          <template v-if="challenge">
            <NFormItem :label="t(recovery ? 'mfa.recoveryLabel' : 'mfa.code')">
              <NInput :key="String(recovery)" v-model:value="code" autofocus
                :input-props="{ autocomplete: 'one-time-code', inputmode: recovery ? 'text' : 'numeric' }"
                :maxlength="recovery ? 48 : 6" :placeholder="t(recovery ? 'mfa.recoveryHint' : 'mfa.six')" />
            </NFormItem>
          </template>
          <NButton attr-type="submit" block type="primary" :loading="submitting">
            {{ t(challenge ? "mfa.verify" : "auth.login") }}
          </NButton>
          <div v-if="challenge" class="factor-links">
            <NButton text :disabled="submitting" @click="reset">{{ t("mfa.back") }}</NButton>
            <NButton text :disabled="submitting" @click="recovery = !recovery; code = ''">
              {{ t(recovery ? "mfa.useCode" : "mfa.useRecovery") }}
            </NButton>
          </div>
        </NForm>
      </NSpace>
    </NCard>
  </section>
</template>

<script setup lang="ts">
import { NButton, NCard, NForm, NFormItem, NInput, NSpace, useMessage } from "naive-ui";
import { ref } from "vue";
import { useI18n } from "vue-i18n";
import { useRoute, useRouter } from "vue-router";

import { ApiError } from "@/services/api/client";
import BrandMark from "@/components/layout/BrandMark.vue";
import { useAuthStore } from "@/stores/auth";

const { t } = useI18n();
const route = useRoute();
const router = useRouter();
const message = useMessage();
const authStore = useAuthStore();

const username = ref("admin");
const password = ref("");
const submitting = ref(false);

const challenge = ref(false);
const recovery = ref(false);
const code = ref("");

function reset() {
  challenge.value = recovery.value = false;
  password.value = code.value = "";
}

async function submit() {
  if (submitting.value) return;
  if (challenge.value && !code.value.trim()) {
    message.error(t(recovery.value ? "mfa.recoveryHint" : "mfa.six"));
    return;
  }
  if (!username.value.trim() || !password.value.trim()) {
    message.error(t("auth.required"));
    return;
  }

  submitting.value = true;
  try {
    await authStore.login(username.value, password.value, code.value.trim() || undefined);
    const usedRecovery = recovery.value;
    reset();
    if (usedRecovery) {
      message.warning(t("mfa.recovered"), { duration: 10000 });
      await router.push("/system/sessions");
      return;
    }
    const redirect = typeof route.query.redirect === "string" ? route.query.redirect : "/overview";
    await router.push(redirect);
  } catch (error) {
    code.value = "";
    if (error instanceof ApiError && error.code === "mfa_required") {
      challenge.value = true;
    } else if (error instanceof ApiError && error.code === "mfa_invalid") {
      message.error(t("mfa.invalid"));
    } else {
      reset();
      message.error(t(error instanceof ApiError && error.status === 429 ? "session.limited" : "auth.invalid"));
    }
  } finally {
    submitting.value = false;
  }
}
</script>

<style scoped>
.login-panel {
  overflow: hidden;
}

.login-panel :deep(.n-card__content) {
  padding: 32px 28px !important;
}

.factor-links {
  display: flex;
  gap: 12px;
  margin-top: 18px;
  flex-wrap: wrap;
  justify-content: space-between;
}

.login-panel :deep(.n-button--primary-type) {
  height: 42px;
  font-weight: 640;
  border-radius: var(--tt-radius-md);
}

.login-panel :deep(.n-input) {
  height: 40px;
}

.login-panel :deep(.n-form-item-blank) {
  min-height: 0;
}

@media (max-width: 620px) {
  .login-panel :deep(.n-card__content) {
    padding: 24px 20px !important;
  }
}
</style>
