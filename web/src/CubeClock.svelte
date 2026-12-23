<script>
  export let state, age;
</script>

<div
  class="cube-clock"
  title="Local time reported by the Cube, at minute precision"
>
  <span>Cube time</span><time datetime={state.cubeTime || undefined}>
    {state.cubeTime?.slice(11) || '—'}
  </time>
  <small>
    {state.cubeTimeEstimated ? 'Estimated · ' : ''}
    {state.detectedTimezone || 'Timezone unknown'} · {state.cubeTimeReadAt
      ? 'read ' + age(state.cubeTimeReadAt)
      : 'not reported'}
  </small>
</div>
