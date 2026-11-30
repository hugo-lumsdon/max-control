<script>
  import ReadingAge from './ReadingAge.svelte';
  import BoostTimer from './BoostTimer.svelte';
  export let operations = [];
  export let members = [];
  export let showLogs = () => {};
  const temperature = (value) =>
    value == null ? '—' : Number(value).toFixed(1);
</script>

<div class="room-hardware">
  {#each members as unit}
    <div class="hardware-device">
      <div>
        <strong>
          {unit.name ||
            (unit.type === 3 ? 'Wall thermostat' : 'Radiator valve')}
        </strong><small>{unit.address}</small>
      </div>
      <div>
        <span>Temperature</span><strong>{temperature(unit.actual)}°C</strong>
        {#if unit.actual != null}<ReadingAge
            timestamp={unit.actualUpdated}
          />{/if}
        {#if unit.actual == null}<small>
            {unit.valid ? 'Not reported by Cube' : 'Data unavailable'}
          </small>{/if}
      </div>
      <div>
        <span>Reported target</span><strong>
          {temperature(unit.target)}° · {unit.mode || 'unknown'}
        </strong>
      </div>
      {#if unit.type !== 3}<div>
          <span>Valve open</span><strong>{unit.valve ?? '—'}%</strong>
        </div>{/if}
      {#if unit.boostMinutes != null}<div>
          <span>Boost duration</span><strong>{unit.boostMinutes} min</strong>
        </div>{/if}
      <BoostTimer {unit} {operations} />
      <div class="hardware-warnings">
        {#if !unit.valid}<span>
            Cube data unavailable
          </span>{/if}{#if unit.batteryLow}<span>
            Low battery
          </span>{/if}{#if unit.linkError}<span>Link error flagged</span>{/if}
      </div>
      <button class="text-button" onclick={() => showLogs(unit.address)}>
        Logs
      </button>
    </div>
  {/each}
</div>
