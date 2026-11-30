<script>
  import ReadingAge from './ReadingAge.svelte';
  import BoostTimer from './BoostTimer.svelte';
  export let unit,
    operations = [];
  export let onLogs = () => {};
  const temp = (value) =>
    value == null ? '—' : `${Number(value).toFixed(1)}°C`;
</script>

<div class="card-valve">
  <div class="card-valve-title">
    <strong title={unit.name}>{unit.name || 'Thermostat'}</strong><button
      class="text-button"
      onclick={() => onLogs(unit.address)}
    >
      Logs
    </button>
  </div>
  <div class="card-valve-id">
    {unit.address} · {unit.valid ? 'Valid Cube record' : 'Data unavailable'}
  </div>
  <dl>
    <div>
      <dt>Measured</dt>
      <dd>
        {temp(unit.actual)}
        {#if unit.actual != null}<ReadingAge
            timestamp={unit.actualUpdated}
          />{/if}
      </dd>
    </div>
    <div>
      <dt>Reported target</dt>
      <dd>{temp(unit.target)}</dd>
    </div>
    <div>
      <dt>Programme now</dt>
      <dd
        title={unit.targetDiffers
          ? 'Reported target differs from the programme'
          : ''}
      >
        {temp(unit.scheduledTarget)}
      </dd>
    </div>
    <div>
      <dt>Valve open</dt>
      <dd>{unit.valve == null ? '—' : `${unit.valve}%`}</dd>
    </div>
    <div>
      <dt>Battery</dt>
      <dd>{unit.batteryLow ? 'Low battery' : unit.valid ? 'OK' : 'Unknown'}</dd>
    </div>
    <div>
      <dt>Boost</dt>
      <dd>{unit.boostMinutes == null ? '—' : `${unit.boostMinutes} min`}</dd>
    </div>
    <div>
      <dt>Status</dt>
      <dd title={unit.errorDetail || ''}>
        {unit.linkError
          ? 'Link error'
          : unit.deviceError
            ? unit.errorDetail || 'Cube command error'
            : unit.mode || 'Unknown'}
      </dd>
    </div>
  </dl>
  <BoostTimer {unit} {operations} />
</div>
