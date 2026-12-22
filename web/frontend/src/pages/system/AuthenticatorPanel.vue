<template>
  <section class="surface factor" aria-labelledby="factor-heading">
    <div>
      <h2 id="factor-heading">
        <ShieldCheck :size="18" />{{ t("mfa.title") }}
        <NTag v-if="status" size="small" :type="status.enabled ? 'success' : 'default'">
          {{ t(status.enabled ? "mfa.on" : "mfa.off") }}
        </NTag>
      </h2>
      <p>{{ description }}</p>
    </div>
    <NButton v-if="status" class="factor-open" secondary :type="status.enabled ? 'default' : 'primary'" @click="open = true">
      {{ t(status.enabled ? "mfa.disable" : "mfa.start") }}
    </NButton>
    <NButton v-else secondary :loading="loading" @click="refresh">{{ t("common.retry") }}</NButton>
  </section>
  <NModal :show="open" preset="card" :title="t(enabled ? 'mfa.disable' : 'mfa.start')"
    :style="{ width: 'min(470px, calc(100vw - 24px))' }" :mask-closable="false" :closable="!busy"
    :close-on-esc="!busy" @update:show="close">
    <form class="factor-form" @submit.prevent="submit">
      <template v-if="setup">
        <p>{{ t("mfa.scan") }}</p>
        <img class="qr" :src="setup.qrCode" :alt="t('mfa.qr')" />
        <details><summary>{{ t("mfa.manual") }}</summary><code>{{ setup.secret }}</code></details>
        <strong>{{ t("mfa.recoveryTitle") }}</strong>
        <p>{{ t("mfa.saveHint") }}</p>
        <pre class="codes">{{ setup.recoveryCodes.join("\n") }}</pre>
        <NCheckbox v-model:checked="saved">{{ t("mfa.saved") }}</NCheckbox>
      </template>
      <template v-else>
        <p>{{ t(enabled ? "mfa.disableHint" : "mfa.setupHint") }}</p>
        <label>{{ t("session.password") }}
          <NInput v-model:value="password" type="password" :input-props="{ autocomplete: 'current-password' }" :placeholder="t('session.password')" />
        </label>
      </template>
      <label v-if="setup || (enabled && !status?.recentRecovery)">
        {{ t(setup ? "mfa.code" : "mfa.either") }}
        <NInput v-model:value="code" :maxlength="setup ? 6 : 48" :placeholder="t(setup ? 'mfa.six' : 'mfa.either')"
          :input-props="{ autocomplete: 'one-time-code', inputmode: setup ? 'numeric' : 'text' }" />
      </label>
      <p v-if="error" role="alert">{{ error }}</p>
      <div class="buttons">
        <NButton :disabled="busy" @click="close">{{ t("common.cancel") }}</NButton>
        <NButton attr-type="submit" :type="enabled ? 'error' : 'primary'" :disabled="!valid" :loading="busy">
          {{ t(enabled ? "mfa.disable" : setup ? "mfa.activate" : "mfa.next") }}
        </NButton>
      </div>
    </form>
  </NModal>
</template>

<script setup lang="ts">
import { ShieldCheck } from "@lucide/vue";
import { NButton, NCheckbox, NInput, NModal, NTag, useMessage } from "naive-ui";
import { computed, onMounted, ref, shallowRef } from "vue";
import { useI18n } from "vue-i18n";
import { ApiError } from "@/services/api/client";
import { mfaApi } from "@/services/api/mfa";
import type { MFASetup, MFAStatus } from "@/types/api.generated";

const emit = defineEmits<{ changed: [] }>();
const { t } = useI18n();
const message = useMessage();
const status = ref<MFAStatus>();
const setup = shallowRef<MFASetup>();
const open = ref(false);
const saved = ref(false);
const loading = ref(false);
const busy = ref(false);
const password = ref("");
const code = ref("");
const error = ref("");
const enabled = computed(() => status.value?.enabled);
const description = computed(() => {
  if (!status.value) return loading.value ? "…" : t("mfa.unavailable");
  if (status.value.recentRecovery) return t("mfa.recovered");
  return enabled.value ? t("mfa.remaining", { count: status.value.recoveryRemaining }) : t("mfa.intro");
});
const valid = computed(() => setup.value ? saved.value && /^\d{6}$/.test(code.value)
  : !!password.value && (!enabled.value || status.value?.recentRecovery || !!code.value.trim()));

async function refresh() {
  loading.value = true;
  try {
    status.value = await mfaApi.status();
  } catch {
    status.value = undefined;
  } finally {
    loading.value = false;
  }
}
onMounted(refresh);

function close() {
  open.value = saved.value = false;
  setup.value = undefined;
  password.value = code.value = error.value = "";
}

async function submit() {
  if (!valid.value || busy.value) return;
  busy.value = true;
  error.value = "";
  try {
    if (!enabled.value && !setup.value) {
      setup.value = await mfaApi.setup(password.value);
      return;
    }
    if (enabled.value) await mfaApi.disable(password.value, code.value.trim());
    else await mfaApi.confirm(code.value);
    message.success(t(enabled.value ? "mfa.disabled" : "mfa.activated"));
    close();
    emit("changed");
    await refresh();
  } catch (cause) {
    if (cause instanceof ApiError && cause.status === 409) {
      close();
      message.warning(t("mfa.expired"));
      await refresh();
    } else if (cause instanceof ApiError && cause.status === 429) {
      error.value = t("session.limited");
    } else if (cause instanceof ApiError && cause.status === 403) {
      if (status.value?.recentRecovery) await refresh();
      error.value = t(setup.value ? "mfa.invalid" : "mfa.failed");
    } else {
      error.value = t("mfa.unavailable");
    }
  } finally {
    password.value = code.value = "";
    busy.value = false;
  }
}
</script>

<style scoped>
.factor, h2, .buttons { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
.factor { justify-content: space-between; padding: 16px 20px; margin-bottom: 16px; }
.factor > div { flex: 1 1 235px; }
h2 { margin: 0 0 6px; font-size: var(--tt-font-md, 15px); }
p { color: var(--tt-text-soft); line-height: 1.55; font-size: var(--tt-font-sm); margin: 0; }
.factor-form, label { display: grid; gap: 10px; min-width: 0; grid-template-columns: minmax(0, 1fr); }
.qr { width: min(200px, 100%); place-self: center; padding: 14px; background: white; box-sizing: border-box; }
summary { cursor: pointer; color: var(--tt-text-soft); }
code, .codes { font-family: var(--tt-font-mono); user-select: all; overflow-wrap: anywhere; white-space: pre-wrap; }
.codes { margin: 0; padding: 10px; background: var(--tt-surface-subtle); font-size: clamp(10px, 2.9vw, 13px); line-height: 1.55; }
.buttons { justify-content: flex-end; margin-top: 8px; }
[role="alert"] { color: var(--tt-danger); }
</style>
