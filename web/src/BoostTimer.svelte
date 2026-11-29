<script>
  import { onMount } from 'svelte';
  export let unit,
    operations = [];
  let now = Date.now();
  // Only commands accepted by the backend provide an estimated start. Never
  // restart a countdown from a poll or invent a start for a physical button.
  $: operation = operations.find(
    (op) =>
      op.mode === 'boost' &&
      ['accepted', 'confirmed', 'simulated'].includes(op.status) &&
      op.appliedAt &&
      op.boostDurations?.[unit.address] > 0,
  );
  $: seconds = operation
    ? Math.max(
        0,
        Math.ceil(
          (Date.parse(operation.appliedAt) +
            operation.boostDurations[unit.address] * 60000 -
            now) /
            1000,
        ),
      )
    : 0;
  onMount(() => {
    const timer = setInterval(() => (now = Date.now()), 1000);
    return () => clearInterval(timer);
  });
</script>

{#if unit.valid && unit.mode === 'boost'}<span
    class="boost-countdown"
    title="Estimated remaining Boost time; the Cube does not report a countdown"
    aria-label={`Estimated Boost remaining for ${unit.name || unit.address}`}
  >
    {seconds > 0
      ? `≈ ${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}`
      : 'Boost · time unknown'}
  </span>{/if}
