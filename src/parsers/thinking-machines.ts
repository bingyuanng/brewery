import { decodeHTML, decodeHTMLAttribute } from "entities";
import { calendarDate, htmlFields } from "../feeds/normalize";
import type { Post } from "../feeds/types";

const attr = (element: Element, name: string) => decodeHTMLAttribute(element.getAttribute(name) ?? "");

async function scan(rewriter: HTMLRewriter, body: ReadableStream<Uint8Array>) {
  const response = rewriter.transform(new Response(body, { headers: { "Content-Type": "text/html; charset=utf-8" } }));
  // Reading the transformed stream runs the handlers. Discard each chunk.
  await response.body!.pipeTo(new WritableStream());
}

const reference = /^(?:([a-z][a-z0-9+.-]*):)?(?:\/\/([^/?#]+))?([^?#]*)(?:\?[^#]*)?(?:#([^]*))?$/i;
const badEscape = /%(?![0-9a-f]{2})/i;
const encoder = new TextEncoder();

function escapedPath(path: string): string {
  // Preserve valid percent-escaped paths. If the raw path needs escaping,
  // re-encode its decoded bytes just as Go's URL.EscapedPath does.
  if (!/[^\w.~/$&+,;=:@!()*'\[\]%-]/.test(path)) return path;
  return path.replace(/%[0-9a-f]{2}|./gisu, token => {
    const bytes = token.startsWith("%") ? [parseInt(token.slice(1), 16)] : encoder.encode(token);
    return Array.from(bytes, byte => {
      const char = String.fromCharCode(byte);
      return /[\w.~/$&+,;=:@-]/.test(char) ? char : "%" + byte.toString(16).toUpperCase().padStart(2, "0");
    }).join("");
  });
}

function postLink(origin: string, listingPath: string, prefix: string, href: string): string | undefined {
  // Resolve literal dot segments only. WHATWG URL also collapses %2e and
  // %2e%2e, which would change already-published RSS identifiers.
  if (/[\x00-\x1f\x7f]/.test(href.split("#", 1)[0])) return;
  const match = reference.exec(href);
  if (!match) return;
  const [, scheme, host, rawPath, fragment = ""] = match;
  if (badEscape.test(rawPath) || badEscape.test(fragment) || (scheme && !host)) return;
  if (host) {
    const authority = (scheme?.toLowerCase() ?? origin.split(":", 1)[0]) + "://" + host;
    if (authority !== origin) return;
  } else if (!rawPath.startsWith("/") && rawPath.split("/", 1)[0].includes(":")) {
    return;
  }
  const ref = escapedPath(rawPath);
  const full = host || ref.startsWith("/") ? ref : ref ? listingPath.slice(0, listingPath.lastIndexOf("/") + 1) + ref : listingPath;
  if (!full.startsWith("/")) return;
  // Match net/url's handling of empty segments, including when `..`
  // discards everything back to the root. Interior repeated slashes stay.
  let path = "/";
  let first = true;
  for (const part of full.split("/")) {
    if (part === ".") {
      first = false;
    } else if (part === "..") {
      const slash = path.lastIndexOf("/");
      first = slash === 0;
      path = first ? "/" : path.slice(0, slash);
    } else {
      path += (first ? "" : "/") + part;
      first = false;
    }
  }
  if (full.endsWith("/.") || full.endsWith("/..")) path += "/";
  if (path.startsWith("//")) path = path.slice(1);
  if (path.startsWith(prefix) && path !== prefix) return origin + path;
}

export async function thinkingPosts(body: ReadableStream<Uint8Array>, address: string): Promise<Post[]> {
  const [, scheme, host, rawPath] = reference.exec(address)!;
  const origin = scheme.toLowerCase() + "://" + host;
  const listingPath = escapedPath(rawPath);
  const prefix = listingPath.replace(/\/+$/, "") + "/";
  const posts: Post[] = [];
  const seen = new Set<string>();
  let card: { url: string; date: string; title: string } | undefined;
  let textNode = "";

  await scan(new HTMLRewriter()
    .on("a.post-item-link", {
      element(element) {
        const url = postLink(origin, listingPath, prefix, attr(element, "href"));
        card = url ? { url, date: "", title: "" } : undefined;
        element.onEndTag(() => {
          if (!card) return;
          const { url, date, title } = card;
          card = undefined;
          const name = htmlFields(title);
          if (!name) throw new Error("missing post title for " + url);
          const parts = /^(\d{4})-(\d{2})-(\d{2})$|^(\d{4})(\d{2})(\d{2})$/.exec(date);
          let published: Date;
          try {
            if (!parts || !(Number(parts[1] ?? parts[4]))) throw new Error("invalid year");
            published = calendarDate(Number(parts[1] ?? parts[4]), Number(parts[2] ?? parts[5]), Number(parts[3] ?? parts[6]));
          } catch {
            throw new Error("invalid post date " + JSON.stringify(date) + " for " + url);
          }
          if (!seen.has(url)) {
            posts.push({ url, title: name, published });
            seen.add(url);
          }
        });
      },
    })
    .on("a.post-item-link h2.post-title", {
      element() {
        textNode = "";
      },
      text(chunk) {
        if (!card) return;
        textNode += chunk.text;
        if (chunk.lastInTextNode) {
          card.title += decodeHTML(textNode);
          textNode = "";
        }
      },
    })
    .on("a.post-item-link time", { element(el) { if (card) card.date = attr(el, "datetime"); } }), body);

  if (!posts.length) throw new Error("no posts found at " + address);
  return posts;
}

export async function articleDescription(body: ReadableStream<Uint8Array>): Promise<string> {
  let normal = "", og = "", pastHead = false;
  await scan(new HTMLRewriter()
    .on("head", { element(el) { el.onEndTag(() => { pastHead = true; }); } })
    .on("body", { element() { pastHead = true; } })
    .on("meta", {
      element(el) {
        if (pastHead) return;
        switch ((attr(el, "name") || attr(el, "property")).toLowerCase()) {
          case "description": normal ||= htmlFields(attr(el, "content")); break;
          case "og:description": og ||= htmlFields(attr(el, "content")); break;
        }
      },
    }), body);
  return normal || og;
}
