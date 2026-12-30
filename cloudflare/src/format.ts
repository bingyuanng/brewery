export type Post = {
  title: string;
  url: string;
  published: Date;
  submillisecond?: number;
  description?: string;
};

export type Feed = {
  filename: string;
  url: string;
  title: string;
  description: string;
};

// Unicode IsSpace, as used by Go strings.Fields (does not include a BOM).
const spaces = /^[\p{White_Space}]+|[\p{White_Space}]+$/gu;
export const trim = (s: string) => s.replace(spaces, "");
export const htmlFields = (s: string) =>
  trim(s.replace(/[\p{White_Space}\x1c-\x1f]+/gu, " "));

function preview(description: string): string {
  const normalized = trim(description).replace(/\p{White_Space}+/gu, " ");
  if ([...normalized].length <= 280) return normalized;
  let width = 0;
  const words: string[] = [];
  for (const word of normalized.split(" ")) {
    const extra = [...word].length + (words.length ? 1 : 0);
    if (width + extra > 279) break;
    words.push(word);
    width += extra;
  }
  return words.join(" ") + "…";
}

const escapes: Record<string, string> = {
  "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&#34;", "'": "&#39;",
  "\t": "&#x9;", "\n": "&#xA;", "\r": "&#xD;",
};

function xml(s: string): string {
  return s.replace(/[&<>"'\t\n\r]|[^\x09\x0a\x0d\x20-\ud7ff\ue000-\ufffd\u{10000}-\u{10ffff}]/gu,
    char => escapes[char] ?? "\ufffd");
}

const header = '<?xml version="1.0" encoding="UTF-8"?>\n';
const day = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];
const month = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

export function calendarDate(year: number, month: number, day: number, hour = 0, minute = 0, second = 0) {
  const date = new Date(0);
  date.setUTCFullYear(year, month - 1, day);
  date.setUTCHours(hour, minute, second);
  if (date.getUTCFullYear() !== year || date.getUTCMonth() !== month - 1 || date.getUTCDate() !== day ||
      date.getUTCHours() !== hour || date.getUTCMinutes() !== minute || date.getUTCSeconds() !== second) {
    throw new Error("invalid calendar date");
  }
  return date;
}

function pubDate(date: Date): string {
  const pad = (n: number, width = 2) => String(n).padStart(width, "0");
  return date.getUTCFullYear() >= 1000 && date.getUTCFullYear() < 10000
    ? date.toUTCString()
    : day[date.getUTCDay()] + ", " + pad(date.getUTCDate()) + " " + month[date.getUTCMonth()] + " " +
      pad(date.getUTCFullYear(), 4) + " " +
      [date.getUTCHours(), date.getUTCMinutes(), date.getUTCSeconds()].map(n => pad(n)).join(":") + " GMT";
}

export function rss(feed: Feed, posts: Post[]): string {
  const lines = [
    '<rss version="2.0">', "  <channel>",
    "    <title>" + xml(feed.title) + "</title>",
    "    <link>" + xml(feed.url) + "</link>",
    "    <description>" + xml(feed.description) + "</description>",
  ];
  for (const post of posts) {
    const url = xml(post.url);
    const description = preview(post.description ?? "");
    lines.push(
      "    <item>",
      "      <title>" + xml(post.title) + "</title>",
      "      <link>" + url + "</link>",
      '      <guid isPermaLink="true">' + url + "</guid>",
    );
    if (description) {
      // In RSS, the decoded character data is itself an HTML description.
      lines.push("      <description>" + xml(description.replace(/[&<>]/g, char => escapes[char])) + "</description>");
    }
    lines.push("      <pubDate>" + pubDate(post.published) + "</pubDate>", "    </item>");
  }
  lines.push("  </channel>", "</rss>");
  return header + lines.join("\n");
}

export function catalog(base: string, filenames: string[]) {
  const index = ["# Published RSS feeds", "", "[Download OPML to import all feeds](" + base + "/feeds.opml)", ""];
  const opml = ['<opml version="2.0">', "  <head><title>Brewery RSS feeds</title></head>", "  <body>"];
  for (const filename of [...filenames].sort()) {
    const url = base + "/" + filename;
    index.push("- [" + filename + "](" + url + ")");
    opml.push('    <outline type="rss" text="' + xml(filename.slice(0, -4)) + '" xmlUrl="' + xml(url) + '" />');
  }
  opml.push("  </body>", "</opml>");
  return { index: index.join("\n") + "\n", opml: header + opml.join("\n") + "\n" };
}
