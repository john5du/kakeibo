<script lang="ts">
  import { LoaderCircle } from "@lucide/svelte";
  import { cn } from "@/lib/utils";

  let { class: className = "h-4 w-4" }: { class?: string } = $props();
</script>

<LoaderCircle class={cn("animate-spin", className)} aria-hidden="true" />
