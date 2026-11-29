<script>
  import {
    DAYS as days,
    WEEK_ORDER as order,
    createLayerTracker,
    replaceDays,
    sameDay,
  } from './schedule.js';
  export let baseline = [];
  export let selectedDays = [2];
  export let layerHistory = [];
  const programmeLayers = createLayerTracker(layerHistory);
  function trackLayers(week) {
    const result = programmeLayers(week);
    layerHistory = result;
    return result;
  }
  let copySource = 2;
  $: mixed = selectedDays.some(
    (day) => !sameDay(schedule[day], schedule[selectedDay]),
  );
  $: editingDisabled = disabled || !selectedDays.length || mixed;
  $: canRevert = selectedDays.some(
    (day) =>
      baseline[day] &&
      JSON.stringify(schedule[day]) !== JSON.stringify(baseline[day]),
  );
  $: scopeLabel =
    selectedDays.length === 7
      ? 'all days'
      : selectedDays.map((day) => days[day].slice(0, 3)).join(', ');
  export let schedule = [];
  export let disabled = false;
  export let onChange = () => {};
  export let selectedDay = 2;
  export let selectedPeriod = 0;
  export let history = [];
  let drag = null,
    chart,
    width = 860,
    error = '',
    nameUndoCaptured = false;
  $: layers = trackLayers(schedule);
  $: dayColours = Object.fromEntries(
    layers.flatMap((layer) => layer.days.map((day) => [day, layer.colour])),
  );
  $: activeColour = dayColours[selectedDay];
  $: overlayPaths =
    (x,
    y,
    layers.map((layer) => ({ ...layer, path: stepPath(layer.periods) })));
  const L = 54,
    R = 24,
    T = 27,
    H = 220,
    B = 38;
  const time = (m) =>
    `${String(Math.floor(m / 60)).padStart(2, '0')}:${String(m % 60).padStart(2, '0')}`;
  const clamp = (v, min, max) => Math.max(min, Math.min(max, v));
  $: periods = schedule[selectedDay] || [];
  $: selectedPeriod = Math.min(selectedPeriod, Math.max(0, periods.length - 1));
  $: period = periods[selectedPeriod];
  $: temperatures = schedule.length
    ? schedule.flat().map((p) => Number(p.temperature) || 5)
    : [20];
  $: low =
    drag?.low ??
    Math.max(5, Math.floor((Math.min(...temperatures) - 3) / 2) * 2);
  $: high =
    drag?.high ??
    Math.min(
      30,
      Math.max(low + 4, Math.ceil((Math.max(...temperatures) + 3) / 2) * 2),
    );
  $: range = Math.max(4, high - low);
  $: plotWidth = Math.max(400, width - L - R);
  $: plotHeight = H - T - B;
  $: ticks = Array.from(
    { length: Math.floor(range / 2) + 1 },
    (_, i) => low + i * 2,
  ).filter((t) => t <= high);
  $: line = (x, y, stepPath(periods));
  $: area = periods.length
    ? `${line} L${x(1440)},${H - B} L${L},${H - B} Z`
    : '';
  $: startTime = selectedPeriod ? periods[selectedPeriod - 1]?.until : 0;
  $: x = (minute) => L + (minute / 1440) * plotWidth;
  $: y = (temp) => T + ((high - temp) / range) * plotHeight;
  function stepPath(p) {
    if (!p.length) return '';
    let d = `M${L},${y(p[0].temperature)}`;
    for (let i = 0; i < p.length; i++) {
      d += ` H${x(p[i].until)}`;
      if (i < p.length - 1) d += ` V${y(p[i + 1].temperature)}`;
    }
    return d;
  }
  function miniature(p) {
    if (!p?.length) return '';
    let d = `M0,${(30 - p[0].temperature) * 1.6}`;
    for (let i = 0; i < p.length; i++) {
      d += ` H${p[i].until / 14.4}`;
      if (i < p.length - 1) d += ` V${(30 - p[i + 1].temperature) * 1.6}`;
    }
    return d;
  }
  function remember() {
    history = [...history.slice(-29), structuredClone(schedule)];
    error = '';
  }
  // A graph edit affects only the explicitly selected, matching days.
  function changed(propagate = true) {
    if (propagate)
      for (const day of selectedDays)
        if (day !== selectedDay)
          schedule[day] = structuredClone(schedule[selectedDay]);
    schedule = [...schedule];
    error = '';
    onChange();
  }
  function selectLayer(layer) {
    if (drag) return;
    selectedDay = layer.day;
    selectedPeriod = 0;
    selectedDays = [...layer.days];
    error = '';
  }
  function selectDay(day) {
    if (drag) return;
    selectedDay = day;
    selectedPeriod = 0;
    selectedDays = [day];
    copySource = order.find((source) => source !== day);
    error = '';
  }
  function toggleDay(day) {
    if (drag) return;
    if (selectedDays.includes(day))
      selectedDays = selectedDays.filter((value) => value !== day);
    else
      selectedDays = order.filter(
        (value) => selectedDays.includes(value) || value === day,
      );
    if (selectedDays.length && !selectedDays.includes(selectedDay))
      selectedDay = selectedDays[0];
    error = '';
  }
  function copyFrom() {
    if (disabled || !selectedDays.length) return;
    remember();
    schedule = replaceDays(schedule, selectedDays, schedule[copySource]);
    changed(false);
  }
  function revert() {
    if (disabled || !canRevert) return;
    remember();
    for (const day of selectedDays)
      if (baseline[day]) schedule = replaceDays(schedule, [day], baseline[day]);
    changed(false);
  }
  function layerName(layer) {
    return layer.days.length === 7
      ? 'Every day'
      : layer.days.map((d) => days[d].slice(0, 3)).join(' · ');
  }
  function undo() {
    if (!history.length) return;
    schedule = history.at(-1);
    history = history.slice(0, -1);
    changed(false);
  }
  // Convert pointer coordinates through the SVG transform, then snap to native units.
  function coordinates(event) {
    const p = new DOMPoint(event.clientX, event.clientY).matrixTransform(
      chart.getScreenCTM().inverse(),
    );
    return {
      minute: Math.round(((p.x - L) / plotWidth) * 288) * 5,
      temperature:
        Math.round((high - ((p.y - T) / plotHeight) * range) * 2) / 2,
    };
  }
  // Freeze the vertical scale for a drag; cancel restores one complete undo entry.
  function begin(event, index) {
    if (editingDisabled) return;
    event.preventDefault();
    event.stopPropagation();
    selectedPeriod = index;
    remember();
    event.currentTarget.setPointerCapture(event.pointerId);
    drag = { index, low, high, moved: false };
  }
  function move(event) {
    if (!drag) return;
    const p = coordinates(event),
      i = drag.index;
    const temp = clamp(p.temperature, 5, 30);
    const min = (i > 1 ? periods[i - 2].until : 0) + 5,
      max = periods[i].until - 5;
    const minute = i ? clamp(p.minute, min, max) : 0;
    if (
      periods[i].temperature === temp &&
      (!i || periods[i - 1].until === minute)
    )
      return;
    periods[i].temperature = temp;
    if (i) periods[i - 1].until = minute;
    drag.moved = true;
    changed();
  }
  function finish() {
    if (drag && !drag.moved) history = history.slice(0, -1);
    drag = null;
  }
  function cancel() {
    if (drag) {
      schedule = history.at(-1);
      history = history.slice(0, -1);
      drag = null;
      changed(false);
    }
  }
  function keyboard(event, index) {
    if (editingDisabled) return;
    if (
      ![
        'ArrowLeft',
        'ArrowRight',
        'ArrowUp',
        'ArrowDown',
        'Delete',
        'Backspace',
      ].includes(event.key)
    )
      return;
    event.preventDefault();
    selectedPeriod = index;
    if (['Delete', 'Backspace'].includes(event.key)) {
      remove();
      return;
    }
    remember();
    const step = event.shiftKey ? 30 : 5;
    if (event.key === 'ArrowUp' || event.key === 'ArrowDown')
      periods[index].temperature = clamp(
        periods[index].temperature + (event.key === 'ArrowUp' ? 0.5 : -0.5),
        5,
        30,
      );
    else if (index) {
      const min = (index > 1 ? periods[index - 2].until : 0) + 5;
      periods[index - 1].until = clamp(
        periods[index - 1].until + (event.key === 'ArrowLeft' ? -step : step),
        min,
        periods[index].until - 5,
      );
    }
    changed();
  }
  function insert(minute, temperature) {
    if (editingDisabled || periods.length >= 13) return;
    minute = clamp(Math.round(minute / 5) * 5, 5, 1435);
    const index = periods.findIndex((p) => p.until > minute);
    if (index < 0 || minute === (index ? periods[index - 1].until : 0)) return;
    remember();
    const old = periods[index];
    periods.splice(index, 0, { ...old, until: minute });
    periods[index + 1] = {
      until: old.until,
      temperature: clamp(Math.round(temperature * 2) / 2, 5, 30),
    };
    selectedPeriod = index + 1;
    changed();
  }
  function doubleClick(event) {
    if (event.target.closest('.graph-point')) return;
    const p = coordinates(event);
    if (
      p.minute <= 0 ||
      p.minute >= 1440 ||
      p.temperature < 5 ||
      p.temperature > 30
    )
      return;
    insert(p.minute, p.temperature);
  }
  function add() {
    const start = selectedPeriod ? periods[selectedPeriod - 1].until : 0,
      end = period?.until ?? 1440;
    const midpoint = Math.floor((start + end) / 10) * 5;
    if (midpoint <= start || midpoint >= end) {
      error = 'This period is too short to split.';
      return;
    }
    insert(midpoint, period.temperature);
  }
  function remove() {
    if (editingDisabled || periods.length < 2) return;
    remember();
    if (selectedPeriod)
      periods[selectedPeriod - 1].until = periods[selectedPeriod].until;
    periods.splice(selectedPeriod, 1);
    selectedPeriod = Math.max(0, selectedPeriod - 1);
    changed();
  }
  function setTemperature(event) {
    if (editingDisabled) return;
    const value = Number(event.target.value);
    if (
      event.target.value === '' ||
      !Number.isFinite(value) ||
      value < 5 ||
      value > 30 ||
      (value * 2) % 1
    ) {
      error = 'Temperature must be 5–30°C in 0.5°C steps.';
      return;
    }
    if (value === period.temperature) return;
    remember();
    period.temperature = value;
    changed();
  }
  function setName(event) {
    if (editingDisabled) return;
    const name = event.target.value.trim();
    if (
      name &&
      periods.some(
        (point, index) =>
          index !== selectedPeriod &&
          point.name?.toLowerCase() === name.toLowerCase(),
      )
    ) {
      error = 'Use a different point name within this day.';
      return;
    }
    if (name === (period.name || '')) return;
    if (!nameUndoCaptured) {
      remember();
      nameUndoCaptured = true;
    }
    if (name) period.name = name;
    else delete period.name;
    changed();
  }
  function setStart(event) {
    if (editingDisabled) return;
    const [h, m] = event.target.value.split(':').map(Number),
      value = h * 60 + m;
    const min =
        (selectedPeriod > 1 ? periods[selectedPeriod - 2].until : 0) + 5,
      max = period.until - 5;
    if (!Number.isFinite(value) || value < min || value > max || value % 5) {
      error = 'Use a five-minute time between the neighbouring points.';
      return;
    }
    if (value === startTime) return;
    remember();
    periods[selectedPeriod - 1].until = value;
    changed();
  }
