<script lang="ts">
  import { Button } from "@/components/ui/button";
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
  import Textarea from "@/components/ui/textarea.svelte";
  import { createTrip, updateTrip } from "@/lib/api";
  import { emitToast } from "@/lib/toast";
  import type { TripSummary } from "@/lib/types";

  let {
    open = $bindable(false),
    editing = null,
    onSaved
  }: {
    open?: boolean;
    editing?: TripSummary | null;
    onSaved: (trip: TripSummary) => void;
  } = $props();

  let name = $state("");
  let note = $state("");
  let submitting = $state(false);
  let formError = $state<string | null>(null);

  $effect(() => {
    if (!open) return;
    formError = null;
    submitting = false;
    name = editing?.name ?? "";
    note = editing?.note ?? "";
  });

  async function handleSubmit(event: SubmitEvent) {
    event.preventDefault();
    formError = null;
    const trimmedName = name.trim();
    if (!trimmedName) {
      formError = "请输入旅行名称。";
      return;
    }

    submitting = true;
    try {
      const saved = editing
        ? await updateTrip(editing.id, { name: trimmedName, note: note.trim() })
        : await createTrip({ name: trimmedName, note: note.trim() });
      emitToast({
        level: "success",
        message: editing ? "旅行信息已更新" : `已创建旅行「${saved.name}」`
      });
      open = false;
      onSaved(saved);
    } catch (err) {
      formError = err instanceof Error ? err.message : "保存失败，请重试";
    } finally {
      submitting = false;
    }
  }
</script>

<Dialog bind:open>
  <DialogContent size="sm">
    <DialogHeader>
      <DialogTitle>{editing ? "编辑旅行" : "新建旅行"}</DialogTitle>
      <DialogDescription>
        旅行期间的细项消费记录在专项账本内，结账后再汇总归入主账本。
      </DialogDescription>
    </DialogHeader>

    <form onsubmit={handleSubmit} class="flex min-h-0 flex-1 flex-col">
      <DialogBody class="space-y-4">
        <div class="space-y-1.5">
          <label for="trip-name" class="block text-xs font-medium text-foreground">
            旅行名称
          </label>
          <Input
            id="trip-name"
            type="text"
            placeholder="例如：2026 国庆关西游"
            bind:value={name}
            required
          />
        </div>

        <div class="space-y-1.5">
          <label for="trip-note" class="block text-xs font-medium text-foreground">
            备注说明（选填）
          </label>
          <Textarea
            id="trip-note"
            rows={3}
            placeholder="同行人员、行程简述或注意事项…"
            bind:value={note}
          />
        </div>

        {#if formError}
          <p role="alert" class="rounded-lg border border-destructive-border bg-destructive-soft px-3 py-2 text-xs text-destructive-muted">
            {formError}
          </p>
        {/if}
      </DialogBody>

      <DialogFooter>
        <Button type="button" variant="outline" disabled={submitting} onclick={() => (open = false)}>
          取消
        </Button>
        <Button type="submit" disabled={submitting}>
          {#if submitting}
            <Spinner class="size-4" />
          {/if}
          <span>{editing ? "保存修改" : "创建旅行"}</span>
        </Button>
      </DialogFooter>
    </form>
  </DialogContent>
</Dialog>
