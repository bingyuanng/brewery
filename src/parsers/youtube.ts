import { SaxesParser, type SaxesTagNS } from "saxes";
import { calendarDate, trim } from "../feeds/normalize";
import type { Post } from "../feeds/types";

const atom = "http://www.w3.org/2005/Atom";
const youtube = "http://www.youtube.com/xml/schemas/2015";
const media = "http://search.yahoo.com/mrss/";

export function youtubeAddress(address: URL): string {
  const id = /^\/channel\/UC([A-Za-z0-9_-]{22})\/?$/.exec(decodeURIComponent(address.pathname));
  if (id && ["youtube.com", "www.youtube.com", "m.youtube.com"].includes(address.host)) {
    return "https://www.youtube.com/feeds/videos.xml?playlist_id=UULF" + id[1];
  }
  throw new Error("YouTube source must use a youtube.com/channel/UC… URL");
}

function atomDate(value: string) {
  const parts = /^(\d{4})-(\d\d)-(\d\d)T(\d\d):(\d\d):(\d\d)(?:[.,](\d+))?(Z|([+-])(\d\d):(\d\d))$/.exec(value);
  if (!parts) throw new Error("invalid Atom publication date");
  const date = calendarDate(...parts.slice(1, 7).map(Number) as [number, number, number, number, number, number]);
  const offsetHours = Number(parts[10] ?? 0);
  const offsetMinutes = Number(parts[11] ?? 0);
  if (offsetHours > 24 || offsetMinutes > 60) throw new Error("invalid Atom time zone");
  const offset = (offsetHours * 60 + offsetMinutes) * (parts[9] === "-" ? -1 : 1);
  const nanos = (parts[7] ?? "").slice(0, 9).padEnd(9, "0");
  date.setTime(date.getTime() - offset * 60_000 + Number(nanos.slice(0, 3)));
  if (date.toISOString() === "0001-01-01T00:00:00.000Z" && Number(nanos) === 0) {
    throw new Error("zero Atom publication date");
  }
  return { published: date, submillisecond: Number(nanos.slice(3)) };
}

export async function youtubePosts(body: ReadableStream<Uint8Array>): Promise<Post[]> {
  const parser = new SaxesParser({ xmlns: true });
  const stack: SaxesTagNS[] = [];
  const posts: Post[] = [];
  let entry: { id: string; title: string; published: string; description: string } | undefined;
  let field: { depth: number; key: keyof NonNullable<typeof entry>; value: string } | undefined;
  const is = (tag: SaxesTagNS, uri: string, local: string) => tag.uri === uri && tag.local === local;

  parser.on("doctype", () => { throw new Error("unexpected Atom document type"); });
  parser.on("opentag", tag => {
    stack.push(tag);
    const depth = stack.length;
    if (depth === 1 && !is(tag, atom, "feed")) throw new Error("expected an Atom feed");
    if (depth === 2 && is(tag, atom, "entry")) entry = { id: "", title: "", published: "", description: "" };
    if (!entry) return;
    const key = depth === 3
      ? is(tag, youtube, "videoId") ? "id"
        : is(tag, atom, "title") ? "title"
        : is(tag, atom, "published") ? "published" : undefined
      : depth === 4 && is(stack[2], media, "group") && is(tag, media, "description") ? "description" : undefined;
    if (key) field = { depth, key, value: "" };
  });
  const append = (value: string) => {
    if (field && field.depth === stack.length) field.value += value;
  };
  parser.on("text", append);
  parser.on("cdata", append);
  parser.on("closetag", () => {
    if (entry && field?.depth === stack.length) {
      entry[field.key] = field.value;
      field = undefined;
    }
    if (entry && stack.length === 2) {
      const title = trim(entry.title);
      if (!/^[A-Za-z0-9_-]{11}$/.test(entry.id) || !title) {
        throw new Error("invalid YouTube feed entry " + (posts.length + 1));
      }
      posts.push({ ...atomDate(entry.published), title, url: "https://www.youtube.com/watch?v=" + entry.id, description: entry.description });
      entry = undefined;
    }
    stack.pop();
  });

  await body.pipeThrough(new TextDecoderStream("utf-8", { fatal: true })).pipeTo(new WritableStream({
    write(chunk) { parser.write(chunk); },
    close() { parser.close(); },
  }));
  return posts;
}
