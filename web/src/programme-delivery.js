// Track every selected room, including queue rejection and missing journal entries.
export function programmeDelivery(results, operations) {
  const rows = results.map((result) => ({
    ...result,
    status: result.error
      ? 'failed'
      : operations.find((op) => op.id === result.operation)?.status ||
        'missing',
  }));
  const waiting = rows.some((row) =>
    ['queued', 'sending', 'accepted'].includes(row.status),
  );
  const failed = rows.filter(
    (row) =>
      !['queued', 'sending', 'accepted', 'confirmed', 'simulated'].includes(
        row.status,
      ),
  );
  return {
    waiting,
    failed,
    complete: rows.length > 0 && !waiting && !failed.length,
  };
}
