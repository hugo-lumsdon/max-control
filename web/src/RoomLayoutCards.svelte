<script>
  import RoomCard from './RoomCard.svelte';
  import { layoutSections, moveLayoutRoom } from './room-layout.js';
  export let rooms = [],
    allRooms = [],
    layout = { groups: [], order: [], placements: {} },
    connected = false,
    operations = [],
    drafts = new Map();
  export let onChange = () => {},
    onReload = async () => {},
    onLogs = () => {},
    onProgramme = () => {};
  let dragged = null;
  $: sections = layoutSections(rooms, layout);
  function move(before, group) {
    if (dragged != null) {
      onChange(moveLayoutRoom(layout, allRooms, dragged, before, group));
      dragged = null;
    }
  }
</script>

<div class="room-layout-sections">
  {#each sections as section}
    {#if section.rooms.length || layout.groups.length}<section
        class="room-layout-section"
        aria-label={layout.groups.length ? section.name : 'Room cards'}
        ondragover={(event) => {
          if (dragged != null) event.preventDefault();
        }}
        ondrop={(event) => {
          event.preventDefault();
          move(null, section.id);
        }}
      >
        {#if layout.groups.length}<h2>
            {section.name}<span>{section.rooms.length}</span>
          </h2>{/if}
        <div class="room-grid">
          {#each section.rooms as room (room.id)}<RoomCard
              {room}
              {connected}
              {operations}
              {drafts}
              {onReload}
              {onLogs}
              onProgramme={() => onProgramme(room)}
              onMoveStart={() => (dragged = room.id)}
              onMoveEnd={() => (dragged = null)}
              onMoveBefore={() => move(room.id, section.id)}
            />{/each}
        </div>
        {#if !section.rooms.length}<p class="layout-drop-hint">
            Drop a room here
          </p>{/if}
      </section>{/if}
  {/each}
</div>
