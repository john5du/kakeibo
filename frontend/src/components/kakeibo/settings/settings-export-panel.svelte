<script lang="ts">
  import { Download, FileJson, FileSpreadsheet } from "@lucide/svelte";

  import { Button } from "@/components/ui/button";
  import { Select, SelectContent, SelectItem, SelectTrigger } from "@/components/ui/select";
  import Spinner from "@/components/ui/spinner.svelte";
  import { downloadFullBackupJSON, downloadTransactionsCSV } from "@/lib/api";
  import { ledgerToday } from "@/lib/format";
  import { emitToast } from "@/lib/toast";

  let {
    availableYears = []
  }: {
    availableYears?: number[];
  } = $props();

  let exportYear = $state<string>(String(ledgerToday().year));
  let exportingCSV = $state(false);
  let exportingJSON = $state(false);

  const exportYearOptions = $derived.by(() => {
    const set = new Set<number>([ledgerToday().year, ...availableYears]);
    return [...set].sort((a, b) => b - a);
  });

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
</script>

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
      <div class="flex w-full shrink-0 flex-row items-center gap-2 sm:w-auto">
        <div class="min-w-0 flex-1 sm:w-36 sm:flex-none">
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
          包含账本设置、分类、账户、自动记账规则、全部主账流水、旅行与旅行明细以及出金数据，涵盖所有年份。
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
