<script>
  import { orderedRooms, stepLayoutRoom } from './room-layout.js';
  export let rooms = [],
    layout = { groups: [], order: [], placements: {} };
  export let onChange = () => {};
  let newName = '';
  $: ordered = orderedRooms(rooms, layout);
  function add() {
    const name = newName.trim();
    if (
      !name ||
      layout.groups.some(
        (group) => group.name.toLowerCase() === name.toLowerCase(),
      )
    )
      return;
    onChange({
      ...layout,
      groups: [
        ...layout.groups,
        { id: crypto.randomUUID(), name: name.slice(0, 40) },
      ],
    });
    newName = '';
  }
  function remove(id) {
    onChange({
      ...layout,
      groups: layout.groups.filter((group) => group.id !== id),
      placements: Object.fromEntries(
        Object.entries(layout.placements).filter(([, group]) => group !== id),
      ),
    });
  }
</script>

<details class="room-layout-menu">
  <summary>Layout</summary>
  <div class="room-layout-panel">
    <h2>Room organisation</h2>
    <p class="hint">
      Drag cards to order them or move between sections. Saved in this browser
      for this Cube.
    </p>
    <form
      onsubmit={(event) => {
        event.preventDefault();
        add();
      }}
    >
      <input
        aria-label="New section name"
        bind:value={newName}
        maxlength="40"
        placeholder="e.g. Ground floor"
      /><button class="secondary" disabled={!newName.trim()}>
        Add section
      </button>
    </form>
    {#each layout.groups as group}<div class="layout-group-edit">
        <input
          aria-label={`Section name ${group.name}`}
          value={group.name}
          maxlength="40"
          onchange={(event) => {
            const name = event.target.value.trim();
            if (name)
              onChange({
                ...layout,
                groups: layout.groups.map((item) =>
                  item.id === group.id ? { ...item, name } : item,
                ),
              });
          }}
        /><button
          class="text-button"
          aria-label={`Remove section ${group.name}`}
          onclick={() => remove(group.id)}
        >
          Remove
        </button>
      </div>{/each}
    <div class="layout-room-list">
      {#each ordered as room}<div class="layout-room-row">
          <span>{room.name}</span><select
            aria-label={`Section for ${room.name}`}
            value={layout.placements[room.id] || ''}
            onchange={(event) =>
              onChange({
                ...layout,
                placements: {
                  ...layout.placements,
                  [room.id]: event.target.value,
                },
              })}
          >
            <option value="">
              Other rooms
            </option>{#each layout.groups as group}<option value={group.id}>
                {group.name}
              </option>{/each}
          </select><button
            class="text-button"
            aria-label={`Move ${room.name} up`}
            onclick={() => onChange(stepLayoutRoom(layout, rooms, room.id, -1))}
          >
            ↑
          </button><button
            class="text-button"
            aria-label={`Move ${room.name} down`}
            onclick={() => onChange(stepLayoutRoom(layout, rooms, room.id, 1))}
          >
            ↓
          </button>
        </div>{/each}
    </div>
  </div>
</details>
