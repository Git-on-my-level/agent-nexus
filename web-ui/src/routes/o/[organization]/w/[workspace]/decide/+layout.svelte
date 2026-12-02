<script>
  let { children } = $props();
</script>

<div class="contents" data-decide-theme>
  {@render children()}
</div>

<style>
  @media (prefers-color-scheme: light) {
    :global(html:has([data-decide-theme])) {
      color-scheme: light;
      --bg: #f6f7fa;
      --bg-soft: #edf0f5;
      --panel: #fcfdff;
      --panel-hover: #e9edf3;
      --line-subtle: #dfe4eb;
      --line: #cbd3df;
      --line-strong: #9ca9bb;
      --fg: #192333;
      --fg-muted: #4a5668;
      --fg-subtle: #5e6a7d;
      --accent: #08758b;
      --accent-hover: #075369;
      --accent-solid: #0e7490;
      --accent-text: #076578;
      --accent-soft: #d9f0f4;
      --danger: #c03542;
      --danger-text: #a62633;
      --danger-soft: #fae7e9;
      --warn: #a66211;
      --warn-text: #80460b;
      --warn-soft: #faf0db;
      --ok: #25805b;
      --ok-text: #176344;
      --ok-soft: #e2f2ea;
      --info: #53657a;
      --shadow-menu: 0 4px 12px rgb(25 35 51 / 12%);
      --shadow-modal: 0 16px 48px rgb(25 35 51 / 22%);
    }

    :global(html:has([data-decide-theme]) select) {
      color-scheme: light;
    }
  }
</style>
