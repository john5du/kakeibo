<script lang="ts">
  import { Button } from "@/components/ui/button";
  import { cn } from "@/lib/utils";

  let { result, page, totalPages, onChange, class: className }: {
    result: { page: number; total: number };
    page: number;
    totalPages: number;
    onChange: (page: number) => void;
    class?: string;
  } = $props();
</script>

<div class={cn("flex flex-wrap items-center justify-between gap-3 border-t border-border", className)}>
  <span class="font-body text-sm text-muted-foreground">
    第 <span class="num font-mono text-foreground">{result.page}</span> / <span class="num font-mono">{totalPages}</span> 页，共 <span class="num font-mono text-foreground">{result.total}</span> 条
  </span>
  <div class="ml-auto flex items-center gap-2 max-[380px]:grid max-[380px]:w-full max-[380px]:grid-cols-2">
    <Button type="button" variant="secondary" size="sm" disabled={page <= 1} onclick={() => onChange(page - 1)}>
      上一页
    </Button>
    <Button type="button" variant="secondary" size="sm" disabled={page >= totalPages} onclick={() => onChange(page + 1)}>
      下一页
    </Button>
  </div>
</div>
