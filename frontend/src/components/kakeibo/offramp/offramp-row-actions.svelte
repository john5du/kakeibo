<script lang="ts">
  import { Pencil, Trash2 } from "@lucide/svelte";
  import { Button } from "@/components/ui/button";

  let { label, onEdit, onDelete }: {
    label: string;
    onEdit: () => void;
    onDelete: () => void;
  } = $props();
</script>

<Button
  type="button" variant="ghost" size="icon-sm"
  class="text-muted-foreground hover:text-foreground"
  onclick={onEdit} title="编辑" aria-label={`编辑 ${label}`}
>
  <Pencil class="size-3.5" aria-hidden="true" />
</Button>
<Button
  type="button" variant="ghost" size="icon-sm"
  class="text-muted-foreground hover:text-destructive-muted"
  onclick={onDelete} title="删除" aria-label={`删除 ${label}`}
>
  <Trash2 class="size-3.5" aria-hidden="true" />
</Button>
