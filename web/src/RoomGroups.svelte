<script>
  import { request } from './api.js';
  // Room groups are reusable destination selections, never hardware rooms.
  export let rooms = [];
  export let groups = [];
  export let onReload = async () => {};
  export let onPlan = () => {};
  let groupName = '',
    groupRooms = [],
    notice = '',
    busy = false;
  async function saveGroup() {
    busy = true;
    try {
      await request('groups', {
        method: 'POST',
        body: { name: groupName.trim(), rooms: groupRooms },
      });
      groupName = '';
      groupRooms = [];
      notice = 'Group saved.';
      await onReload();
    } catch (error) {
      notice = error.message;
    } finally {
      busy = false;
    }
  }
  async function deleteGroup(id) {
    busy = true;
    try {
      await request('groups/' + id, { method: 'DELETE' });
      await onReload();
    } catch (error) {
      notice = error.message;
    } finally {
      busy = false;
    }
  }
</script>

<div class="room-groups">
  <div class="groups-layout">
    <div class="saved-groups">
      {#each groups as g}<section class="saved-group">
          <div>
            <h2>{g.name}</h2>
            <p>
              {g.rooms
                .map(
                  (id) =>
                    rooms.find((r) => r.id === id)?.name || 'Unknown room',
                )
                .join(' · ')}
            </p>
          </div>
          <div class="group-actions">
            <button class="primary" onclick={() => onPlan(g)}>
              Plan this group
            </button><button
              class="text-button"
              onclick={() => deleteGroup(g.id)}
            >
              Remove group
            </button>
          </div>
        </section>{:else}<div class="empty">
          <h2>No groups</h2>
          <p>Create a group to select rooms together.</p>
        </div>{/each}
    </div>
    <section class="form-panel">
      <h2>Create a room group</h2>
      <label for="group-name">Group name</label><input
        id="group-name"
        placeholder="e.g. Downstairs"
        maxlength="80"
        bind:value={groupName}
      />
      <div class="room-checks">
        {#each rooms as room}<label>
            <input
              type="checkbox"
              value={room.id}
              bind:group={groupRooms}
            /><span>{room.name}</span>
          </label>{/each}
      </div>
      <button
        class="primary wide"
        disabled={busy || !groupName.trim() || !groupRooms.length}
        onclick={saveGroup}
      >
        Save group
      </button>
      <p class="hint">
        Groups save room selections for applying schedules together. They do not
        change the Cube's room assignments or link devices.
      </p>
    </section>
  </div>

  {#if notice}<p class="notice" role="status">{notice}</p>{/if}
</div>
