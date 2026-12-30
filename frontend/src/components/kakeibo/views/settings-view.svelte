<script lang="ts">
  import {
    CalendarClock,
    CalendarDays,
    Check,
    ChevronDown,
    Copy,
    Database,
    Download,
    FileJson,
    FileSpreadsheet,
    Globe,
    History,
    KeyRound,
    Layers,
    LogOut,
    Plane,
    Plus,
    RefreshCw,
    ShieldAlert,
    SlidersHorizontal,
    Smartphone,
    Tag,
    Trash2,
    Wallet
  } from "@lucide/svelte";

  import ErrorPanel from "@/components/error-panel.svelte";
  import SettingsEntry from "@/components/kakeibo/settings-entry.svelte";
  import OperationLogsPanel from "@/components/kakeibo/views/operation-logs-panel.svelte";
  import RecurringRulesPanel from "@/components/kakeibo/views/recurring-rules-panel.svelte";
  import { Badge } from "@/components/ui/badge";
  import { Button, buttonVariants } from "@/components/ui/button";
  import ConfirmDialog from "@/components/ui/confirm-dialog.svelte";
  import {
    Dialog,
    DialogBody,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle
  } from "@/components/ui/dialog";
  import { Input } from "@/components/ui/input";
  import { Select, SelectContent, SelectItem, SelectTrigger } from "@/components/ui/select";
  import Spinner from "@/components/ui/spinner.svelte";
  import Switch from "@/components/ui/switch.svelte";
  import {
    createAccount,
    createAPIToken,
    createCategory,
    deleteAccount,
    deleteAPIToken,
    deleteCategory,
    downloadFullBackupJSON,
    downloadTransactionsCSV,
    fetchAPITokens,
    reorderAccounts,
    reorderCategories,
    revokeAPIToken,
    updateAccount,
    updateCategory,
    updateSettings
  } from "@/lib/api";
  import { APP_VERSION } from "@/lib/app-version";
  import { CURRENCY_OPTIONS } from "@/lib/entry";
  import {
    calculateAccountFeeCents,
    feeRateToPercentInput,
    formatCentsToDecimal,
    formatCNY,
    formatFullDateTime,
    ledgerToday,
    parseDecimalToCents,
    parseFeeRateToScaled
  } from "@/lib/format";
  import { usePWA } from "@/lib/pwa";
  import { THEME_LABELS, useTheme, type ThemePreference } from "@/lib/theme";
  import { emitToast } from "@/lib/toast";
  import { getCachedAPITokens, setCachedAPITokens } from "@/lib/view-cache";
  import type {
    Account,
    APIToken,
    AuthVerifyResponse,
    Category,
    CreatedAPIToken,
    Direction,
    LedgerSettings,
    SettingsTab
  } from "@/lib/types";
  import { cn } from "@/lib/utils";

  const SWATCH_LABELS: Record<string, string> = {
    "var(--chart-swatch-1)": "海图洋红",
    "var(--chart-swatch-2)": "青石蓝",
    "var(--chart-swatch-3)": "松针绿",
    "var(--chart-swatch-4)": "赭黄",
    "var(--chart-swatch-5)": "铁锈红",
    "var(--chart-swatch-6)": "深海青",
    "var(--chart-swatch-7)": "苔绿",
    "var(--chart-swatch-8)": "铅灰墨"
  };

  const COLOR_SWATCHES = Object.keys(SWATCH_LABELS);
  const THEME_OPTIONS: ThemePreference[] = ["system", "light", "dark"];

  let {
    activeTab = $bindable<SettingsTab>("general"),
    settings,
    categories,
    accounts,
    availableYears = [],
    refreshSignal = 0,
    meta,
    authRequired = false,
    onSignOut,
    onBootstrapChanged
  }: {
    activeTab?: SettingsTab;
    settings: LedgerSettings;
    categories: Category[];
    accounts: Account[];
    availableYears?: number[];
    refreshSignal?: number;
    meta?: AuthVerifyResponse;
    authRequired?: boolean;
    onSignOut?: () => void;
    onBootstrapChanged: () => Promise<void> | void;
  } = $props();

  // --- Layout Orientation State ---
  let isDesktopNav = $state(
    typeof window !== "undefined" && window.matchMedia
      ? window.matchMedia("(min-width: 48rem)").matches
      : true
  );

  $effect(() => {
    if (typeof window === "undefined" || !window.matchMedia) return;
    const mq = window.matchMedia("(min-width: 48rem)");
    isDesktopNav = mq.matches;
    const onChange = (event: MediaQueryListEvent) => {
      isDesktopNav = event.matches;
    };
    mq.addEventListener("change", onChange);
    return () => mq.removeEventListener("change", onChange);
  });

  $effect(() => {
    const id = `settings-tab-${activeTab}`;
    if (isDesktopNav || typeof document === "undefined") return;
    document.getElementById(id)?.scrollIntoView({ inline: "nearest", block: "nearest" });
  });

  // --- General, Appearance & System State ---
  const pwa = usePWA();
  const theme = useTheme();
  let bookName = $state("");
  let defaultTripCategoryId = $state<string>("none");
  let savingGeneral = $state(false);
  let installingPwa = $state(false);

  const initialTripCategoryId = $derived(
    settings.defaultTripCategoryId ? String(settings.defaultTripCategoryId) : "none"
  );

  const generalDirty = $derived(
    bookName.trim() !== settings.bookName || defaultTripCategoryId !== initialTripCategoryId
  );

  const pwaSwStatusLabel = $derived.by(() => {
    switch (pwa.swStatus) {
      case "ready":
        return "已启用";
      case "registering":
        return "注册中";
      case "dev":
        return "开发模式未启用";
      case "insecure":
        return "需 HTTPS 或 localhost";
      case "error":
        return "注册失败";
      default:
        return "当前浏览器不支持";
    }
  });

  const pwaModeDescription = $derived.by(() => {
    if (pwa.standalone) {
      return "已作为独立应用运行，支持长按图标快速「记一笔」。";
    }
    if (pwa.canInstall) {
      return "可安装到桌面或主屏幕全屏运行，支持长按图标快速「记一笔」。";
    }
    if (pwa.isIOS) {
      return "在 iOS Safari 中点击底部「分享」，选择「添加到主屏幕」即可独立运行。";
    }
    if (!pwa.secureContext) {
      return "通过 HTTPS 反向代理或本机 localhost 访问后，浏览器将自动启用应用安装。";
    }
    return "可在浏览器地址栏右侧点击安装图标，或在浏览器菜单中选择「安装应用」。";
  });

  const databaseTypeLabel = $derived.by(() => {
    const raw = meta?.databaseType?.trim();
    if (!raw || raw.toLowerCase() === "postgres" || raw.toLowerCase() === "postgresql") {
      return "PostgreSQL";
    }
    return raw;
  });

  const timezoneLabel = $derived(meta?.timezone?.trim() || "Asia/Shanghai");
  const appVersionLabel = $derived(`v${meta?.version ?? APP_VERSION}`);

  async function handleInstallPwa() {
    installingPwa = true;
    try {
      const outcome = await pwa.promptInstall();
      if (outcome === "accepted") {
        emitToast({ level: "success", message: "正在将家计簿安装到设备" });
      }
    } finally {
      installingPwa = false;
    }
  }

  async function handleCheckPwaUpdate() {
    const found = await pwa.checkForUpdate();
    if (found) {
      emitToast({ level: "info", message: "发现新版本，可点击「更新至最新版本」刷新" });
    } else {
      emitToast({ level: "success", message: "当前已是最新版本" });
    }
  }

  $effect(() => {
    bookName = settings.bookName;
    defaultTripCategoryId = settings.defaultTripCategoryId
      ? String(settings.defaultTripCategoryId)
      : "none";
  });

  function resetGeneral() {
    bookName = settings.bookName;
    defaultTripCategoryId = initialTripCategoryId;
  }

  // --- Category Management State ---
  let catDialogOpen = $state(false);
  let editingCat = $state<Category | null>(null);
  let catDirection = $state<Direction>("expense");
  let catName = $state("");
  let catEmoji = $state("");
  let catColor = $state(COLOR_SWATCHES[0]);
  const isPresetColor = $derived(COLOR_SWATCHES.includes(catColor));
  const invalidColor = $derived(Boolean(catColor.trim()) && !CSS.supports("color", catColor.trim()));
  let catSaving = $state(false);
  let catDeleting = $state<Category | null>(null);
  let catDeleteOpen = $state(false);
  let catDeleteBusy = $state(false);
  let catReorderBusy = $state(false);

  const expenseCategories = $derived(
    categories.filter((c) => c.direction === "expense").sort((a, b) => a.sortOrder - b.sortOrder)
  );
  const incomeCategories = $derived(
    categories.filter((c) => c.direction === "income").sort((a, b) => a.sortOrder - b.sortOrder)
  );
  const activeExpenseCategories = $derived(expenseCategories.filter((c) => c.isActive));
  const activeIncomeCount = $derived(incomeCategories.filter((c) => c.isActive).length);

  // --- Account Management State ---
  let accDialogOpen = $state(false);
  let editingAcc = $state<Account | null>(null);
  let accName = $state("");
  let accCurrency = $state("CNY");
  let accFeeEnabled = $state(false);
  let accFeeRatePct = $state("");
  let accFeeThresholdCny = $state("");
  let accFormError = $state<string | null>(null);
  let accSaving = $state(false);
  let accDeleting = $state<Account | null>(null);
  let accDeleteOpen = $state(false);
  let accDeleteBusy = $state(false);
  let accReorderBusy = $state(false);

  const accFeePreview = $derived.by(() => {
    if (!accFeeEnabled) return null;
    const rateScaled = parseFeeRateToScaled(accFeeRatePct.trim() ? `${accFeeRatePct.trim()}%` : "");
    if (!rateScaled || rateScaled <= 0) return null;
    const thresholdCents = accFeeThresholdCny.trim()
      ? parseDecimalToCents(accFeeThresholdCny.trim())
      : 0;
    if (thresholdCents === null || thresholdCents < 0) return null;
    // Choose a clean sample principal above threshold (e.g. ¥300 for ¥200 threshold, ¥100 for ¥0).
    const sampleActual = thresholdCents > 0
      ? Math.ceil((thresholdCents + 10_000) / 10_000) * 10_000
      : 10_000;
    const scale = 1_000_000n;
    const rawFee = (2n * BigInt(sampleActual) * BigInt(rateScaled) + scale) / (2n * scale);
    const sampleTotal = sampleActual + Number(rawFee);
    const { feeCents, actualCents } = calculateAccountFeeCents(sampleTotal, {
      feeEnabled: true,
      feeRate: `${accFeeRatePct.trim()}%`,
      feeThresholdCny: formatCentsToDecimal(thresholdCents)
    });
    if (feeCents <= 0) return null;
    return {
      total: formatCNY(formatCentsToDecimal(sampleTotal)),
      actual: formatCNY(formatCentsToDecimal(actualCents)),
      fee: formatCNY(formatCentsToDecimal(feeCents))
    };
  });

  const sortedAccounts = $derived([...accounts].sort((a, b) => a.sortOrder - b.sortOrder));
  const activeAccountCount = $derived(accounts.filter((a) => a.isActive).length);

  // --- API Tokens State ---
  const initialTokens = getCachedAPITokens();
  let tokens = $state<APIToken[]>(initialTokens ?? []);
  let tokensLoading = $state(false);
  let tokensError = $state<string | null>(null);
  let tokensRequestSeq = 0;
  let newTokenName = $state("");
  let creatingToken = $state(false);
  let justCreatedToken = $state<CreatedAPIToken | null>(null);
  let revokingToken = $state<APIToken | null>(null);
  let revokeConfirmOpen = $state(false);
  let revokeBusy = $state(false);
  let deletingToken = $state<APIToken | null>(null);
  let deleteTokenConfirmOpen = $state(false);
  let deleteTokenBusy = $state(false);
  let copiedKey = $state<string | null>(null);

  // --- Export State ---
  let exportYear = $state<string>(String(ledgerToday().year));
  let exportingCSV = $state(false);
  let exportingJSON = $state(false);

  const exportYearOptions = $derived.by(() => {
    const set = new Set<number>([ledgerToday().year, ...availableYears]);
    return [...set].sort((a, b) => b - a);
  });

  const apiOrigin = $derived(
    typeof window !== "undefined" ? window.location.origin : "https://your-kakeibo-host"
  );

  const sampleToken = $derived(justCreatedToken?.token ?? "<YOUR_SHORTCUT_TOKEN>");

  const SHORTCUT_DOWNLOADS = [
    {
      id: "auto-record",
      title: "自动记账",
      href: "/shortcuts/kakeibo-auto-record.shortcut",
      download: "Kakeibo自动记账.shortcut",
      description: "截屏识别金额与日期，自动同步最新分类/账户与外币设置，旅行支出自动归入旅行。"
    },
    {
      id: "trip-control",
      title: "旅行模式控制",
      href: "/shortcuts/kakeibo-trip-control.shortcut",
      download: "Kakeibo旅行模式控制.shortcut",
      description: "开始、查看或结束当前旅行并结账入主账。"
    }
  ] as const;

  const ingestCurlCommand = $derived(
    `curl -X POST "${apiOrigin}/api/v1/ingest/transaction" \\\n` +
      `  -H "Authorization: Bearer ${sampleToken}" \\\n` +
      `  -H "Content-Type: application/json" \\\n` +
      `  -d '{"category":"餐饮","amount":"45.5","account":"微信","note":"午餐","isTrip":"auto"}'`
  );

  async function loadTokens() {
    const seq = ++tokensRequestSeq;
    tokensError = null;
    const cached = getCachedAPITokens();
    if (cached !== null) {
      tokens = cached;
      tokensLoading = false;
    } else {
      tokensLoading = true;
    }
    try {
      const next = await fetchAPITokens();
      if (seq !== tokensRequestSeq) return;
      setCachedAPITokens(next);
      tokens = next;
    } catch (err) {
      if (seq !== tokensRequestSeq) return;
      tokensError = err instanceof Error ? err.message : "请稍后重试。";
    } finally {
      if (seq === tokensRequestSeq) {
        tokensLoading = false;
      }
    }
  }

  $effect(() => {
    if (activeTab === "shortcuts") {
      void loadTokens();
    }
  });

  async function copyText(key: string, text: string) {
    try {
      await navigator.clipboard.writeText(text);
      copiedKey = key;
      emitToast({ level: "success", message: "已复制到剪贴板" });
      window.setTimeout(() => {
        if (copiedKey === key) copiedKey = null;
      }, 1800);
    } catch {
      emitToast({ level: "error", message: "复制失败，请手动选中复制" });
    }
  }

  // --- General handlers ---
  async function handleSaveGeneral(event: SubmitEvent) {
    event.preventDefault();
    if (!bookName.trim()) {
      emitToast({ level: "error", message: "账本名称不能为空" });
      return;
    }
    savingGeneral = true;
    try {
      await updateSettings({
        bookName: bookName.trim(),
        baseCurrency: settings.baseCurrency || "CNY",
        defaultTripCategoryId: defaultTripCategoryId === "none" ? null : Number(defaultTripCategoryId)
      });
      await onBootstrapChanged();
      emitToast({ level: "success", message: "账本基础配置已保存" });
    } catch (err) {
      emitToast({
        level: "error",
        message: err instanceof Error ? err.message : "保存失败"
      });
    } finally {
      savingGeneral = false;
    }
  }

  // --- Category handlers ---
  function openCreateCategory(dir: Direction) {
    editingCat = null;
    catDirection = dir;
    catName = "";
    catEmoji = "";
    catColor = COLOR_SWATCHES[0];
    catDialogOpen = true;
  }

  function openEditCategory(cat: Category) {
    editingCat = cat;
    catDirection = cat.direction;
    catName = cat.name;
    catEmoji = cat.emoji;
    catColor = cat.color || COLOR_SWATCHES[0];
    catDialogOpen = true;
  }

  async function handleSaveCategory(event: SubmitEvent) {
    event.preventDefault();
    if (!catName.trim()) {
      emitToast({ level: "error", message: "请输入分类名称" });
      return;
    }
    if (invalidColor) return;
    catSaving = true;
    try {
      if (editingCat) {
        await updateCategory(editingCat.id, {
          name: catName.trim(),
          emoji: catEmoji.trim(),
          color: catColor.trim()
        });
        emitToast({ level: "success", message: "分类已更新" });
      } else {
        await createCategory({
          direction: catDirection,
          name: catName.trim(),
          emoji: catEmoji.trim(),
          color: catColor.trim()
        });
        emitToast({ level: "success", message: "分类已创建" });
      }
      catDialogOpen = false;
      await onBootstrapChanged();
    } catch (err) {
      emitToast({
        level: "error",
        message: err instanceof Error ? err.message : "保存分类失败"
      });
    } finally {
      catSaving = false;
    }
  }

  async function toggleCategoryActive(cat: Category, next: boolean) {
    try {
      const { pausedRecurringRules } = await updateCategory(cat.id, { isActive: next });
      await onBootstrapChanged();
      emitToast({
        level: "success",
        message: next
          ? `已启用「${cat.name}」`
          : `已停用「${cat.name}」` + (pausedRecurringRules ? `，已暂停 ${pausedRecurringRules} 条自动记账规则` : "")
      });
    } catch (err) {
      emitToast({
        level: "error",
        message: err instanceof Error ? err.message : "更新状态失败"
      });
    }
  }

  async function moveCategory(list: Category[], index: number, delta: -1 | 1) {
    const target = index + delta;
    if (target < 0 || target >= list.length || catReorderBusy) return;
    const reordered = [...list];
    const [moved] = reordered.splice(index, 1);
    reordered.splice(target, 0, moved);
    catReorderBusy = true;
    try {
      await reorderCategories(
        moved.direction,
        reordered.map((item) => item.id)
      );
      await onBootstrapChanged();
    } catch (err) {
      emitToast({
        level: "error",
        message: err instanceof Error ? err.message : "调整排序失败"
      });
    } finally {
      catReorderBusy = false;
    }
  }

  async function confirmDeleteCategory() {
    if (!catDeleting) return;
    catDeleteBusy = true;
    try {
      await deleteCategory(catDeleting.id);
      catDeleteOpen = false;
      catDeleting = null;
      await onBootstrapChanged();
      emitToast({ level: "success", message: "分类已删除" });
    } catch (err) {
      emitToast({
        level: "error",
        message: err instanceof Error ? err.message : "删除分类失败（若已有流水引用请改用停用）"
      });
    } finally {
      catDeleteBusy = false;
    }
  }

  // --- Account handlers ---
  function openCreateAccount() {
    editingAcc = null;
    accName = "";
    accCurrency = "CNY";
    accFeeEnabled = false;
    accFeeRatePct = "";
    accFeeThresholdCny = "";
    accFormError = null;
    accDialogOpen = true;
  }

  function openEditAccount(acc: Account) {
    editingAcc = acc;
    accName = acc.name;
    accCurrency = acc.defaultCurrency || "CNY";
    accFeeEnabled = Boolean(acc.feeEnabled);
    accFeeRatePct = feeRateToPercentInput(acc.feeRate);
    const thresholdCents = parseDecimalToCents(acc.feeThresholdCny ?? "0") ?? 0;
    accFeeThresholdCny = thresholdCents > 0
      ? (thresholdCents % 100 === 0 ? String(thresholdCents / 100) : acc.feeThresholdCny)
      : "";
    accFormError = null;
    accDialogOpen = true;
  }

  async function handleSaveAccount(event: SubmitEvent) {
    event.preventDefault();
    accFormError = null;
    if (!accName.trim()) {
      accFormError = "请输入账户名称。";
      return;
    }

    const rateInput = accFeeRatePct.trim();
    const rateScaled = rateInput ? parseFeeRateToScaled(`${rateInput}%`) : 0;
    if (accFeeEnabled) {
      if (rateScaled === null || rateScaled <= 0) {
        accFormError = "手续费比例须大于 0% 且小于 100%（最多 4 位小数）。";
        return;
      }
    } else if (rateInput && rateScaled === null) {
      accFormError = "手续费比例格式无效。";
      return;
    }

    const thresholdInput = accFeeThresholdCny.trim();
    const thresholdCents = thresholdInput ? parseDecimalToCents(thresholdInput) : 0;
    if (thresholdCents === null || thresholdCents < 0) {
      accFormError = "起收阈值须为非负数字（最多保留两位小数）。";
      return;
    }

    const feePayload = {
      feeEnabled: accFeeEnabled,
      feeRate: rateInput ? `${rateInput}%` : "0",
      feeThresholdCny: formatCentsToDecimal(thresholdCents)
    };

    accSaving = true;
    try {
      if (editingAcc) {
        await updateAccount(editingAcc.id, {
          name: accName.trim(),
          defaultCurrency: accCurrency,
          ...feePayload
        });
        emitToast({ level: "success", message: "账户已更新" });
      } else {
        await createAccount({
          name: accName.trim(),
          defaultCurrency: accCurrency,
          ...feePayload
        });
        emitToast({ level: "success", message: "账户已创建" });
      }
      accDialogOpen = false;
      await onBootstrapChanged();
    } catch (err) {
      accFormError = err instanceof Error ? err.message : "保存账户失败";
    } finally {
      accSaving = false;
    }
  }

  async function toggleAccountActive(acc: Account, next: boolean) {
    try {
      const { pausedRecurringRules } = await updateAccount(acc.id, { isActive: next });
      await onBootstrapChanged();
      emitToast({
        level: "success",
        message: next
          ? `已启用账户「${acc.name}」`
          : `已停用账户「${acc.name}」` + (pausedRecurringRules ? `，已暂停 ${pausedRecurringRules} 条自动记账规则` : "")
      });
    } catch (err) {
      emitToast({
        level: "error",
        message: err instanceof Error ? err.message : "更新账户状态失败"
      });
    }
  }

  async function moveAccount(index: number, delta: -1 | 1) {
    const target = index + delta;
    if (target < 0 || target >= sortedAccounts.length || accReorderBusy) return;
    const reordered = [...sortedAccounts];
    const [moved] = reordered.splice(index, 1);
    reordered.splice(target, 0, moved);
    accReorderBusy = true;
    try {
      await reorderAccounts(reordered.map((item) => item.id));
      await onBootstrapChanged();
    } catch (err) {
      emitToast({
        level: "error",
        message: err instanceof Error ? err.message : "调整排序失败"
      });
    } finally {
      accReorderBusy = false;
    }
  }

  async function confirmDeleteAccount() {
    if (!accDeleting) return;
    accDeleteBusy = true;
    try {
      await deleteAccount(accDeleting.id);
      accDeleteOpen = false;
      accDeleting = null;
      await onBootstrapChanged();
      emitToast({ level: "success", message: "账户已删除" });
    } catch (err) {
      emitToast({
        level: "error",
        message: err instanceof Error ? err.message : "删除账户失败（若已有流水引用请改用停用）"
      });
    } finally {
      accDeleteBusy = false;
    }
  }

  // --- API Token handlers ---
  async function handleCreateToken(event: SubmitEvent) {
    event.preventDefault();
    if (!newTokenName.trim()) {
      emitToast({ level: "error", message: "请输入 Token 名称" });
      return;
    }
    creatingToken = true;
    try {
      const created = await createAPIToken(newTokenName.trim());
      justCreatedToken = created;
      newTokenName = "";
      await loadTokens();
      emitToast({ level: "success", message: "快捷指令 Token 已生成，请立即复制保存" });
    } catch (err) {
      emitToast({
        level: "error",
        message: err instanceof Error ? err.message : "创建 Token 失败"
      });
    } finally {
      creatingToken = false;
    }
  }

  async function confirmRevokeToken() {
    if (!revokingToken) return;
    const targetId = revokingToken.id;
    revokeBusy = true;
    try {
      await revokeAPIToken(targetId);
      if (justCreatedToken?.item.id === targetId) {
        justCreatedToken = null;
      }
      revokeConfirmOpen = false;
      revokingToken = null;
      await loadTokens();
      emitToast({ level: "success", message: "API Token 已吊销" });
    } catch (err) {
      emitToast({
        level: "error",
        message: err instanceof Error ? err.message : "吊销 Token 失败"
      });
    } finally {
      revokeBusy = false;
    }
  }

  async function confirmDeleteToken() {
    if (!deletingToken) return;
    const targetId = deletingToken.id;
    deleteTokenBusy = true;
    try {
      await deleteAPIToken(targetId);
      if (justCreatedToken?.item.id === targetId) {
        justCreatedToken = null;
      }
      deleteTokenConfirmOpen = false;
      deletingToken = null;
      await loadTokens();
      emitToast({ level: "success", message: "API Token 已删除" });
    } catch (err) {
      emitToast({
        level: "error",
        message: err instanceof Error ? err.message : "删除 Token 失败"
      });
    } finally {
      deleteTokenBusy = false;
    }
  }

  // --- Export handlers ---
  async function handleExportCSV() {
    exportingCSV = true;
    try {
      const params = exportYear === "all" ? {} : { year: Number(exportYear) };
      const filename = await downloadTransactionsCSV(params);
      emitToast({ level: "success", message: `已下载 ${filename}` });
    } catch (err) {
      emitToast({
        level: "error",
        message: err instanceof Error ? err.message : "导出 CSV 失败"
      });
    } finally {
      exportingCSV = false;
    }
  }

  async function handleExportJSON() {
    exportingJSON = true;
    try {
      const filename = await downloadFullBackupJSON();
      emitToast({ level: "success", message: `已下载完整备份 ${filename}` });
    } catch (err) {
      emitToast({
        level: "error",
        message: err instanceof Error ? err.message : "导出 JSON 失败"
      });
    } finally {
      exportingJSON = false;
    }
  }

  const TABS = [
    { id: "general", label: "通用设置", icon: SlidersHorizontal },
    { id: "categories", label: "分类管理", icon: Layers },
    { id: "accounts", label: "账户管理", icon: Wallet },
    { id: "recurring", label: "自动记账", icon: CalendarClock },
    { id: "shortcuts", label: "快捷指令", icon: Smartphone },
    { id: "logs", label: "操作日志", icon: History },
    { id: "export", label: "数据导出", icon: Download }
  ] as const satisfies readonly { id: SettingsTab; label: string; icon: typeof SlidersHorizontal }[];

  function handleTabKey(event: KeyboardEvent, index: number) {
    let next: number;
    switch (event.key) {
      case "ArrowDown":
        if (!isDesktopNav) return;
        next = index + 1;
        break;
      case "ArrowUp":
        if (!isDesktopNav) return;
        next = index - 1;
        break;
      case "ArrowRight":
        if (isDesktopNav) return;
        next = index + 1;
        break;
      case "ArrowLeft":
        if (isDesktopNav) return;
        next = index - 1;
        break;
      case "Home":
        next = 0;
        break;
      case "End":
        next = TABS.length - 1;
        break;
      default:
        return;
    }
    event.preventDefault();
    activeTab = TABS[(next + TABS.length) % TABS.length].id;
    document.getElementById(`settings-tab-${activeTab}`)?.focus();
  }

  const selectedDefaultTripCatLabel = $derived.by(() => {
    if (defaultTripCategoryId === "none") return "不设置默认分类";
    const found = expenseCategories.find((c) => String(c.id) === defaultTripCategoryId);
    return found ? `${found.emoji}${found.name}${found.isActive ? "" : "（已停用）"}` : "请选择分类";
  });
