// The HTTP boundary owns status checking; callers receive data or an Error.
export async function request(path, { method = 'GET', body, signal } = {}) {
  const response = await fetch(`/api/${path}`, {
    method,
    signal,
    headers: body === undefined ? {} : { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  if (!response.ok)
    throw Error((await response.text()).trim() || `HTTP ${response.status}`);
  return response.json();
}
