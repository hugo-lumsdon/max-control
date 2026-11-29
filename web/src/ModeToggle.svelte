<script>
  export let value = 'auto',
    disabled = false;
  export let onChange = () => {};
</script>

<div class="mode-toggle" role="group" aria-label="Heating mode">
  <button
    type="button"
    aria-pressed={value === 'auto'}
    {disabled}
    onclick={() => onChange('auto')}
  >
    Auto
  </button>
  <button
    type="button"
    aria-pressed={value === 'manual'}
    {disabled}
    onclick={() => onChange('manual')}
  >
    Manual
  </button>
</div>
