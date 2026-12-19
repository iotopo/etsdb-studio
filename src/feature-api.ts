export type Connection = [baseURL: string, username: string, password: string, token: string];

export function errorText(error: unknown) {
  return error instanceof Error ? error.message : String(error);
}

export function monitoringError(error: unknown, resource: string) {
  const text = errorText(error);
  if (/HTTP 40[13]\b/.test(text)) return `当前凭据无权读取${resource}。`;
  if (/HTTP 404\b/.test(text)) return `此实例未提供${resource}。`;
  return text;
}
