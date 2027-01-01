import {
  ArrowLeftRight,
  CalendarClock,
  Download,
  History,
  Layers,
  SlidersHorizontal,
  Smartphone,
  Wallet
} from "@lucide/svelte";
import type { SettingsTab } from "@/lib/types";

export const SETTINGS_TABS = [
  { id: "general", label: "通用设置", icon: SlidersHorizontal },
  { id: "categories", label: "分类管理", icon: Layers },
  { id: "accounts", label: "账户管理", icon: Wallet },
  { id: "recurring", label: "自动记账", icon: CalendarClock },
  { id: "offramp", label: "出金设置", icon: ArrowLeftRight },
  { id: "shortcuts", label: "快捷指令", icon: Smartphone },
  { id: "logs", label: "操作日志", icon: History },
  { id: "export", label: "数据导出", icon: Download }
] as const satisfies readonly { id: SettingsTab; label: string; icon: typeof SlidersHorizontal }[];