</script>

<section class="graph-editor" aria-label="Weekly temperature graph">
  <div class="week-strip" role="group" aria-label="Select days to edit">
    {#each order as day}<div
        class="day-tile"
        class:day-selected={selectedDays.includes(day)}
        style={`--day-colour:${dayColours[day]}`}
      >
        <button
          aria-label={`Edit ${days[day]} only`}
          onclick={() => selectDay(day)}
        >
          <span class="day-name"><i></i>{days[day].slice(0, 3)}</span><svg
            viewBox="0 0 100 40"
            aria-hidden="true"
          >
            <path d={miniature(schedule[day])} />
          </svg>
        </button><input
          type="checkbox"
          aria-label={`Include ${days[day]} in edit`}
          checked={selectedDays.includes(day)}
          onchange={() => toggleDay(day)}
        />
      </div>{/each}
  </div>
  <div class="editor-toolbar">
    <div class="editing-context">
      <strong>
        {selectedDays.length ? 'Editing ' + scopeLabel : 'Select days to edit'}
      </strong><span>Same colour, same programme</span>
    </div>
    <div class="graph-tools">
      <slot />
      <button
        class="secondary"
        disabled={!history.length || disabled}
        onclick={undo}
      >
        Undo
      </button><button
        class="secondary"
        disabled={periods.length >= 13 || editingDisabled}
        onclick={add}
      >
        Add point
      </button>
    </div>
  </div>
  {#if mixed}<p class="selection-notice">
      These days have different programmes. Use a programme below for the
      selected days, or select one day to edit its graph.
    </p>{/if}
  <div class="graph-scroll">
    <div class="graph-surface" bind:clientWidth={width}>
      <svg
        bind:this={chart}
        class="temperature-graph"
        viewBox={`0 0 ${width} ${H}`}
        role="group"
        aria-label="All seven days: temperature versus time"
        style={`--accent:${activeColour}`}
        ondblclick={doubleClick}
      >
        <rect x={L} y={T} width={plotWidth} height={plotHeight} fill="#fff" />
        <rect
          x={L}
          y={T}
          width={x(360) - L}
          height={plotHeight}
          fill="#f6f7f8"
        /><rect
          x={x(1320)}
          y={T}
          width={x(1440) - x(1320)}
          height={plotHeight}
          fill="#f6f7f8"
        />
        {#each ticks as tick}<line
            class="graph-grid"
            x1={L}
            x2={width - R}
            y1={y(tick)}
            y2={y(tick)}
          /><text
            class="axis-label"
            x={L - 13}
            y={y(tick) + 4}
            text-anchor="end"
          >
            {tick}°
          </text>{/each}
        {#each [0, 3, 6, 9, 12, 15, 18, 21, 24] as hour}<line
            class="graph-grid vertical"
            x1={x(hour * 60)}
            x2={x(hour * 60)}
            y1={T}
            y2={H - B}
          /><text
            class="axis-label"
            x={x(hour * 60)}
            y={H - 16}
            text-anchor="middle"
          >
            {String(hour).padStart(2, '0')}:00
          </text>{/each}
        <text class="axis-title" x={L - 13} y="15" text-anchor="end">°C</text>
        {#each overlayPaths.filter((layer) => !layer.days.includes(selectedDay)) as layer}<path
            class="week-layer-line"
            d={layer.path}
            style={`--layer:${layer.colour}`}
          /><path
            class="week-layer"
            d={layer.path}
            style={`--layer:${layer.colour}`}
            role="button"
            tabindex="0"
            aria-label={`Edit ${layerName(layer)} schedule`}
            onclick={(event) => {
              event.stopPropagation();
              selectLayer(layer);
            }}
            onkeydown={(event) => {
              if (event.key === 'Enter' || event.key === ' ') {
                event.preventDefault();
                selectLayer(layer);
              }
            }}
          />{/each}
        <path class="layer-area" d={area} fill={activeColour} opacity=".045" />
        <path class="programme-line" d={line} />

        {#each periods as p, i}{@const start = i
            ? periods[i - 1].until
            : 0}<path
            class="period-hit"
            d={`M${x(start)},${y(p.temperature)} H${x(p.until)}`}
            role="button"
            tabindex="0"
            aria-label={`${days[selectedDay]} period ${i + 1}, ${time(start)} to ${time(p.until)}, ${p.temperature} degrees`}
            onclick={() => (selectedPeriod = i)}
            onkeydown={(event) => {
              if (event.key === 'Enter' || event.key === ' ') {
                event.preventDefault();
                selectedPeriod = i;
              }
            }}
          />{/each}
        {#if period}<line
            class="selected-guide"
            x1={x(startTime)}
            x2={x(startTime)}
            y1={T}
            y2={H - B}
          />{/if}
        {#each periods as p, i}{@const start = i ? periods[i - 1].until : 0}<g
            class="graph-point"
            class:point-active={selectedPeriod === i}
            role="button"
            tabindex={editingDisabled ? -1 : 0}
            aria-label={`${days[selectedDay]} point ${i + 1}, ${time(start)}, ${p.temperature} degrees. Drag to edit or use arrow keys.`}
            onpointerdown={(e) => begin(e, i)}
            onpointermove={move}
            onpointerup={finish}
            onpointercancel={cancel}
            onkeydown={(e) => keyboard(e, i)}
            onclick={() => (selectedPeriod = i)}
          >
            <circle
              class="point-hit"
              cx={x(start)}
              cy={y(p.temperature)}
              r="15"
            /><circle
              class="point-halo"
              cx={x(start)}
              cy={y(p.temperature)}
              r="11"
            /><circle
              class="point-dot"
              cx={x(start)}
              cy={y(p.temperature)}
              r={selectedPeriod === i ? 6 : 4.5}
            />
          </g>{/each}
        {#if period}<g
            class="point-label"
            transform={`translate(${clamp(x(startTime), L + 57, width - R - 57)},${clamp(y(period.temperature) - 30, period.name ? 38 : 15, H - B - 25)})`}
          >
            {#if period.name}<text
                class="point-name-label"
                text-anchor="middle"
                y="-21"
              >
                {period.name.length > 24
                  ? period.name.slice(0, 23) + '…'
                  : period.name}
              </text>{/if}
            <rect x="-55" y="-13" width="110" height="24" rx="5" /><text
              text-anchor="middle"
              y="3"
            >
              {time(startTime)} · {period.temperature.toFixed(1)}°C
            </text>
          </g>{/if}
      </svg>
    </div>
  </div>
  {#if period}<div class="point-inspector">
      <div class="point-identity">
        <span>{days[selectedDay]} · {selectedPeriod + 1}</span>
        <input
          aria-label="Point name (optional)"
          placeholder="Name (optional)"
          maxlength="80"
          value={period.name || ''}
          disabled={editingDisabled}
          onfocus={() => (nameUndoCaptured = false)}
          oninput={setName}
          onblur={(event) => (event.target.value = period.name || '')}
        />
      </div>
      <label>
        Start time {#if selectedPeriod === 0}<span class="fixed-time">
            00:00
          </span>{:else}<input
            aria-label="Point start time"
            type="time"
            step="300"
            value={time(startTime)}
            oninput={setStart}
            onblur={(event) => (event.target.value = time(startTime))}
            disabled={editingDisabled}
          />{/if}
      </label><label>
        Temperature
        <div class="degree-field">
          <input
            aria-label="Point temperature"
            type="number"
            min="5"
            max="30"
            step="0.5"
            value={period.temperature}
            oninput={setTemperature}
            onblur={(event) => (event.target.value = period.temperature)}
            disabled={editingDisabled}
          /><span>°C</span>
        </div>
      </label>
      <div class="point-duration">
        <span>Until</span><strong>{time(period.until)}</strong>
      </div>
      <button
        class="remove-point"
        disabled={periods.length < 2 || editingDisabled}
        onclick={remove}
      >
        Remove point
      </button>
    </div>{/if}
  {#if error}<p class="validation" role="alert">{error}</p>{/if}
  <div class="graph-bottom">
    <div class="day-actions">
      <label for="copy-source">
        Use programme from <select id="copy-source" bind:value={copySource}>
          {#each order as day}<option value={day}>{days[day]}</option>{/each}
        </select>
      </label><button
        class="secondary"
        disabled={disabled ||
          !selectedDays.length ||
          selectedDays.every(
            (day) =>
              JSON.stringify(schedule[day]) ===
              JSON.stringify(schedule[copySource]),
          )}
        onclick={copyFrom}
      >
        Replace {scopeLabel || 'selected days'}
      </button><button
        class="text-button"
        disabled={disabled || !canRevert}
        onclick={revert}
      >
        Revert {scopeLabel || 'selected days'} edits
      </button>
    </div>
  </div>
</section>
