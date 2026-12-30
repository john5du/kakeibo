<script lang="ts">
  import { Plus } from "@lucide/svelte";

  import SettingsEntry from "@/components/kakeibo/settings-entry.svelte";
  import { Button } from "@/components/ui/button";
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
  import Spinner from "@/components/ui/spinner.svelte";
  import { createCategory, deleteCategory, reorderCategories, updateCategory } from "@/lib/api";
  import { emitToast } from "@/lib/toast";
  import type { Category, Direction } from "@/lib/types";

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

  let {
    categories,
    onBootstrapChanged
  }: {
    categories: Category[];
    onBootstrapChanged: () => Promise<void> | void;
  } = $props();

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
</script>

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
