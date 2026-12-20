export type Connection = [baseURL: string, username: string, password: string, token: string];

export function errorText(error: unknown) {
  return error instanceof Error ? error.message : String(error);
}

export function bytesText(bytes: number | undefined) {
  if (bytes === undefined) return "—";
  if (bytes >= 1024 ** 4) return `${(bytes / 1024 ** 4).toFixed(2)} TiB`;
  if (bytes >= 1024 ** 3) return `${(bytes / 1024 ** 3).toFixed(2)} GiB`;
  if (bytes >= 1024 ** 2) return `${(bytes / 1024 ** 2).toFixed(1)} MiB`;
  if (bytes >= 1024) return `${(bytes / 1024).toFixed(1)} KiB`;
  return `${bytes} B`;
}

export function monitoringError(error: unknown, resource: string) {
  const text = errorText(error);
  if (/HTTP 40[13]\b/.test(text)) return `当前凭据无权读取${resource}。`;
  if (/HTTP 404\b/.test(text)) return `此实例未提供${resource}。`;
  return text;
}
