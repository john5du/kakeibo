<script lang="ts">
  import {
    ArrowDown,
    ArrowUp,
    BookOpen,
    Check,
    ChevronDown,
    Copy,
    Download,
    FileJson,
    FileSpreadsheet,
    History,
    KeyRound,
    Layers,
    Pencil,
    Plane,
    Plus,
    ShieldAlert,
    Smartphone,
    Trash2,
    Wallet
  } from "@lucide/svelte";

  import OperationLogsPanel from "@/components/kakeibo/views/operation-logs-panel.svelte";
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
  import { formatFullDateTime, ledgerToday } from "@/lib/format";
  import { emitToast } from "@/lib/toast";
  import { getCachedAPITokens, setCachedAPITokens } from "@/lib/view-cache";
  import type {
    Account,
    APIToken,
    Category,
    CreatedAPIToken,
    Direction,
    LedgerSettings,
    SettingsTab
  } from "@/lib/types";
  import { cn } from "@/lib/utils";

  // Almanac printed sea-chart swatch tokens declared in tokens.css (zero literal hexes, zero Tailwind defaults)
  const COLOR_SWATCHES: string[] = [
    "var(--chart-swatch-1)",
    "var(--chart-swatch-2)",
    "var(--chart-swatch-3)",
    "var(--chart-swatch-4)",
    "var(--chart-swatch-5)",
    "var(--chart-swatch-6)",
    "var(--chart-swatch-7)",
    "var(--chart-swatch-8)"
  ];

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

  const CURRENCY_OPTIONS = ["CNY", "USD", "HKD", "JPY", "EUR", "GBP", "SGD", "TWD", "KRW", "AUD", "CAD"];

  let {
    activeTab = $bindable<SettingsTab>("general"),
    settings,
    categories,
    accounts,
    availableYears = [],
    refreshSignal = 0,
    onBootstrapChanged
  }: {
    activeTab?: SettingsTab;
    settings: LedgerSettings;
    categories: Category[];
    accounts: Account[];
    availableYears?: number[];
    refreshSignal?: number;
    onBootstrapChanged: () => Promise<void> | void;
  } = $props();

  // --- General Settings State ---
  let bookName = $state("");
  let defaultTripCategoryId = $state<string>("none");
  let savingGeneral = $state(false);

  $effect(() => {
    bookName = settings.bookName;
    defaultTripCategoryId = settings.defaultTripCategoryId
      ? String(settings.defaultTripCategoryId)
      : "none";
  });

  // --- Category Management State ---
  let catDialogOpen = $state(false);
  let editingCat = $state<Category | null>(null);
  let catDirection = $state<Direction>("expense");
  let catName = $state("");
  let catEmoji = $state("");
  let catColor = $state(COLOR_SWATCHES[0]);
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

  // --- Account Management State ---
  let accDialogOpen = $state(false);
  let editingAcc = $state<Account | null>(null);
  let accName = $state("");
  let accCurrency = $state("CNY");
  let accSaving = $state(false);
  let accDeleting = $state<Account | null>(null);
  let accDeleteOpen = $state(false);
  let accDeleteBusy = $state(false);
  let accReorderBusy = $state(false);

  const sortedAccounts = $derived([...accounts].sort((a, b) => a.sortOrder - b.sortOrder));

  // --- API Tokens State ---
  const initialTokens = getCachedAPITokens();
  let tokens = $state<APIToken[]>(initialTokens ?? []);
  let tokensLoading = $state(false);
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
      emitToast({
        level: "error",
        message: err instanceof Error ? err.message : "加载 API Token 列表失败"
      });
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
      await updateCategory(cat.id, { isActive: next });
      await onBootstrapChanged();
      emitToast({
        level: "success",
        message: next ? `已启用「${cat.name}」` : `已停用「${cat.name}」`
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
    accDialogOpen = true;
  }

  function openEditAccount(acc: Account) {
    editingAcc = acc;
    accName = acc.name;
    accCurrency = acc.defaultCurrency || "CNY";
    accDialogOpen = true;
  }

  async function handleSaveAccount(event: SubmitEvent) {
    event.preventDefault();
    if (!accName.trim()) {
      emitToast({ level: "error", message: "请输入账户名称" });
      return;
    }
    accSaving = true;
    try {
      if (editingAcc) {
        await updateAccount(editingAcc.id, {
          name: accName.trim(),
          defaultCurrency: accCurrency
        });
        emitToast({ level: "success", message: "账户已更新" });
      } else {
        await createAccount({
          name: accName.trim(),
          defaultCurrency: accCurrency
        });
        emitToast({ level: "success", message: "账户已创建" });
      }
      accDialogOpen = false;
      await onBootstrapChanged();
    } catch (err) {
      emitToast({
        level: "error",
        message: err instanceof Error ? err.message : "保存账户失败"
      });
    } finally {
      accSaving = false;
    }
  }

  async function toggleAccountActive(acc: Account, next: boolean) {
    try {
      await updateAccount(acc.id, { isActive: next });
      await onBootstrapChanged();
      emitToast({
        level: "success",
        message: next ? `已启用账户「${acc.name}」` : `已停用账户「${acc.name}」`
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

  const TABS: { id: SettingsTab; label: string }[] = [
    { id: "general", label: "账本配置" },
    { id: "categories", label: "分类管理" },
    { id: "accounts", label: "账户管理" },
    { id: "shortcuts", label: "快捷指令" },
    { id: "logs", label: "操作日志" },
    { id: "export", label: "数据导出" }
  ];

  const selectedDefaultTripCatLabel = $derived.by(() => {
    if (defaultTripCategoryId === "none") return "不设置默认分类";
    const found = expenseCategories.find((c) => String(c.id) === defaultTripCategoryId);
    return found ? `${found.emoji}${found.name}` : "请选择分类";
  });
</script>

<section class="space-y-6">
  <div class="space-y-1">
    <h1 class="min-w-0 break-words font-display text-2xl font-semibold text-foreground">系统设置</h1>
    <p class="font-body text-sm text-muted-foreground">
      维护账本基础信息、收支分类、支付账户、iOS 快捷指令只写 Token、操作日志及数据备份
    </p>
  </div>

  <!-- Almanac Underline Sub-navigation Tabs (wraps cleanly on 375px so all 5 destinations stay visible) -->
  <div
    role="tablist"
    aria-label="设置分组"
    class="flex flex-wrap gap-x-1 gap-y-1 border-b-2 border-rule-2"
  >
    {#each TABS as tab (tab.id)}
      <button
        type="button"
        role="tab"
        aria-selected={activeTab === tab.id}
        onclick={() => (activeTab = tab.id)}
        class={cn(
          "ui-control surface-transition focus-ring-inset -mb-[2px] inline-flex h-10 shrink-0 items-center gap-1.5 whitespace-nowrap border-b-2 px-3.5 font-display text-sm font-medium sm:px-4",
          activeTab === tab.id
            ? "border-primary-signal bg-sheet text-foreground"
            : "border-transparent text-muted-foreground hover:bg-surface-subtle hover:text-foreground"
        )}
      >
        {#if tab.id === "general"}
          <BookOpen class="size-3.5 shrink-0" aria-hidden="true" />
        {:else if tab.id === "categories"}
          <Layers class="size-3.5 shrink-0" aria-hidden="true" />
        {:else if tab.id === "accounts"}
          <Wallet class="size-3.5 shrink-0" aria-hidden="true" />
        {:else if tab.id === "shortcuts"}
          <Smartphone class="size-3.5 shrink-0" aria-hidden="true" />
        {:else if tab.id === "logs"}
          <History class="size-3.5 shrink-0" aria-hidden="true" />
        {:else}
          <Download class="size-3.5 shrink-0" aria-hidden="true" />
        {/if}
        <span>{tab.label}</span>
      </button>
    {/each}
  </div>

  <!-- Tab 1: General Settings -->
  {#if activeTab === "general"}
    <div class="grid grid-cols-1 gap-6 lg:grid-cols-12">
      <form onsubmit={handleSaveGeneral} class="almanac-sheet lg:col-span-8">
        <div class="almanac-rule-firm px-5 py-4 sm:px-6">
          <h2 class="font-display text-base font-semibold text-foreground">账本基础信息</h2>
          <p class="mt-0.5 font-body text-sm text-muted-foreground">
            配置账本名称与旅行结账入主账的默认归类；记账起始日由最早一笔记录（含主账与旅行明细）自动计算。
          </p>
        </div>

        <div class="space-y-5 p-5 sm:p-6">
          <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <div class="space-y-1.5">
              <label for="setting-book-name" class="block font-body text-sm font-medium text-foreground">
                账本名称
              </label>
              <Input id="setting-book-name" bind:value={bookName} placeholder="我的账本" required />
            </div>

            <div class="space-y-1.5">
              <span class="block font-body text-sm font-medium text-foreground">旅行默认结账入主账分类</span>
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
        </div>

        <div class="flex items-center justify-end border-t border-border bg-surface-subtle/50 px-5 py-3.5 sm:px-6">
          <Button type="submit" disabled={savingGeneral}>
            {#if savingGeneral}
              <Spinner class="size-4" />
            {/if}
            <span>保存配置</span>
          </Button>
        </div>
      </form>

      <aside class="almanac-well flex flex-col justify-between gap-4 p-5 sm:p-6 lg:col-span-4">
        <div class="space-y-3">
          <h3 class="almanac-rule-firm pb-2.5 font-display text-base font-semibold text-foreground">当前账本摘要</h3>
          <dl class="divide-y divide-border text-sm">
            <div class="flex items-center justify-between gap-2 py-2.5">
              <dt class="font-body text-muted-foreground">记账起始</dt>
              <dd class="num font-mono font-medium text-foreground">{settings.trackingStartDate || "—"}</dd>
            </div>
            <div class="flex items-center justify-between gap-2 py-2.5">
              <dt class="font-body text-muted-foreground">本位币</dt>
              <dd class="font-mono font-medium text-foreground">{settings.baseCurrency || "CNY"}</dd>
            </div>
            <div class="flex items-center justify-between gap-2 py-2.5">
              <dt class="font-body text-muted-foreground">启用支出分类</dt>
              <dd class="num font-mono font-medium text-foreground">
                {activeExpenseCategories.length} / {expenseCategories.length}
              </dd>
            </div>
            <div class="flex items-center justify-between gap-2 py-2.5">
              <dt class="font-body text-muted-foreground">启用收入分类</dt>
              <dd class="num font-mono font-medium text-foreground">
                {incomeCategories.filter((c) => c.isActive).length} / {incomeCategories.length}
              </dd>
            </div>
            <div class="flex items-center justify-between gap-2 py-2.5">
              <dt class="font-body text-muted-foreground">启用账户数</dt>
              <dd class="num font-mono font-medium text-foreground">
                {accounts.filter((a) => a.isActive).length} / {accounts.length}
              </dd>
            </div>
          </dl>
        </div>
        <p class="font-body text-sm leading-relaxed text-muted-foreground">
          所有自然月与自然年边界均按服务端配置时区统计，金额以精确十进制存储，不产生浮点误差。
        </p>
      </aside>
    </div>

  <!-- Tab 2: Categories -->
  {:else if activeTab === "categories"}
    <div class="grid grid-cols-1 gap-6 lg:grid-cols-2">
      {#each [
        { dir: "expense" as Direction, title: "支出分类", list: expenseCategories },
        { dir: "income" as Direction, title: "收入分类", list: incomeCategories }
      ] as section (section.dir)}
        <div class="almanac-sheet overflow-hidden">
          <div class="almanac-rule-firm flex items-center justify-between px-5 py-3.5 sm:px-6">
            <div class="flex items-baseline gap-2.5">
              <h2 class="font-display text-base font-semibold text-foreground">{section.title}</h2>
              <span class="num font-mono text-xs text-muted-foreground">{section.list.length}</span>
            </div>
            <Button
              type="button"
              variant="outline"
              size="sm"
              onclick={() => openCreateCategory(section.dir)}
            >
              <Plus class="size-3.5" aria-hidden="true" />
              <span>新增</span>
            </Button>
          </div>

          <div class="divide-y divide-border">
            {#each section.list as cat, idx (cat.id)}
              <div class="flex flex-col gap-2.5 px-4 py-3 sm:flex-row sm:items-center sm:justify-between sm:px-6">
                <div class="flex min-w-0 items-center gap-2.5">
                  <span
                    class="size-2.5 shrink-0 border border-rule-2"
                    style={`background-color: ${cat.color || "var(--color-ink)"}`}
                    aria-hidden="true"
                  ></span>
                  <span class={cn("truncate font-body text-sm font-medium", !cat.isActive && "text-muted-foreground line-through")}>
                    <span aria-hidden="true">{cat.emoji}</span>{cat.name}
                  </span>
                  {#if !cat.isActive}
                    <Badge variant="outline">已停用</Badge>
                  {/if}
                </div>

                <div class="flex shrink-0 items-center justify-end gap-1.5">
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    disabled={idx === 0 || catReorderBusy}
                    aria-label={`上移分类 ${cat.name}`}
                    class="text-muted-foreground"
                    onclick={() => moveCategory(section.list, idx, -1)}
                  >
                    <ArrowUp class="size-3.5" aria-hidden="true" />
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    disabled={idx === section.list.length - 1 || catReorderBusy}
                    aria-label={`下移分类 ${cat.name}`}
                    class="text-muted-foreground"
                    onclick={() => moveCategory(section.list, idx, 1)}
                  >
                    <ArrowDown class="size-3.5" aria-hidden="true" />
                  </Button>
                  <Switch
                    checked={cat.isActive}
                    aria-label={`启用或停用分类 ${cat.name}`}
                    onCheckedChange={(v) => toggleCategoryActive(cat, v)}
                    class="mx-1"
                  />
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    aria-label={`编辑分类 ${cat.name}`}
                    class="text-muted-foreground hover:text-foreground"
                    onclick={() => openEditCategory(cat)}
                  >
                    <Pencil class="size-3.5" aria-hidden="true" />
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    aria-label={`删除分类 ${cat.name}`}
                    class="text-muted-foreground hover:text-destructive-muted"
                    onclick={() => {
                      catDeleting = cat;
                      catDeleteOpen = true;
                    }}
                  >
                    <Trash2 class="size-3.5" aria-hidden="true" />
                  </Button>
                </div>
              </div>
            {/each}
          </div>
        </div>
      {/each}
    </div>

  <!-- Tab 3: Accounts -->
  {:else if activeTab === "accounts"}
    <div class="almanac-sheet overflow-hidden">
      <div class="almanac-rule-firm flex flex-wrap items-center justify-between gap-3 px-5 py-4 sm:px-6">
        <div>
          <h2 class="font-display text-base font-semibold text-foreground">支付账户管理</h2>
          <p class="mt-0.5 font-body text-sm text-muted-foreground">
            记账选择外币偏好账户（如 USD 或 HKD）时将自动展开外币原币录入区。
          </p>
        </div>
        <Button type="button" size="sm" onclick={openCreateAccount}>
          <Plus class="size-3.5" aria-hidden="true" />
          <span>新增账户</span>
        </Button>
      </div>

      <div class="divide-y divide-border">
        {#each sortedAccounts as acc, idx (acc.id)}
          <div class="flex flex-col gap-2.5 px-4 py-3 sm:flex-row sm:items-center sm:justify-between sm:px-6">
            <div class="flex min-w-0 items-center gap-2.5">
              <span class={cn("truncate font-body text-sm font-medium", !acc.isActive && "text-muted-foreground line-through")}>
                {acc.name}
              </span>
              <Badge variant={acc.defaultCurrency !== "CNY" ? "info" : "secondary"} class="font-mono text-xs">
                {acc.defaultCurrency}
              </Badge>
              {#if !acc.isActive}
                <Badge variant="outline">已停用</Badge>
              {/if}
            </div>

            <div class="flex shrink-0 items-center justify-end gap-1.5">
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                disabled={idx === 0 || accReorderBusy}
                aria-label={`上移账户 ${acc.name}`}
                class="text-muted-foreground"
                onclick={() => moveAccount(idx, -1)}
              >
                <ArrowUp class="size-3.5" aria-hidden="true" />
              </Button>
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                disabled={idx === sortedAccounts.length - 1 || accReorderBusy}
                aria-label={`下移账户 ${acc.name}`}
                class="text-muted-foreground"
                onclick={() => moveAccount(idx, 1)}
              >
                <ArrowDown class="size-3.5" aria-hidden="true" />
              </Button>
              <Switch
                checked={acc.isActive}
                aria-label={`启用或停用账户 ${acc.name}`}
                onCheckedChange={(v) => toggleAccountActive(acc, v)}
                class="mx-1"
              />
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                aria-label={`编辑账户 ${acc.name}`}
                class="text-muted-foreground hover:text-foreground"
                onclick={() => openEditAccount(acc)}
              >
                <Pencil class="size-3.5" aria-hidden="true" />
              </Button>
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                aria-label={`删除账户 ${acc.name}`}
                class="text-muted-foreground hover:text-destructive-muted"
                onclick={() => {
                  accDeleting = acc;
                  accDeleteOpen = true;
                }}
              >
                <Trash2 class="size-3.5" aria-hidden="true" />
              </Button>
            </div>
          </div>
        {/each}
      </div>
    </div>

  <!-- Tab 4: iOS Shortcuts & API Tokens -->
  {:else if activeTab === "shortcuts"}
    <div class="space-y-6">
      <!-- Apple Shortcuts Download Sheet -->
      <div class="almanac-sheet overflow-hidden">
        <div class="almanac-rule-firm flex flex-col gap-3 px-5 py-4 sm:flex-row sm:items-center sm:justify-between sm:px-6">
          <div class="space-y-0.5">
            <h2 class="font-display text-base font-semibold text-foreground">Apple 快捷指令</h2>
            <p class="font-body text-sm text-muted-foreground">
              导入后首次运行填入地址与 Token，自动存入 iCloud 共享配置（kakeibo-config.json），更新指令无需重填。
            </p>
          </div>
          <Button
            type="button"
            variant="outline"
            size="sm"
            title={apiOrigin}
            class="self-start sm:self-center"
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

        <div class="grid grid-cols-1 divide-y divide-border md:grid-cols-2 md:divide-x md:divide-y-0">
          {#each SHORTCUT_DOWNLOADS as sc (sc.id)}
            <div class="flex items-center justify-between gap-4 px-5 py-4 sm:px-6">
              <div class="min-w-0 space-y-1">
                <div class="flex items-center gap-2">
                  {#if sc.id === "trip-control"}
                    <Plane class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                  {:else}
                    <Smartphone class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                  {/if}
                  <h3 class="font-display text-sm font-semibold text-foreground">{sc.title}</h3>
                </div>
                <p class="font-body text-sm text-muted-foreground">{sc.description}</p>
              </div>
              <a
                href={sc.href}
                download={sc.download}
                class={cn(buttonVariants({ variant: "outline", size: "sm" }), "shrink-0 no-underline")}
              >
                <Download class="size-3.5" aria-hidden="true" />
                <span>下载</span>
              </a>
            </div>
          {/each}
        </div>
      </div>

      <!-- API Token Sheet -->
      <div class="almanac-sheet overflow-hidden">
        <div class="almanac-rule-firm flex flex-wrap items-baseline justify-between gap-2 px-5 py-4 sm:px-6">
          <div class="flex items-center gap-2">
            <KeyRound class="size-4 text-muted-foreground" aria-hidden="true" />
            <h2 class="font-display text-base font-semibold text-foreground">API Token</h2>
          </div>
          <p class="font-body text-sm text-muted-foreground">仅限快捷指令写入，可随时吊销或删除。</p>
        </div>

        <form onsubmit={handleCreateToken} class="flex flex-col gap-2 border-b border-border bg-surface-subtle/40 px-5 py-3.5 sm:flex-row sm:items-center sm:px-6">
          <Input
            type="text"
            size="sm"
            placeholder="设备备注，如：iPhone"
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
            class="surface-status-warning space-y-2 border-b border-warning-border px-5 py-3.5 sm:px-6"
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
              <code class="block flex-1 overflow-x-auto border border-warning-border bg-sheet px-3 py-1.5 font-mono text-xs text-foreground">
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
        {:else if tokens.length === 0}
          <p class="py-6 text-center font-body text-sm text-muted-foreground">
            暂无 Token，输入设备备注即可生成。
          </p>
        {:else}
          <div class="divide-y divide-border">
            {#each tokens as tok (tok.id)}
              <div class="flex flex-col gap-2 px-5 py-3 sm:flex-row sm:items-center sm:justify-between sm:px-6">
                <div class="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1">
                  <span class="font-display text-sm font-medium text-foreground">{tok.name}</span>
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
                      class="text-warning-muted hover:text-warning-muted"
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

      <!-- Optional Collapsible Developer API Reference -->
      <details class="almanac-well group">
        <summary class="focus-ring flex cursor-pointer list-none items-center justify-between px-5 py-3 font-display text-sm font-medium text-muted-foreground hover:text-foreground sm:px-6 [&::-webkit-details-marker]:hidden">
          <span>开发者接口与 curl 测试</span>
          <ChevronDown class="size-4 shrink-0 transition-transform duration-150 group-open:rotate-180" aria-hidden="true" />
        </summary>
        <div class="space-y-3 border-t border-border px-5 py-4 sm:px-6">
          <div class="flex flex-wrap items-center justify-between gap-2 text-xs">
            <div class="flex flex-wrap gap-x-4 gap-y-1 font-mono text-muted-foreground">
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
          <pre class="overflow-x-auto border border-border bg-sheet p-3 font-mono text-xs leading-relaxed text-foreground">{ingestCurlCommand}</pre>
        </div>
      </details>
    </div>

  <!-- Tab 5: Operation Logs -->
  {:else if activeTab === "logs"}
    <OperationLogsPanel {refreshSignal} />

  <!-- Tab 6: Export -->
  {:else if activeTab === "export"}
    <div class="grid grid-cols-1 gap-6 lg:grid-cols-2">
      <div class="almanac-sheet flex flex-col justify-between">
        <div class="space-y-3 p-5 sm:p-6">
          <div class="almanac-rule-firm flex items-center gap-2 pb-3">
            <FileSpreadsheet class="size-4 text-muted-foreground" aria-hidden="true" />
            <h2 class="font-display text-base font-semibold text-foreground">导出交易流水 CSV</h2>
          </div>
          <p class="font-body text-sm leading-relaxed text-muted-foreground">
            导出的 CSV 文件带 UTF-8 BOM 头，可直接用 Apple Numbers 或 Excel 打开不乱码。
          </p>
          <div class="pt-1">
            <span class="mb-1.5 block font-body text-sm font-medium text-foreground">导出范围</span>
            <div class="w-44">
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
          </div>
        </div>

        <div class="border-t border-border bg-surface-subtle/50 px-5 py-3.5 sm:px-6">
          <Button type="button" variant="outline" disabled={exportingCSV} onclick={handleExportCSV}>
            {#if exportingCSV}
              <Spinner class="size-4" />
            {:else}
              <Download class="size-4" aria-hidden="true" />
            {/if}
            <span>下载 CSV 文件</span>
          </Button>
        </div>
      </div>

      <div class="almanac-sheet flex flex-col justify-between">
        <div class="space-y-3 p-5 sm:p-6">
          <div class="almanac-rule-firm flex items-center gap-2 pb-3">
            <FileJson class="size-4 text-muted-foreground" aria-hidden="true" />
            <h2 class="font-display text-base font-semibold text-foreground">全量 JSON 数据备份</h2>
          </div>
          <p class="font-body text-sm leading-relaxed text-muted-foreground">
            一次性导出账本设置、全部分类、全部账户、所有旅行与旅行明细以及全部主账本流水，适合定期归档留存。
          </p>
        </div>

        <div class="border-t border-border bg-surface-subtle/50 px-5 py-3.5 sm:px-6">
          <Button type="button" variant="outline" disabled={exportingJSON} onclick={handleExportJSON}>
            {#if exportingJSON}
              <Spinner class="size-4" />
            {:else}
              <Download class="size-4" aria-hidden="true" />
            {/if}
            <span>下载全量 JSON 备份</span>
          </Button>
        </div>
      </div>
    </div>
  {/if}
</section>

<!-- Category Create/Edit Dialog -->
<Dialog bind:open={catDialogOpen}>
  <DialogContent size="sm">
    <DialogHeader>
      <DialogTitle>{editingCat ? "编辑分类" : `新增${catDirection === "expense" ? "支出" : "收入"}分类`}</DialogTitle>
      <DialogDescription>分类名称、前缀符号与颜色将同步应用到所有年度和月度图表与记账页。</DialogDescription>
    </DialogHeader>
    <form onsubmit={handleSaveCategory} class="flex min-h-0 flex-1 flex-col">
      <DialogBody class="space-y-4">
        <div class="grid grid-cols-3 gap-3">
          <div class="space-y-1.5">
            <label for="cat-emoji" class="block font-body text-sm font-medium text-foreground">符号前缀</label>
            <Input id="cat-emoji" bind:value={catEmoji} placeholder="选填符号" class="text-center text-sm" />
          </div>
          <div class="col-span-2 space-y-1.5">
            <label for="cat-name" class="block font-body text-sm font-medium text-foreground">分类名称</label>
            <Input id="cat-name" bind:value={catName} placeholder="例如：餐饮" required />
          </div>
        </div>

        <div class="space-y-2">
          <span class="block font-body text-sm font-medium text-foreground">图表配色</span>
          <div class="flex flex-wrap items-center gap-2">
            {#each COLOR_SWATCHES as swatch (swatch)}
              <button
                type="button"
                aria-label={`选择配色 ${SWATCH_LABELS[swatch] ?? swatch}`}
                title={SWATCH_LABELS[swatch] ?? swatch}
                onclick={() => (catColor = swatch)}
                class={cn(
                  "focus-ring flex size-7 items-center justify-center whitespace-nowrap rounded-pill border-2",
                  catColor.toLowerCase() === swatch.toLowerCase()
                    ? "border-foreground"
                    : "border-transparent"
                )}
                style={`background-color: ${swatch}`}
              ></button>
            {/each}
            <Input
              type="text"
              size="sm"
              aria-label="自定义颜色值"
              bind:value={catColor}
              class="w-36 font-mono text-xs"
            />
          </div>
        </div>
      </DialogBody>
      <DialogFooter>
        <Button type="button" variant="outline" disabled={catSaving} onclick={() => (catDialogOpen = false)}>
          取消
        </Button>
        <Button type="submit" disabled={catSaving}>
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
      <DialogDescription>设置账户名称及默认记账币种偏好。</DialogDescription>
    </DialogHeader>
    <form onsubmit={handleSaveAccount} class="flex min-h-0 flex-1 flex-col">
      <DialogBody class="space-y-4">
        <div class="space-y-1.5">
          <label for="acc-name" class="block font-body text-sm font-medium text-foreground">账户名称</label>
          <Input id="acc-name" bind:value={accName} placeholder="例如：微信、银行卡、外币卡" required />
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
      </DialogBody>
      <DialogFooter>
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
    ? `确定要删除分类「${catDeleting.emoji}${catDeleting.name}」吗？若该分类已有历史流水，后端将拒绝删除以保护数据完整性，此时请直接切换开关停用。`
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
      ? `确定要直接删除生效中的「${deletingToken.name}」(${deletingToken.tokenPrefix}…) 吗？删除后该 Token 将立即永久失效并从列表移除（历史操作日志中仍保留该 Key 备注）。`
      : `确定要永久删除已吊销的「${deletingToken.name}」(${deletingToken.tokenPrefix}…) 吗？历史操作日志中仍保留该 Key 备注。`
    : "确定删除该 Token 吗？"}
  confirmLabel="确认删除"
  busy={deleteTokenBusy}
  onConfirm={confirmDeleteToken}
/>
