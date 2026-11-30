<script>
  import { onMount } from 'svelte';
  export let timestamp;
  let now = Date.now();
  $: elapsed = Math.max(0, Math.floor((now - Date.parse(timestamp)) / 1000));
  $: age = !Number.isFinite(elapsed)
    ? 'Age unknown'
    : elapsed < 60
      ? `${elapsed}s ago`
      : elapsed < 3600
        ? `${Math.floor(elapsed / 60)}m ago`
        : elapsed < 86400
          ? `${Math.floor(elapsed / 3600)}h ago`
          : `${Math.floor(elapsed / 86400)}d ago`;
  // Advance the age even while the Cube is disconnected; polling must not
  // make an unchanged Cube observation look like a new radio measurement.
  onMount(() => {
    now = Date.now();
    const timer = setInterval(() => (now = Date.now()), 1000);
    return () => clearInterval(timer);
  });
</script>

<small
  class="reading-age"
  title={`Last temperature change observed by this app: ${timestamp || 'unknown'}. Repeated Cube replies do not prove a new valve measurement.`}
  aria-label={`Last reported temperature: ${age}`}
>
  {age}
</small>

<style>
  .reading-age {
    font-size: 11px;
    line-height: 13px;
    font-weight: 400;
    color: var(--muted, #526174);
    white-space: nowrap;
  }
</style>
