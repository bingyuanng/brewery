import { renderCatalog } from "../feeds/format";
import { feedContentType, feedFilename, feedKey, manifestKey } from "../r2/files";
import { matchesETag, noStoreCacheControl, publicCacheControl } from "./cache";

function headersFor(contentType: string): Headers {
  return new Headers({
    "Content-Type": contentType,
    "Cache-Control": publicCacheControl,
    "X-Content-Type-Options": "nosniff",
  });
}

function unavailable(status: number): Response {
  return new Response(null, { status, headers: { "Cache-Control": noStoreCacheControl } });
}

export async function serve(request: Request, bucket: R2Bucket, allowed: ReadonlySet<string>): Promise<Response> {
  const { method } = request;
  if (method !== "GET" && method !== "HEAD") {
    return new Response(null, { status: 405, headers: { Allow: "GET, HEAD", "Cache-Control": noStoreCacheControl } });
  }

  const url = new URL(request.url);
  const name = url.pathname.slice(1);
  if (name === "" || name === "feeds.opml" || name === "README.md") {
    const manifest = await bucket.get(manifestKey);
    if (!manifest) return unavailable(503);
    const filenames = await manifest.json<unknown>();
    if (!Array.isArray(filenames)) return unavailable(503);
    const format = name === "feeds.opml" ? "opml" : "markdown";
    const headers = headersFor(format === "opml" ? "text/x-opml; charset=utf-8" : "text/markdown; charset=utf-8");
    if (method === "HEAD") return new Response(null, { headers });

    const published = filenames.filter((file): file is string => feedFilename(file) && allowed.has(file));
    return new Response(renderCatalog(url.origin, published, format), { headers });
  }

  if (!allowed.has(name)) return unavailable(404);
  const key = feedKey(name);
  const data = method === "GET" ? await bucket.get(key) : null;
  const object = method === "HEAD" ? await bucket.head(key) : data;
  if (!object) return unavailable(404);

  const headers = headersFor(feedContentType);
  headers.set("ETag", object.httpEtag);
  const body = data?.body ?? null;
  if (matchesETag(request.headers.get("If-None-Match"), object.httpEtag)) {
    await body?.cancel();
    return new Response(null, { status: 304, headers });
  }

  return new Response(body, { headers });
}
