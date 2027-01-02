<script lang="ts">
  import {
    Check,
    ChevronDown,
    Copy,
    Download,
    Plane,
    Plus,
    ShieldAlert,
    Smartphone,
    Trash2
  } from "@lucide/svelte";

  import ErrorPanel from "@/components/error-panel.svelte";
  import { Badge } from "@/components/ui/badge";
  import { Button, buttonVariants } from "@/components/ui/button";
  import ConfirmDialog from "@/components/ui/confirm-dialog.svelte";
  import { Input } from "@/components/ui/input";
  import Spinner from "@/components/ui/spinner.svelte";
  import {
    createAPIToken,
    deleteAPIToken,
    fetchAPITokens,
    revokeAPIToken
  } from "@/lib/api";
  import { formatFullDateTime } from "@/lib/format";
  import { emitToast } from "@/lib/toast";
  import { createViewLoader } from "@/lib/view-loader.svelte";
  import { getCachedAPITokens, setCachedAPITokens } from "@/lib/view-cache";
  import type { APIToken, CreatedAPIToken } from "@/lib/types";
  import { cn } from "@/lib/utils";

  const SHORTCUT_DOWNLOADS = [
    {
      id: "auto-record",
      title: "自动记账",
      href: "/shortcuts/kakeibo-auto-record.shortcut",
      download: "Kakeibo自动记账.shortcut",
      description: "截屏识别金额与日期，自动同步分类、账户与旅行模式。"
    },
    {
      id: "trip-control",
      title: "旅行模式控制",
      href: "/shortcuts/kakeibo-trip-control.shortcut",
      download: "Kakeibo旅行模式控制.shortcut",
      description: "开始、查看或结束旅行并结账入主账。"
    }
  ] as const;

  const tokenList = createViewLoader({
    initial: getCachedAPITokens(),
    cache: setCachedAPITokens,
    request: fetchAPITokens,
    fallback: "加载 Token 列表失败"
  });
  const tokens = $derived(tokenList.data ?? []);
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

  const apiOrigin = $derived(
    typeof window !== "undefined" ? window.location.origin : "https://your-kakeibo-host"
  );

  const sampleToken = $derived(justCreatedToken?.token ?? "<YOUR_SHORTCUT_TOKEN>");

  const ingestCurlCommand = $derived(
    `curl -X POST "${apiOrigin}/api/v1/ingest/transaction" \\\n` +
      `  -H "Authorization: Bearer ${sampleToken}" \\\n` +
      `  -H "Content-Type: application/json" \\\n` +
      `  -d '{"category":"餐饮","amount":"45.5","account":"微信","note":"午餐","isTrip":"auto"}'`
  );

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
      await tokenList.reload();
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
      await tokenList.reload();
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
      await tokenList.reload();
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
</script>

