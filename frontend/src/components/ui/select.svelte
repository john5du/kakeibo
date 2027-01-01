<script lang="ts">
  import type { Snippet } from "svelte";
  import { on } from "svelte/events";
  import { Select as SelectPrimitive } from "bits-ui";

  let {
    value = $bindable(""),
    onValueChange,
    disabled = false,
    items,
    children
  }: {
    value?: string;
    onValueChange?: (value: string) => void;
    disabled?: boolean;
    items?: { value: string; label: string; disabled?: boolean }[];
    children?: Snippet;
  } = $props();

  let open = $state(false);

  $effect(() => {
    if (!open) return;

    // A finger can pan outside the menu even when the sheet is already at
    // its scroll limit. Native pans cancel the pointer without a click.
    function dismissOutside(event: Event) {
      if (event.target instanceof Element && !event.target.closest("[data-select-content]")) {
        open = false;
      }
    }
    const offPan = on(document, "pointercancel", dismissOutside, { capture: true });
    const offWheel = on(document, "wheel", dismissOutside, { capture: true, passive: true });
    // The portalled list also scrolls itself on open and keyboard navigation.
    const offScroll = on(document, "scroll", ({ target }) => {
      if (target === document || (target instanceof HTMLElement && target.hasAttribute("data-dialog-body"))) {
        open = false;
      }
    }, { capture: true });
    return () => {
      offPan();
      offWheel();
      offScroll();
    };
  });
</script>

<SelectPrimitive.Root
  type="single"
  bind:open
  bind:value
  {onValueChange}
  {disabled}
  {items}
>
  {@render children?.()}
</SelectPrimitive.Root>
