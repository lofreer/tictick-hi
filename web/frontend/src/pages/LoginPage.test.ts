// Verify the second-step form without persisting passwords or OTPs.
import { flushPromises, mount } from "@vue/test-utils";
import { NMessageProvider } from "naive-ui";
import { defineComponent, h } from "vue";
import { describe, expect, it, vi } from "vitest";
import { i18n } from "@/i18n";
import LoginPage from "@/pages/LoginPage.vue";
import { ApiError } from "@/services/api/client";

const mocks = vi.hoisted(() => ({ login: vi.fn(), push: vi.fn() }));
vi.mock("@/stores/auth", () => ({ useAuthStore: () => ({ login: mocks.login }) }));
vi.mock("vue-router", () => ({
  RouterLink: "a",
  useRoute: () => ({ query: { redirect: "/research" } }),
  useRouter: () => ({ push: mocks.push }),
}));

describe("two-step login", () => {
  it.each([false, true])("waits for a valid second factor, recovery=%s", async (recovery) => {
    mocks.push.mockReset();
    mocks.login.mockReset()
      .mockRejectedValueOnce(new ApiError("required", 401, "mfa_required"))
      .mockRejectedValueOnce(new ApiError("invalid", 401, "mfa_invalid"))
      .mockResolvedValueOnce({});
    const page = mount(defineComponent({
      render: () => h(NMessageProvider, null, { default: () => h(LoginPage) }),
    }), { global: { plugins: [i18n] } });
    const submit = async () => {
      await page.get("form").trigger("submit");
      await flushPromises();
    };
    await page.get("input[type=password]").setValue("test-password");
    await submit();
    expect(page.find("input[type=password]").exists()).toBe(false);
    expect(mocks.push).not.toHaveBeenCalled();
    if (recovery) await page.get(".factor-links button:last-child").trigger("click");
    const field = page.get<HTMLInputElement>("input");
    await field.setValue("000000");
    await submit();
    expect(field.element.value).toBe("");
    expect(mocks.push).not.toHaveBeenCalled();
    const code = recovery ? "01234567-01234567-01234567-01234567" : "012345";
    await field.setValue(code);
    await submit();
    expect(mocks.login).toHaveBeenLastCalledWith("admin", "test-password", code);
    expect(mocks.push).toHaveBeenCalledWith(recovery ? "/system/sessions" : "/research");
    page.unmount();
  });
});