<div class="space-y-6 sm:space-y-7">
  <!-- Apple Shortcuts Downloads -->
  <section class="space-y-2.5">
    <div class="grid grid-cols-[auto_minmax(0,1fr)] items-center gap-x-3 gap-y-1 sm:grid-cols-[minmax(0,1fr)_auto] sm:gap-x-6 sm:gap-y-0.5">
      <h2 class="min-w-0 font-display text-base font-semibold text-foreground">Apple 快捷指令</h2>
      <Button
        type="button"
        variant="outline"
        size="sm"
        title={apiOrigin}
        class="shrink-0 justify-self-end sm:row-span-2"
        onclick={() => copyText("api-origin", apiOrigin)}
      >
        {#if copiedKey === "api-origin"}
          <Check class="size-3.5" aria-hidden="true" />
          <span>已复制</span>
        {:else}
          <Copy class="size-3.5" aria-hidden="true" />
          <span>复制地址</span>
        {/if}
      </Button>
      <p class="col-span-2 font-body text-xs text-muted-foreground sm:col-span-1">
        首次运行填入服务器地址与 Token，配置自动同步至 iCloud。
      </p>
    </div>

    <div class="almanac-sheet divide-y divide-border overflow-hidden">
      {#each SHORTCUT_DOWNLOADS as sc (sc.id)}
        <div class="grid grid-cols-[auto_minmax(0,1fr)] items-center gap-x-3 gap-y-1.5 px-4 py-3.5 sm:grid-cols-[minmax(0,1fr)_auto] sm:gap-x-6 sm:gap-y-0.5 sm:px-5 sm:py-4">
          <div class="flex min-w-0 items-center gap-2">
            {#if sc.id === "trip-control"}
              <Plane class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
            {:else}
              <Smartphone class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
            {/if}
            <h3 class="font-display text-sm font-medium text-foreground">{sc.title}</h3>
          </div>
          <a
            aria-label={`下载${sc.title}`}
            href={sc.href}
            download={sc.download}
            class={cn(buttonVariants({ variant: "outline", size: "sm" }), "shrink-0 justify-self-end no-underline sm:row-span-2")}
          >
            <Download class="size-3.5" aria-hidden="true" />
            <span>下载</span>
          </a>
          <p class="col-span-2 font-body text-xs leading-relaxed text-muted-foreground sm:col-span-1">{sc.description}</p>
        </div>
      {/each}
    </div>
  </section>

  <!-- API Tokens -->
  <section class="space-y-2.5">
    <div class="space-y-0.5">
      <h2 class="font-display text-base font-semibold text-foreground">API Token</h2>
      <p class="font-body text-xs text-muted-foreground">仅限快捷指令写入，可随时吊销。</p>
    </div>

    <div class="almanac-sheet overflow-hidden">
      <form onsubmit={handleCreateToken} class="flex flex-col gap-2 border-b border-border bg-surface-subtle/40 px-4 py-3.5 sm:flex-row sm:items-center sm:px-5">
        <Input
          type="text"
          size="sm"
          aria-label="Token 设备备注"
          placeholder="设备备注，如 iPhone"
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
            <code class="block min-w-0 flex-1 break-all select-all rounded-pill border border-warning-border bg-sheet px-3 py-1.5 font-mono text-xs text-foreground">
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

      {#if tokenList.pending && !tokenList.data}
        <div class="flex items-center justify-center gap-2 py-6 font-body text-sm text-muted-foreground">
          <Spinner class="size-4" />
          <span>加载中…</span>
        </div>
      {:else if tokenList.error}
        <ErrorPanel embedded error={tokenList.error} title="加载 Token 列表失败" reset={tokenList.reload} />
      {:else if tokens.length === 0}
        <p class="empty-state py-6 text-center font-body text-sm text-muted-foreground">
          暂无 Token
        </p>
      {:else}
        <div class="divide-y divide-border">
          {#each tokens as tok (tok.id)}
            <div class="flex flex-wrap items-center justify-between gap-x-2 gap-y-1.5 px-4 py-3 sm:flex-nowrap sm:px-5">
              <div class="contents sm:flex sm:min-w-0 sm:flex-wrap sm:items-center sm:gap-x-2 sm:gap-y-1.5">
                <div class="flex min-w-0 basis-full flex-wrap items-center gap-x-2 gap-y-1.5 sm:contents">
                  <span class="font-display text-sm font-medium text-foreground [overflow-wrap:anywhere]">{tok.name}</span>
                  <div class="inline-flex items-center gap-2">
                    <code class="rounded-pill bg-surface-subtle px-1.5 py-0.5 font-mono text-xs text-muted-foreground">
                      {tok.tokenPrefix}…
                    </code>
                    {#if tok.isActive}
                      <Badge variant="success">生效中</Badge>
                    {:else}
                      <Badge variant="secondary">已吊销</Badge>
                    {/if}
                  </div>
                </div>
                <span class="font-body text-xs text-muted-foreground">
                  {#if tok.lastUsedAt}
                    最近使用 <span class="num font-mono">{formatFullDateTime(tok.lastUsedAt)}</span>
                  {:else}
                    创建于 <span class="num font-mono">{formatFullDateTime(tok.createdAt)}</span>
                  {/if}
                </span>
              </div>

              <div class="ml-auto flex shrink-0 items-center gap-1.5 max-sm:-mr-2">
                {#if tok.isActive}
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    aria-label={`吊销 ${tok.name}`}
                    class="border-warning-border text-warning-muted hover:bg-warning-soft hover:text-warning-muted"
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
                  aria-label={`删除 ${tok.name}`}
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
    <summary class="focus-ring flex min-h-11 cursor-pointer list-none items-center justify-between px-4 py-3 font-display text-sm font-medium text-muted-foreground hover:text-foreground sm:px-5 [&::-webkit-details-marker]:hidden">
      <span>开发者接口 / curl</span>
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
      <pre class="rounded-card whitespace-pre-wrap [overflow-wrap:anywhere] border border-border bg-sheet p-3 font-mono text-xs leading-relaxed text-foreground">{ingestCurlCommand}</pre>
    </div>
  </details>
</div>

<ConfirmDialog
  bind:open={revokeConfirmOpen}
  title="吊销 Token"
  description={revokingToken
    ? `确定吊销「${revokingToken.name}」(${revokingToken.tokenPrefix}…)？吊销后将立即失效。`
    : "确定吊销该 Token？"}
  confirmLabel="确认吊销"
  busy={revokeBusy}
  onConfirm={confirmRevokeToken}
/>

<ConfirmDialog
  bind:open={deleteTokenConfirmOpen}
  title="删除 Token"
  description={deletingToken
    ? deletingToken.isActive
      ? `确定删除生效中的「${deletingToken.name}」(${deletingToken.tokenPrefix}…)？将立即永久失效，历史日志不受影响。`
      : `确定永久删除「${deletingToken.name}」(${deletingToken.tokenPrefix}…)？历史日志不受影响。`
    : "确定删除该 Token？"}
  confirmLabel="确认删除"
  busy={deleteTokenBusy}
  onConfirm={confirmDeleteToken}
/>
