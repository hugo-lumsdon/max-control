<script>
  export let name = 'rooms';
  export let size = 18;
  const paths = {
    move: 'M8 5h.01M16 5h.01M8 12h.01M16 12h.01M8 19h.01M16 19h.01',
    cube: 'M3 7l9-4 9 4v11l-9 4-9-4V7Zm0 0 9 4 9-4M12 11v11M6 13v2m3-1v2M15 14h3m-3 3h3',
    rooms: 'M3 10.5 12 3l9 7.5M5 9v12h5v-7h4v7h5V9',
    schedule:
      'M5 3v4m14-4v4M3 10h18M5 5h14a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7a2 2 0 0 1 2-2m2 9h3m4 0h3m-10 4h3',
    activity: 'M3 12h4l3-8 4 16 3-8h4',
    logs: 'M8 7h11M8 12h11M8 17h11M4 7h.01M4 12h.01M4 17h.01',
    settings:
      'M12 8v8m-4-4h8M5 3h14a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2',
    group: 'M3 4h7v7H3zM14 4h7v7h-7zM3 15h7v6H3zM14 15h7v6h-7z',
    exception: 'M12 3v12m0 5h.01M4 3h16v18H4z',
  };
</script>

<svg
  width={size}
  height={size}
  viewBox="0 0 24 24"
  fill="none"
  stroke="currentColor"
  stroke-width="1.5"
  stroke-linecap="round"
  stroke-linejoin="round"
  aria-hidden="true"
>
  <path d={paths[name] || paths.rooms} />
</svg>
