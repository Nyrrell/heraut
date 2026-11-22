<script lang="ts">
  // Step 6a: text only (escaped by Svelte). Discord-flavored Markdown
  // rendering comes in step 6b.
  let { text, format }: { text: string; format: "markdown" | "text" } = $props();
</script>

<div class="content" data-format={format}>{text}</div>

<style>
  .content {
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
</style>
