// Wrangler enables Workers Caching; Cache-Control sets the response policy.
// There is no separate CDN Worker or manual Cache API storage.
export const publicCacheControl = "public, max-age=300";
export const noStoreCacheControl = "no-store";

export function matchesETag(ifNoneMatch: string | null, etag: string): boolean {
  return ifNoneMatch?.split(",").some(token => {
    const tag = token.trim().replace(/^W\//, "");
    return tag === "*" || tag === etag;
  }) ?? false;
}
