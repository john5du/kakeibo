<script lang="ts">
  import type { Snippet } from "svelte";

  let { kind, identity, figures, actions, longAmounts = false }: {
    kind: "cost" | "batch" | "usage" | "reconciliation";
    identity: Snippet;
    figures: Snippet;
    actions: Snippet;
    longAmounts?: boolean;
  } = $props();
</script>

<div class="record grid items-start gap-x-3 gap-y-2.5 px-4 py-3 text-xs [overflow-wrap:anywhere] hover:bg-surface-subtle/40 sm:px-6 lg:items-center lg:gap-4 lg:py-3.5">
  <div class="identity min-w-0 lg:space-y-1.5">
    {@render identity()}
  </div>
  <div class="actions inline-flex items-center lg:gap-1">
    {@render actions()}
  </div>
  <div
    class="figures grid grid-cols-2 items-start gap-x-4 gap-y-2 sm:grid-cols-4 sm:text-right xl:gap-x-5"
    data-kind={kind}
    data-long={longAmounts}
  >
    {@render figures()}
  </div>
</div>

<style>
  .record { grid-template-columns: minmax(0, 1fr) auto; }
  .actions { grid-area: 1 / 2; }
  .figures { grid-column: 1 / -1; }
  @media (width < 64rem) {
    .record {
      padding-top: var(--space-xs);
      row-gap: var(--space-2xs);
    }
    /* Only the first line shares a row with the edit and delete controls. */
    .identity { display: contents; }
    .identity > :global(:first-child) { min-height: 2.75rem; }
    .identity > :global(:not(:first-child)) { grid-column: 1 / -1; }
    .actions { margin-right: -0.5rem; }
    .figures {
      border-top: 1px solid var(--color-rule);
      margin-top: var(--space-2xs);
      padding-top: var(--space-xs);
    }
  }
  @media (width < 40rem) {
    .figures > :global(:nth-child(even)) { text-align: right; }
  }
  @media (width < 24rem) {
    .figures[data-long="true"] { grid-template-columns: 1fr; }
    .figures[data-long="true"] > :global(div) {
      display: grid;
      grid-template-columns: minmax(0, 1fr) auto;
      column-gap: var(--space-xs);
      text-align: right;
    }
    .figures[data-long="true"] :global(p) { grid-column: 2; max-width: 12rem; }
    .figures[data-long="true"] :global(p:first-child) {
      grid-area: 1 / 1 / 4 / 2;
      text-align: left;
    }
  }
  @media (40rem <= width < 48rem) {
    .figures[data-long="true"] { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  }
  @media (width >= 64rem) {
    .record { grid-template-columns: minmax(0, 1fr) auto auto; }
    .actions { grid-column: 3; }
    .figures { grid-area: 1 / 2; }
    .figures[data-kind="batch"] { grid-template-columns: 8rem 8.5rem 8.5rem 6.5rem; }
    .figures[data-kind="usage"] { grid-template-columns: 11.5rem 8.5rem 6.5rem 6.5rem; }
    .figures[data-kind="reconciliation"] { grid-template-columns: 6.5rem 9.5rem 9rem 9rem; }
    .figures[data-long="true"] { grid-template-columns: repeat(4, 9.75rem); }
  }
</style>
