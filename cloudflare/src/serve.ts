import { catalog } from "./format";

export const cacheControl = "public, max-age=300";
export const feedContentType = "application/rss+xml; charset=utf-8";
export const manifestKey = "brewery/catalog.json";
export const feedKey = (filename: string) => "brewery/feeds/" + filename;
export const feedFilename = (name: unknown): name is string =>
  typeof name === "string" && /^[a-z0-9][a-z0-9_-]*\.xml$/.test(name);

function headersFor(contentType: string): Headers {
  return new Headers({
    "Content-Type": contentType,
    "Cache-Control": cacheControl,
    "X-Content-Type-Options": "nosniff",
  });
}

function unavailable(status: number): Response {
  return new Response(null, { status, headers: { "Cache-Control": "no-store" } });
}

export async function serve(request: Request, bucket: R2Bucket, allowed: ReadonlySet<string>): Promise<Response> {
  const { method } = request;
  if (method !== "GET" && method !== "HEAD") {
    return new Response(null, { status: 405, headers: { Allow: "GET, HEAD", "Cache-Control": "no-store" } });
  }

  const url = new URL(request.url);
  const name = url.pathname.slice(1);
  if (name === "" || name === "feeds.opml" || name === "README.md") {
    const manifest = await bucket.get(manifestKey);
    if (!manifest) return unavailable(503);
    const filenames = await manifest.json<unknown>();
    if (!Array.isArray(filenames)) return unavailable(503);
    const { opml, index } = catalog(url.origin, filenames.filter((file): file is string =>
      feedFilename(file) && allowed.has(file)));
    const isOPML = name === "feeds.opml";
    return new Response(method === "HEAD" ? null : isOPML ? opml : index, {
      headers: headersFor(isOPML ? "text/x-opml; charset=utf-8" : "text/markdown; charset=utf-8"),
    });
  }

  if (!allowed.has(name)) return unavailable(404);
  const key = feedKey(name);
  const data = method === "GET" ? await bucket.get(key) : null;
  const object = method === "HEAD" ? await bucket.head(key) : data;
  if (!object) return unavailable(404);

  const headers = headersFor(feedContentType);
  headers.set("ETag", object.httpEtag);
  const body = data?.body ?? null;
  const matches = request.headers.get("If-None-Match")?.split(",").some(token => {
    const tag = token.trim().replace(/^W\//, "");
    return tag === "*" || tag === object.httpEtag;
  });
  if (matches) {
    await body?.cancel();
    return new Response(null, { status: 304, headers });
  }

  return new Response(body, { headers });
}