</script>

<section class="space-y-5 sm:space-y-6">
  <header class="border-b border-border pb-3.5 sm:pb-5">
    <h1 class="text-xl sm:text-2xl">设置</h1>
  </header>

  <div class="flex flex-col gap-5 md:flex-row md:items-start md:gap-8 lg:gap-10">
    <!-- Left Navigation Sidebar (horizontal scroll strip on mobile, sticky rail on desktop) -->
    <div
      role="tablist"
      aria-label="设置分组"
      aria-orientation={isDesktopNav ? "vertical" : "horizontal"}
      class="flex shrink-0 items-center gap-1 overflow-x-auto pb-1 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden md:sticky md:top-20 md:w-48 md:flex-col md:items-stretch md:gap-1 md:overflow-visible md:pb-0 lg:w-56"
    >
      {#each TABS as tab, index (tab.id)}
        <button
          type="button"
          role="tab"
          id={`settings-tab-${tab.id}`}
          aria-controls="settings-panel"
          tabindex={activeTab === tab.id ? 0 : -1}
          onkeydown={(event) => handleTabKey(event, index)}
          aria-selected={activeTab === tab.id}
          onclick={() => (activeTab = tab.id)}
          class={cn(
            "ui-control surface-transition focus-ring-inset relative flex min-h-10 shrink-0 items-center gap-2.5 whitespace-nowrap rounded-pill border px-3.5 py-2 font-display text-sm md:w-full md:justify-start md:gap-3",
            activeTab === tab.id
              ? "border-border bg-sheet font-semibold text-foreground"
              : "border-transparent bg-transparent font-medium text-muted-foreground hover:bg-surface-subtle hover:text-foreground"
          )}
        >
          {#if activeTab === tab.id}
            <span
              aria-hidden="true"
              class="pointer-events-none absolute inset-x-3 bottom-0 h-[2px] rounded-pill bg-primary-signal md:inset-x-auto md:inset-y-2 md:bottom-auto md:left-0 md:h-auto md:w-[3px]"
            ></span>
          {/if}
          <tab.icon
            class={cn(
              "size-4 shrink-0",
              activeTab === tab.id ? "text-primary-signal" : "text-muted-foreground"
            )}
            aria-hidden="true"
          />
          <span>{tab.label}</span>
        </button>
      {/each}
    </div>

    <!-- Right Content Panel -->
    <div id="settings-panel" role="tabpanel" aria-labelledby={`settings-tab-${activeTab}`} class="min-w-0 flex-1">
      {#if activeTab === "general"}
        <div class="space-y-6 sm:space-y-7">
          <!-- Section: Ledger Config -->
          <section class="space-y-2.5">
            <h2 class="font-display text-base font-semibold text-foreground">账本</h2>
            <form onsubmit={handleSaveGeneral} class="almanac-sheet divide-y divide-border">
              <div class="flex flex-col gap-2.5 px-4 py-3.5 sm:flex-row sm:items-center sm:justify-between sm:gap-6 sm:px-5 sm:py-4">
                <label for="setting-book-name" class="min-w-0 font-display text-sm font-medium text-foreground">
                  账本名称
                </label>
                <div class="w-full shrink-0 sm:w-60">
                  <Input id="setting-book-name" bind:value={bookName} placeholder="我的账本" required />
                </div>
              </div>

              <div class="flex flex-col gap-2.5 px-4 py-3.5 sm:flex-row sm:items-center sm:justify-between sm:gap-6 sm:px-5 sm:py-4">
                <div class="min-w-0 space-y-0.5">
                  <span class="block font-display text-sm font-medium text-foreground">旅行结账默认分类</span>
                  <p class="font-body text-xs text-muted-foreground">
                    旅行结账时默认选中，可在入账前更改。
                  </p>
                </div>
                <div class="w-full shrink-0 sm:w-60">
                  <Select value={defaultTripCategoryId} onValueChange={(v) => (defaultTripCategoryId = v)}>
                    <SelectTrigger aria-label="选择旅行默认结账分类">
                      <span>{selectedDefaultTripCatLabel}</span>
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="none" label="不设置默认分类">不设置默认分类</SelectItem>
                      {#each activeExpenseCategories as cat (cat.id)}
                        <SelectItem value={String(cat.id)} label={`${cat.emoji}${cat.name}`}>
                          <span class="inline-flex items-center gap-1.5">
                            <span aria-hidden="true">{cat.emoji}</span>
                            <span>{cat.name}</span>
                          </span>
                        </SelectItem>
                      {/each}
                    </SelectContent>
                  </Select>
                </div>
              </div>

              <div class="flex flex-wrap items-center justify-between gap-3 px-4 py-3.5 sm:px-5 sm:py-4">
                <div class="min-w-0 space-y-0.5">
                  <span class="block font-display text-sm font-medium text-foreground">记账起始</span>
                  <p class="font-body text-xs text-muted-foreground">
                    自动取主账和旅行明细中最早一笔记录的日期。
                  </p>
                </div>
                <div class="flex shrink-0 items-center gap-2">
                  <span class="inline-flex items-center gap-1.5 rounded-pill border border-border bg-surface-subtle px-2.5 py-1 font-mono text-xs text-muted-foreground">
                    <CalendarDays class="size-3.5 shrink-0" aria-hidden="true" />
                    <span class="num">{settings.trackingStartDate || "—"}</span>
                  </span>
                  <span class="inline-flex items-center rounded-pill border border-border bg-surface-subtle px-2.5 py-1 font-mono text-xs text-muted-foreground">
                    {settings.baseCurrency || "CNY"}
                  </span>
                </div>
              </div>

              <div class="flex flex-wrap items-center justify-between gap-3 bg-surface-subtle/50 px-4 py-3 sm:px-5">
                <p class="font-body text-xs text-muted-foreground">
                  {#if generalDirty}
                    <span class="font-medium text-primary-signal">有未保存的更改</span>
                  {:else}
                    已启用 <span class="num text-foreground">{activeExpenseCategories.length + activeIncomeCount}</span> / <span class="num">{categories.length}</span> 个分类，<span class="num text-foreground">{activeAccountCount}</span> / <span class="num">{accounts.length}</span> 个账户
                  {/if}
                </p>
                <div class="flex items-center gap-2">
                  {#if generalDirty}
                    <Button type="button" variant="ghost" size="sm" disabled={savingGeneral} onclick={resetGeneral}>
                      重置
                    </Button>
                  {/if}
                  <Button type="submit" size="sm" disabled={savingGeneral || !generalDirty}>
                    {#if savingGeneral}
                      <Spinner class="size-3.5" />
                    {/if}
                    <span>保存配置</span>
                  </Button>
                </div>
              </div>
            </form>
          </section>

          <!-- Section: Appearance -->
          <section class="space-y-2.5">
            <h2 class="font-display text-base font-semibold text-foreground">外观</h2>
            <div class="almanac-sheet divide-y divide-border">
              <div class="flex flex-col gap-2.5 px-4 py-3.5 sm:flex-row sm:items-center sm:justify-between sm:gap-6 sm:px-5 sm:py-4">
                <span class="min-w-0 font-display text-sm font-medium text-foreground">主题</span>
                <div class="w-full shrink-0 sm:w-60">
                  <Select
                    value={theme.theme}
                    onValueChange={(v) => theme.setTheme(v as ThemePreference)}
                  >
                    <SelectTrigger aria-label="选择外观主题">
                      <span>{THEME_LABELS[theme.theme]}</span>
                    </SelectTrigger>
                    <SelectContent>
                      {#each THEME_OPTIONS as pref (pref)}
                        <SelectItem value={pref} label={THEME_LABELS[pref]}>
                          {THEME_LABELS[pref]}
                        </SelectItem>
                      {/each}
                    </SelectContent>
                  </Select>
                </div>
              </div>
            </div>
          </section>

          <!-- Section: PWA -->
          <section class="space-y-2.5">
            <h2 class="font-display text-base font-semibold text-foreground">应用（PWA）</h2>
            <div class="almanac-sheet divide-y divide-border">
              <div class="flex flex-col gap-2.5 px-4 py-3.5 sm:flex-row sm:items-center sm:justify-between sm:gap-6 sm:px-5 sm:py-4">
                <div class="min-w-0 space-y-0.5">
                  <span class="block font-display text-sm font-medium text-foreground">运行模式</span>
                  <p class="font-body text-xs leading-relaxed text-muted-foreground">
                    {pwaModeDescription}
                  </p>
                </div>
                <div class="flex shrink-0 flex-wrap items-center gap-2">
                  <Badge variant={pwa.standalone ? "success" : "secondary"} class="px-2.5 py-1">
                    {pwa.standalone ? "独立应用" : "浏览器标签页"}
                  </Badge>
                  {#if pwa.canInstall && !pwa.standalone}
                    <Button
                      type="button"
                      variant="outline"
                      size="sm"
                      disabled={installingPwa}
                      onclick={handleInstallPwa}
                    >
                      <Smartphone class="size-3.5 shrink-0" aria-hidden="true" />
                      <span>{installingPwa ? "正在打开安装…" : "安装到设备"}</span>
                    </Button>
                  {/if}
                </div>
              </div>

              <div class="flex flex-col gap-2.5 px-4 py-3.5 sm:flex-row sm:items-center sm:justify-between sm:gap-6 sm:px-5 sm:py-4">
                <div class="min-w-0 space-y-0.5">
                  <span class="block font-display text-sm font-medium text-foreground">离线应用壳</span>
                  <p class="font-body text-xs text-muted-foreground">
                    仅缓存静态资源，所有账目 API 请求始终直连服务端。
                  </p>
                </div>
                <div class="flex shrink-0 flex-wrap items-center gap-2">
                  <Badge variant={pwa.swStatus === "ready" ? "success" : "secondary"} class="px-2.5 py-1">
                    {pwaSwStatusLabel}
                  </Badge>
                  {#if pwa.updateAvailable}
                    <Button
                      type="button"
                      variant="outline"
                      size="sm"
                      disabled={pwa.applyingUpdate}
                      onclick={pwa.applyUpdate}
                    >
                      <RefreshCw class="size-3.5 shrink-0" aria-hidden="true" />
                      <span>{pwa.applyingUpdate ? "正在更新…" : "更新至最新版本"}</span>
                    </Button>
                  {:else if pwa.swStatus === "ready"}
                    <Button
                      type="button"
                      variant="outline"
                      size="sm"
                      disabled={pwa.checkingUpdate}
                      onclick={handleCheckPwaUpdate}
                    >
                      <RefreshCw class={cn("size-3.5 shrink-0", pwa.checkingUpdate && "animate-spin")} aria-hidden="true" />
                      <span>{pwa.checkingUpdate ? "正在检查…" : "检查更新"}</span>
                    </Button>
                  {/if}
                </div>
              </div>

              <div class="flex items-center justify-between gap-4 px-4 py-3.5 sm:px-5 sm:py-4">
                <span class="min-w-0 font-display text-sm font-medium text-foreground">网络连接</span>
                <Badge variant={pwa.online ? "success" : "warning"} class="shrink-0 px-2.5 py-1">
                  {pwa.online ? "在线" : "离线"}
                </Badge>
              </div>
            </div>
          </section>

          <!-- Section: System -->
          <section class="space-y-2.5">
            <h2 class="font-display text-base font-semibold text-foreground">系统</h2>
            <div class="almanac-sheet divide-y divide-border">
              <div class="flex items-center justify-between gap-4 px-4 py-3.5 sm:px-5 sm:py-4">
                <span class="min-w-0 font-display text-sm font-medium text-foreground">数据库类型</span>
                <span class="inline-flex shrink-0 items-center gap-1.5 rounded-pill border border-border bg-surface-subtle px-2.5 py-1 font-mono text-xs text-muted-foreground">
                  <Database class="size-3.5 shrink-0" aria-hidden="true" />
                  <span>{databaseTypeLabel}</span>
                </span>
              </div>

              <div class="flex items-center justify-between gap-4 px-4 py-3.5 sm:px-5 sm:py-4">
                <span class="min-w-0 font-display text-sm font-medium text-foreground">账本时区</span>
                <span class="inline-flex shrink-0 items-center gap-1.5 rounded-pill border border-border bg-surface-subtle px-2.5 py-1 font-mono text-xs text-muted-foreground">
                  <Globe class="size-3.5 shrink-0" aria-hidden="true" />
                  <span>{timezoneLabel}</span>
                </span>
              </div>

              <div class="flex items-center justify-between gap-4 px-4 py-3.5 sm:px-5 sm:py-4">
                <span class="min-w-0 font-display text-sm font-medium text-foreground">Kakeibo</span>
                <span class="inline-flex shrink-0 items-center gap-1.5 rounded-pill border border-border bg-surface-subtle px-2.5 py-1 font-mono text-xs text-muted-foreground">
                  <Tag class="size-3.5 shrink-0" aria-hidden="true" />
                  <span class="num">{appVersionLabel}</span>
                </span>
              </div>

              {#if authRequired && onSignOut}
                <div class="flex items-center justify-between gap-4 px-4 py-3.5 sm:px-5 sm:py-4">
                  <span class="min-w-0 font-display text-sm font-medium text-foreground">当前会话</span>
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    onclick={onSignOut}
                    class="shrink-0 border-destructive-border text-destructive-muted hover:bg-destructive-soft hover:text-destructive-muted"
                  >
                    <LogOut class="size-3.5 shrink-0" aria-hidden="true" />
                    <span>退出登录</span>
                  </Button>
                </div>
              {/if}
            </div>
          </section>
        </div>

      <!-- Tab 2: Categories -->
      {:else if activeTab === "categories"}
        <div class="space-y-6 sm:space-y-7">
          {#each [
            { dir: "expense" as Direction, title: "支出分类", list: expenseCategories },
            { dir: "income" as Direction, title: "收入分类", list: incomeCategories }
          ] as section (section.dir)}
            <section class="space-y-2.5">
              <div class="flex items-center justify-between gap-3">
                <div class="flex items-baseline gap-2">
                  <h2 class="font-display text-base font-semibold text-foreground">{section.title}</h2>
                  <span class="num font-mono text-xs text-muted-foreground">{section.list.length}</span>
                </div>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  aria-label={`新增${section.title}`}
                  onclick={() => openCreateCategory(section.dir)}
                >
                  <Plus class="size-3.5" aria-hidden="true" />
                  <span>新增</span>
                </Button>
              </div>

              <div class="almanac-sheet divide-y divide-border overflow-hidden">
                {#each section.list as cat, idx (cat.id)}
                  <SettingsEntry
                    item={cat}
                    index={idx}
                    count={section.list.length}
                    reordering={catReorderBusy}
                    onMove={(delta) => moveCategory(section.list, idx, delta)}
                    onToggle={(value) => toggleCategoryActive(cat, value)}
                    onEdit={() => openEditCategory(cat)}
                    onDelete={() => {
                      catDeleting = cat;
                      catDeleteOpen = true;
                    }}
                  />
                {:else}
                  <p class="px-4 py-6 text-center text-sm text-muted-foreground">暂无{section.title}</p>
                {/each}
              </div>
            </section>
          {/each}
        </div>

      <!-- Tab 3: Accounts -->
      {:else if activeTab === "accounts"}
        <section class="space-y-2.5">
          <div class="flex items-center justify-between gap-3">
            <div class="flex items-baseline gap-2">
              <h2 class="font-display text-base font-semibold text-foreground">支付账户</h2>
              <span class="num font-mono text-xs text-muted-foreground">{sortedAccounts.length}</span>
            </div>
            <Button type="button" size="sm" onclick={openCreateAccount}>
              <Plus class="size-3.5" aria-hidden="true" />
              <span>新增账户</span>
            </Button>
          </div>

          <div class="almanac-sheet divide-y divide-border overflow-hidden">
            {#each sortedAccounts as acc, idx (acc.id)}
              <SettingsEntry
                item={acc}
                index={idx}
                count={sortedAccounts.length}
                reordering={accReorderBusy}
                onMove={(delta) => moveAccount(idx, delta)}
                onToggle={(value) => toggleAccountActive(acc, value)}
                onEdit={() => openEditAccount(acc)}
                onDelete={() => {
                  accDeleting = acc;
                  accDeleteOpen = true;
                }}
              />
            {:else}
              <p class="px-4 py-6 text-center text-sm text-muted-foreground">暂无支付账户</p>
            {/each}
          </div>
        </section>

      <!-- Tab 4: Recurring Rules -->
      {:else if activeTab === "recurring"}
        <RecurringRulesPanel {categories} {accounts} />

      <!-- Tab 5: iOS Shortcuts & API Tokens -->
      {:else if activeTab === "shortcuts"}
        <div class="space-y-6 sm:space-y-7">
          <!-- Apple Shortcuts Downloads -->
          <section class="space-y-2.5">
            <div class="flex flex-wrap items-center justify-between gap-3">
              <div class="min-w-0 space-y-0.5">
                <h2 class="font-display text-base font-semibold text-foreground">Apple 快捷指令</h2>
                <p class="font-body text-xs text-muted-foreground">
                  首次运行时填写服务器地址和 Token。配置保存在 iCloud，更新指令后无需重填。
                </p>
              </div>
              <Button
                type="button"
                variant="outline"
                size="sm"
                title={apiOrigin}
                class="shrink-0"
                onclick={() => copyText("api-origin", apiOrigin)}
              >
                {#if copiedKey === "api-origin"}
                  <Check class="size-3.5" aria-hidden="true" />
                  <span>已复制地址</span>
                {:else}
                  <Copy class="size-3.5" aria-hidden="true" />
                  <span>复制服务器地址</span>
                {/if}
              </Button>
            </div>

            <div class="almanac-sheet divide-y divide-border overflow-hidden">
              {#each SHORTCUT_DOWNLOADS as sc (sc.id)}
                <div class="flex flex-col gap-3 px-4 py-3.5 sm:flex-row sm:items-center sm:justify-between sm:gap-6 sm:px-5 sm:py-4">
                  <div class="min-w-0 space-y-0.5">
                    <div class="flex items-center gap-2">
                      {#if sc.id === "trip-control"}
                        <Plane class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                      {:else}
                        <Smartphone class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                      {/if}
                      <h3 class="font-display text-sm font-medium text-foreground">{sc.title}</h3>
                    </div>
                    <p class="font-body text-xs leading-relaxed text-muted-foreground">{sc.description}</p>
                  </div>
                  <a
                    aria-label={`下载${sc.title}`}
                    href={sc.href}
                    download={sc.download}
                    class={cn(buttonVariants({ variant: "outline", size: "sm" }), "shrink-0 self-start no-underline sm:self-center")}
                  >
                    <Download class="size-3.5" aria-hidden="true" />
                    <span>下载</span>
                  </a>
                </div>
              {/each}
            </div>
          </section>

          <!-- API Tokens -->
          <section class="space-y-2.5">
            <div class="space-y-0.5">
              <div class="flex items-center gap-1.5">
                <KeyRound class="size-4 text-muted-foreground" aria-hidden="true" />
                <h2 class="font-display text-base font-semibold text-foreground">API Token</h2>
              </div>
              <p class="font-body text-xs text-muted-foreground">仅限快捷指令写入，可随时吊销或删除。</p>
            </div>

            <div class="almanac-sheet overflow-hidden">
              <form onsubmit={handleCreateToken} class="flex flex-col gap-2 border-b border-border bg-surface-subtle/40 px-4 py-3.5 sm:flex-row sm:items-center sm:px-5">
                <Input
                  type="text"
                  size="sm"
                  aria-label="Token 设备备注"
                  placeholder="设备备注，例如 iPhone"
                  bind:value={newTokenName}
                  class="sm:max-w-xs"
                />
                <Button type="submit" size="sm" disabled={creatingToken}>
                  {#if creatingToken}
                    <Spinner class="size-3.5" />
                  {:else}
                    <Plus class="size-3.5" aria-hidden="true" />
                  {/if}
                  <span>生成 Token</span>
                </Button>
              </form>

              {#if justCreatedToken}
                <div
                  role="status"
                  class="surface-status-warning space-y-2 border-b border-warning-border px-4 py-3.5 sm:px-5"
                >
                  <div class="flex items-center justify-between gap-2">
                    <span class="inline-flex items-center gap-1.5 font-display text-sm font-semibold">
                      <ShieldAlert class="size-4 shrink-0" aria-hidden="true" />
                      <span>仅展示一次，请立即复制</span>
                    </span>
                    <button
                      type="button"
                      class="focus-ring whitespace-nowrap font-display text-xs underline"
                      onclick={() => (justCreatedToken = null)}
                    >
                      关闭
                    </button>
                  </div>
                  <div class="flex flex-col gap-2 sm:flex-row sm:items-center">
                    <code class="block min-w-0 flex-1 break-all select-all border border-warning-border bg-sheet px-3 py-1.5 font-mono text-xs text-foreground">
                      {justCreatedToken.token}
                    </code>
                    <Button
                      type="button"
                      size="sm"
                      variant="outline"
                      onclick={() => justCreatedToken && copyText("new-token", justCreatedToken.token)}
                    >
                      {#if copiedKey === "new-token"}
                        <Check class="size-3.5" aria-hidden="true" />
                        <span>已复制</span>
                      {:else}
                        <Copy class="size-3.5" aria-hidden="true" />
                        <span>复制</span>
                      {/if}
                    </Button>
                  </div>
                </div>
              {/if}

              {#if tokensLoading && tokens.length === 0}
                <div class="flex items-center justify-center gap-2 py-6 font-body text-sm text-muted-foreground">
                  <Spinner class="size-4" />
                  <span>加载中…</span>
                </div>
              {:else if tokensError}
                <ErrorPanel embedded error={tokensError} title="加载 Token 列表失败" reset={loadTokens} />
              {:else if tokens.length === 0}
                <p class="py-6 text-center font-body text-sm text-muted-foreground">
                  暂无 Token，输入设备备注即可生成。
                </p>
              {:else}
                <div class="divide-y divide-border">
                  {#each tokens as tok (tok.id)}
                    <div class="flex flex-col gap-2 px-4 py-3 sm:flex-row sm:items-center sm:justify-between sm:px-5">
                      <div class="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1">
                        <span class="font-display text-sm font-medium text-foreground [overflow-wrap:anywhere]">{tok.name}</span>
                        <code class="bg-surface-subtle px-1.5 py-0.5 font-mono text-xs text-muted-foreground">
                          {tok.tokenPrefix}…
                        </code>
                        {#if tok.isActive}
                          <Badge variant="success">生效中</Badge>
                        {:else}
                          <Badge variant="secondary">已吊销</Badge>
                        {/if}
                        <span class="font-body text-xs text-muted-foreground">
                          {#if tok.lastUsedAt}
                            最近使用 <span class="num font-mono">{formatFullDateTime(tok.lastUsedAt)}</span>
                          {:else}
                            创建于 <span class="num font-mono">{formatFullDateTime(tok.createdAt)}</span>
                          {/if}
                        </span>
                      </div>

                      <div class="flex shrink-0 items-center gap-1.5 self-start sm:self-center">
                        {#if tok.isActive}
                          <Button
                            type="button"
                            variant="secondary"
                            size="sm"
                            class="border-warning-border bg-warning-soft text-warning-muted hover:bg-warning-soft hover:text-warning-muted"
                            onclick={() => {
                              revokingToken = tok;
                              revokeConfirmOpen = true;
                            }}
                          >
                            吊销
                          </Button>
                        {/if}
                        <Button
                          type="button"
                          variant="ghost"
                          size="sm"
                          class="text-muted-foreground hover:text-destructive-muted"
                          onclick={() => {
                            deletingToken = tok;
                            deleteTokenConfirmOpen = true;
                          }}
                        >
                          <Trash2 class="size-3.5" aria-hidden="true" />
                          <span>删除</span>
                        </Button>
                      </div>
                    </div>
                  {/each}
                </div>
              {/if}
            </div>
          </section>

          <!-- Optional Collapsible Developer API Reference -->
          <details class="almanac-well group">
            <summary class="focus-ring flex cursor-pointer list-none items-center justify-between px-4 py-3 font-display text-sm font-medium text-muted-foreground hover:text-foreground sm:px-5 [&::-webkit-details-marker]:hidden">
              <span>开发者接口与 curl 测试</span>
              <ChevronDown class="size-4 shrink-0 transition-transform duration-150 group-open:rotate-180" aria-hidden="true" />
            </summary>
            <div class="space-y-3 border-t border-border px-4 py-4 sm:px-5">
              <div class="flex flex-wrap items-center justify-between gap-2 text-xs">
                <div class="flex min-w-0 flex-wrap gap-x-4 gap-y-1 font-mono text-muted-foreground [overflow-wrap:anywhere]">
                  <span>GET /api/v1/ingest/options</span>
                  <span>POST /api/v1/ingest/transaction</span>
                  <span>POST /api/v1/ingest/trip</span>
                </div>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  onclick={() => copyText("ingest-curl", ingestCurlCommand)}
                >
                  {#if copiedKey === "ingest-curl"}
                    <Check class="size-3.5" aria-hidden="true" />
                    <span>已复制</span>
                  {:else}
                    <Copy class="size-3.5" aria-hidden="true" />
                    <span>复制 curl</span>
                  {/if}
                </Button>
              </div>
              <pre class="whitespace-pre-wrap [overflow-wrap:anywhere] border border-border bg-sheet p-3 font-mono text-xs leading-relaxed text-foreground">{ingestCurlCommand}</pre>
            </div>
          </details>
        </div>

      <!-- Tab 6: Operation Logs -->
      {:else if activeTab === "logs"}
        <OperationLogsPanel {refreshSignal} />

      <!-- Tab 7: Export -->
      {:else if activeTab === "export"}
        <section class="space-y-2.5">
          <h2 class="font-display text-base font-semibold text-foreground">数据导出</h2>
          <div class="almanac-sheet divide-y divide-border">
            <div class="flex flex-col gap-3 px-4 py-3.5 sm:px-5 sm:py-4 lg:flex-row lg:items-center lg:justify-between lg:gap-6">
              <div class="min-w-0 space-y-0.5">
                <div class="flex items-center gap-2">
                  <FileSpreadsheet class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                  <h3 class="font-display text-sm font-medium text-foreground">导出交易流水 CSV</h3>
                </div>
                <p class="font-body text-xs leading-relaxed text-muted-foreground">
                  导出主账流水，可用 Numbers 或 Excel 打开。如需按分类或账户导出，请在流水页筛选。
                </p>
              </div>
              <div class="flex w-full shrink-0 flex-col gap-2 sm:w-auto sm:flex-row sm:items-center">
                <div class="w-full sm:w-36">
                  <Select value={exportYear} onValueChange={(v) => (exportYear = v)}>
                    <SelectTrigger size="sm" aria-label="选择导出年份">
                      <span class="num font-mono">
                        {exportYear === "all" ? "全部历史年份" : `${exportYear} 年`}
                      </span>
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="all" label="全部历史年份">全部历史年份</SelectItem>
                      {#each exportYearOptions as y (y)}
                        <SelectItem value={String(y)} label={`${y} 年`}>
                          <span class="num font-mono">{y} 年</span>
                        </SelectItem>
                      {/each}
                    </SelectContent>
                  </Select>
                </div>
                <Button type="button" variant="outline" size="sm" class="shrink-0" disabled={exportingCSV} onclick={handleExportCSV}>
                  {#if exportingCSV}
                    <Spinner class="size-3.5" />
                  {:else}
                    <Download class="size-3.5" aria-hidden="true" />
                  {/if}
                  <span>下载 CSV</span>
                </Button>
              </div>
            </div>

            <div class="flex flex-col gap-3 px-4 py-3.5 sm:flex-row sm:items-center sm:justify-between sm:gap-6 sm:px-5 sm:py-4">
              <div class="min-w-0 space-y-0.5">
                <div class="flex items-center gap-2">
                  <FileJson class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                  <h3 class="font-display text-sm font-medium text-foreground">全量 JSON 数据备份</h3>
                </div>
                <p class="font-body text-xs leading-relaxed text-muted-foreground">
                  包含账本设置、分类、账户、全部主账流水、旅行与旅行明细，涵盖所有年份。
                </p>
              </div>
              <Button
                type="button"
                variant="outline"
                size="sm"
                class="shrink-0 self-start sm:self-center"
                disabled={exportingJSON}
                onclick={handleExportJSON}
              >
                {#if exportingJSON}
                  <Spinner class="size-3.5" />
                {:else}
                  <Download class="size-3.5" aria-hidden="true" />
                {/if}
                <span>下载 JSON</span>
              </Button>
            </div>
          </div>
        </section>
      {/if}
    </div>
  </div>
</section>

<!-- Category Create/Edit Dialog -->
<Dialog bind:open={catDialogOpen}>
  <DialogContent size="sm">
    <DialogHeader>
      <DialogTitle>{editingCat ? "编辑分类" : `新增${catDirection === "expense" ? "支出" : "收入"}分类`}</DialogTitle>
      <DialogDescription>名称和符号会显示在记账页，配色用于收支图表。</DialogDescription>
    </DialogHeader>
    <form onsubmit={handleSaveCategory} class="flex min-h-0 flex-1 flex-col">
      <DialogBody class="space-y-4">
        <div class="grid grid-cols-3 gap-3">
          <div class="space-y-1.5">
            <label for="cat-emoji" class="block font-body text-sm font-medium text-foreground">符号前缀</label>
            <Input id="cat-emoji" bind:value={catEmoji} placeholder="选填" class="text-center text-sm" />
          </div>
          <div class="col-span-2 space-y-1.5">
            <label for="cat-name" class="block font-body text-sm font-medium text-foreground">分类名称</label>
            <Input id="cat-name" bind:value={catName} placeholder="例如：餐饮" required />
          </div>
        </div>

        <div role="group" aria-label="图表配色" class="space-y-2">
          <div class="flex items-center justify-between gap-2 text-sm">
            <span class="font-medium">图表配色</span>
            <span class="text-muted-foreground">{isPresetColor ? SWATCH_LABELS[catColor] : "自定义"}</span>
          </div>
          <div class="grid grid-cols-4 gap-1 min-[440px]:grid-cols-8">
            {#each COLOR_SWATCHES as swatch (swatch)}
              <button
                type="button"
                aria-label={SWATCH_LABELS[swatch]}
                aria-pressed={catColor === swatch}
                title={SWATCH_LABELS[swatch]}
                onclick={() => (catColor = swatch)}
                class="focus-ring flex h-11 items-center justify-center rounded-pill border-2 border-transparent p-1 hover:bg-surface-subtle aria-pressed:border-foreground"
              >
                <span class="h-full w-full rounded-pill" style:background-color={swatch} aria-hidden="true"></span>
              </button>
            {/each}
          </div>
        </div>
        <div class="space-y-1.5">
          <label for="cat-color" class="block text-sm font-medium">自定义颜色</label>
          <div class="relative">
            <Input
              id="cat-color"
              aria-invalid={invalidColor}
              aria-describedby={invalidColor ? "color-error" : undefined}
              value={isPresetColor ? "" : catColor}
              oninput={(event) => (catColor = event.currentTarget.value)}
              placeholder="例如 #4D908E"
              class="pr-10 font-mono"
            />
            {#if !isPresetColor && catColor && !invalidColor}
              <span
                class="pointer-events-none absolute top-1/2 right-3 size-5 -translate-y-1/2 rounded-pill border border-rule-2"
                style:background-color={catColor}
                aria-hidden="true"
              ></span>
            {/if}
          </div>
          {#if invalidColor}
            <p id="color-error" role="alert" class="text-sm text-destructive-muted">请输入有效的颜色值，或选择上方配色。</p>
          {/if}
        </div>
      </DialogBody>
      <DialogFooter>
        <Button type="button" variant="outline" disabled={catSaving} onclick={() => (catDialogOpen = false)}>
          取消
        </Button>
        <Button type="submit" disabled={catSaving || invalidColor}>
          {#if catSaving}
            <Spinner class="size-4" />
          {/if}
          <span>{editingCat ? "保存修改" : "创建分类"}</span>
        </Button>
      </DialogFooter>
    </form>
  </DialogContent>
</Dialog>

<!-- Account Create/Edit Dialog -->
<Dialog bind:open={accDialogOpen}>
  <DialogContent size="sm">
    <DialogHeader>
      <DialogTitle>{editingAcc ? "编辑账户" : "新增支付账户"}</DialogTitle>
      <DialogDescription>选择外币后，记账时会自动展开原币金额输入框；可按需配置交易手续费规则。</DialogDescription>
    </DialogHeader>
    <form onsubmit={handleSaveAccount} oninput={() => (accFormError = null)} class="flex min-h-0 flex-1 flex-col">
      <DialogBody class="space-y-4">
        <div class="space-y-1.5">
          <label for="acc-name" class="block font-body text-sm font-medium text-foreground">账户名称</label>
          <Input id="acc-name" bind:value={accName} placeholder="例如：微信、银行卡、走U账户" required />
        </div>
        <div class="space-y-1.5">
          <span class="block font-body text-sm font-medium text-foreground">默认币种偏好</span>
          <Select value={accCurrency} onValueChange={(v) => (accCurrency = v)}>
            <SelectTrigger aria-label="选择默认币种">
              <span class="font-mono">{accCurrency}</span>
            </SelectTrigger>
            <SelectContent>
              {#each CURRENCY_OPTIONS as cur (cur)}
                <SelectItem value={cur} label={cur}>
                  <span class="font-mono">{cur}</span>
                </SelectItem>
              {/each}
            </SelectContent>
          </Select>
        </div>

        <div class="space-y-3 border-t border-border pt-3.5">
          <div class="flex items-start justify-between gap-3">
            <div class="min-w-0 space-y-0.5">
              <span class="block font-body text-sm font-medium text-foreground">交易手续费</span>
              <p class="font-body text-xs leading-relaxed text-muted-foreground">
                支出超过阈值时，按实付总额自动反推实际交易价与手续费。
              </p>
            </div>
            <Switch
              checked={accFeeEnabled}
              onCheckedChange={(checked) => {
                accFeeEnabled = checked;
                accFormError = null;
              }}
              aria-label="启用交易手续费"
              class="mt-0.5 shrink-0"
            />
          </div>

          {#if accFeeEnabled}
            <div class="grid grid-cols-2 gap-3">
              <div class="min-w-0 space-y-1">
                <label for="acc-fee-rate" class="block font-body text-sm text-muted-foreground">手续费比例</label>
                <div class="relative">
                  <Input
                    id="acc-fee-rate"
                    type="text"
                    inputmode="decimal"
                    placeholder="例如：3"
                    bind:value={accFeeRatePct}
                    size="sm"
                    class="num pr-7 font-mono"
                    required
                  />
                  <span
                    class="pointer-events-none absolute top-1/2 right-2.5 -translate-y-1/2 font-mono text-xs text-muted-foreground"
                    aria-hidden="true"
                  >
                    %
                  </span>
                </div>
              </div>

              <div class="min-w-0 space-y-1">
                <label for="acc-fee-threshold" class="block font-body text-sm text-muted-foreground">起收阈值（CNY）</label>
                <div class="relative">
                  <span
                    class="pointer-events-none absolute top-1/2 left-2.5 -translate-y-1/2 font-mono text-xs text-muted-foreground"
                    aria-hidden="true"
                  >
                    ¥
                  </span>
                  <Input
                    id="acc-fee-threshold"
                    type="text"
                    inputmode="decimal"
                    placeholder="0 表示全额收取"
                    bind:value={accFeeThresholdCny}
                    size="sm"
                    class="num pl-6 font-mono"
                  />
                </div>
              </div>
            </div>

            {#if accFeePreview}
              <p class="border border-border bg-surface-subtle/60 px-2.5 py-1.5 font-body text-xs text-muted-foreground">
                示例：实付 <span class="num font-mono text-foreground">{accFeePreview.total}</span> →
                实际交易 <span class="num font-mono text-foreground">{accFeePreview.actual}</span> +
                手续费 <span class="num font-mono text-foreground">{accFeePreview.fee}</span>
              </p>
            {/if}
          {/if}
        </div>
      </DialogBody>
      <DialogFooter error={accFormError}>
        <Button type="button" variant="outline" disabled={accSaving} onclick={() => (accDialogOpen = false)}>
          取消
        </Button>
        <Button type="submit" disabled={accSaving}>
          {#if accSaving}
            <Spinner class="size-4" />
          {/if}
          <span>{editingAcc ? "保存修改" : "创建账户"}</span>
        </Button>
      </DialogFooter>
    </form>
  </DialogContent>
</Dialog>

<ConfirmDialog
  bind:open={catDeleteOpen}
  title="删除分类"
  description={catDeleting
    ? `确定要删除分类「${catDeleting.emoji}${catDeleting.name}」吗？已有流水的分类无法删除，可改为停用。`
    : "确定删除该分类吗？"}
  confirmLabel="确认删除"
  busy={catDeleteBusy}
  onConfirm={confirmDeleteCategory}
/>

<ConfirmDialog
  bind:open={accDeleteOpen}
  title="删除账户"
  description={accDeleting
    ? `确定要删除账户「${accDeleting.name}」吗？若该账户已有历史流水，请改为停用账户。`
    : "确定删除该账户吗？"}
  confirmLabel="确认删除"
  busy={accDeleteBusy}
  onConfirm={confirmDeleteAccount}
/>

<ConfirmDialog
  bind:open={revokeConfirmOpen}
  title="吊销快捷指令 Token"
  description={revokingToken
    ? `确定要吊销「${revokingToken.name}」(${revokingToken.tokenPrefix}…) 吗？吊销后使用该 Token 的快捷指令将立即失效。`
    : "确定吊销该 Token 吗？"}
  confirmLabel="确认吊销"
  busy={revokeBusy}
  onConfirm={confirmRevokeToken}
/>

<ConfirmDialog
  bind:open={deleteTokenConfirmOpen}
  title="删除快捷指令 Token"
  description={deletingToken
    ? deletingToken.isActive
      ? `确定要直接删除生效中的「${deletingToken.name}」(${deletingToken.tokenPrefix}…) 吗？删除后该 Token 将立即永久失效并从列表移除（历史操作日志中仍保留该 Token 的备注）。`
      : `确定要永久删除已吊销的「${deletingToken.name}」(${deletingToken.tokenPrefix}…) 吗？历史操作日志中仍保留该 Token 的备注。`
    : "确定删除该 Token 吗？"}
  confirmLabel="确认删除"
  busy={deleteTokenBusy}
  onConfirm={confirmDeleteToken}
/>
