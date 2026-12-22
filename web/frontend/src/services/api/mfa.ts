// Enrollment secrets are kept in the modal only, never in the global store.
import type { MFASetup, MFAStatus } from "@/types/api.generated";
import { apiClient } from "@/services/api/client";

export const mfaApi = {
  status: () => apiClient.get<MFAStatus>("/auth/mfa"),
  setup: (currentPassword: string) => apiClient.post<MFASetup>("/auth/mfa/setup", { currentPassword }),
  confirm: (code: string) => apiClient.post<{ status: string }>("/auth/mfa/confirm", { code }),
  disable: (currentPassword: string, code: string) => apiClient.post<{ status: string }>("/auth/mfa/disable", { currentPassword, code }),
};
