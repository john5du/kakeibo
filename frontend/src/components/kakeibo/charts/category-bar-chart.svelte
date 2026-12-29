<script lang="ts">
  import { decimalToNumber } from "@/lib/format";

  let { amount, peak, color }: { amount: string; peak: number; color: string } = $props();

  const fraction = $derived(peak > 0 ? decimalToNumber(amount) / peak : 0);
</script>

<div class="h-1.5 w-full overflow-hidden bg-surface-subtle" aria-hidden="true">
  <div
    class="h-full"
    style:width={`${fraction * 100}%`}
    style:min-width={fraction > 0 ? "1px" : "0"}
    style:background-color={color || "var(--color-accent-signal)"}
  ></div>
</div>
