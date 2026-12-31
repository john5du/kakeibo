<script lang="ts">
  import ConfirmDialog from "@/components/ui/confirm-dialog.svelte";
  import { emitToast } from "@/lib/toast";

  interface DeleteRequest {
    title: string;
    description: string;
    success: string;
    remove: () => Promise<{ deleted: boolean }>;
  }

  let { onDeleted }: { onDeleted: () => Promise<void> } = $props();
  let pending = $state<DeleteRequest | null>(null);
  let open = $state(false);
  let busy = $state(false);

  export function request(action: DeleteRequest) {
    if (busy) return;
    pending = action;
    open = true;
  }

  async function confirm() {
    if (!pending || busy) return;
    busy = true;
    try {
      await pending.remove();
      emitToast({ level: "success", message: pending.success });
      open = false;
      await onDeleted();
    } catch (err) {
      emitToast({ level: "error", message: err instanceof Error ? err.message : "删除失败" });
    } finally {
      busy = false;
    }
  }
</script>

<ConfirmDialog
  bind:open
  title={pending?.title ?? ""}
  description={pending?.description ?? ""}
  confirmLabel="确认删除"
  {busy}
  onConfirm={confirm}
/>
