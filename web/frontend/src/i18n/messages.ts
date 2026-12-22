import { enMFA, zhMFA } from "@/i18n/messages.mfa";
import type { LocaleCode } from "@/types/app";

import { enUSSessionMessages, zhCNSessionMessages } from "@/i18n/messages.sessions";
import { enUSMessages } from "@/i18n/messages.en";
import { enUSResearchMessages } from "@/i18n/messages.research.en";
import { enUSStrategyMessages } from "@/i18n/messages.strategy.en";
import { zhCNResearchMessages } from "@/i18n/messages.research.zh";
import { zhCNStrategyMessages } from "@/i18n/messages.strategy.zh";
import { zhCNMessages } from "@/i18n/messages.zh";

export const messages: Record<LocaleCode, Record<string, string>> = {
  "zh-CN": { ...zhCNMessages, ...zhCNResearchMessages, ...zhCNStrategyMessages, ...zhCNSessionMessages, ...zhMFA },
  "en-US": { ...enUSMessages, ...enUSResearchMessages, ...enUSStrategyMessages, ...enUSSessionMessages, ...enMFA },
};
