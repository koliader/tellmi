export const gatewayOrigin = (): string =>
  process.env.GATEWAY_ORIGIN ?? "http://localhost:8080";

export const serverApiUrl = (path: string): string =>
  `${gatewayOrigin()}${path.startsWith("/") ? path : `/${path}`}`;
