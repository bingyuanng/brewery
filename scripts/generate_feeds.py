"""Generate Brewery's RSS files, OPML, and index without third-party packages."""

import argparse
from concurrent.futures import ThreadPoolExecutor
from dataclasses import dataclass
from datetime import datetime, timedelta, timezone
from email.utils import format_datetime
from html import escape
from html.parser import HTMLParser
import json
from pathlib import Path
import re
import sys
from urllib.parse import quote_from_bytes, unquote, unquote_to_bytes, urlsplit, urlunsplit
from urllib.request import Request, urlopen
from xml.etree import ElementTree as ET

DEFAULT_CONFIG = Path(__file__).resolve().parents[1] / "feeds.json"
MAX_BYTES = 8 * 1024 * 1024
ARTICLE_CONCURRENCY = 3
FILENAME = re.compile(r"[a-z0-9][a-z0-9_-]*\.xml")
SPACE = "\t\n\v\f\r \x85\xa0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000"
XML_HEADER = '<?xml version="1.0" encoding="UTF-8"?>\n'
ATOM = "{http://www.w3.org/2005/Atom}"
YOUTUBE = "{http://www.youtube.com/xml/schemas/2015}"
MEDIA = "{http://search.yahoo.com/mrss/}"


@dataclass(frozen=True)
class Source:
    filename: str
    url: str
    title: str
    description: str
    parser: str

    def address(self):
        return youtube_address(self.url) if self.parser == "youtube" else self.url


@dataclass
class Post:
    title: str
    url: str
    published: datetime
    description: str = ""
    nanoseconds: int = 0


def youtube_address(url):
    address = urlsplit(url)
    match = re.fullmatch(r"/channel/UC([A-Za-z0-9_-]{22})/?", unquote(address.path, errors="strict"))
    if (not match or address.hostname not in {"youtube.com", "www.youtube.com", "m.youtube.com"}
            or address.port not in (None, 443 if address.scheme == "https" else 80)):
        raise ValueError("YouTube source must use a youtube.com/channel/UC… URL")
    return "https://www.youtube.com/feeds/videos.xml?playlist_id=UULF" + match[1]


def load_sources(path):
    entries = json.loads(path.read_text(encoding="utf-8"))
    if not isinstance(entries, list) or not entries:
        raise ValueError("Feed config must be a non-empty list of sources")
    sources = []
    seen = set()
    fields = Source.__dataclass_fields__
    for index, entry in enumerate(entries, 1):
        if not isinstance(entry, dict) or entry.keys() != fields.keys() or not all(
            isinstance(value, str) and value.strip(SPACE) for value in entry.values()
        ):
            raise ValueError(f"Source {index} must provide: {', '.join(fields)}")
        source = Source(**entry)
        if not FILENAME.fullmatch(source.filename) or source.filename in seen:
            raise ValueError(f"Invalid or duplicate feed filename: {source.filename}")
        url = urlsplit(source.url)
        if (not re.match(r"https?://[^/?#\s]+", source.url, re.IGNORECASE)
                or not url.hostname or url.username is not None
                or re.search(r"[\s\x00-\x1f\x7f\\]", url.netloc)
                or (url.port is not None and url.port == 0)):
            raise ValueError(f"Source {index} must use an HTTP(S) URL without credentials")
        if source.parser not in {"thinking-machines", "youtube"}:
            raise ValueError(f"Unknown parser for {source.filename}: {source.parser}")
        source.address()  # Validate every parser-specific URL before making requests.
        sources.append(source)
        seen.add(source.filename)
    return sources


def fetch_upstream(url, accept):
    request = Request(url, headers={"User-Agent": "Brewery RSS feed generator", "Accept": accept})
    with urlopen(request, timeout=30) as response:
        if not 200 <= response.status < 300:
            raise ValueError(f"{url}: HTTP {response.status}")
        body = response.read(MAX_BYTES + 1)
        if len(body) > MAX_BYTES:
            raise ValueError(f"{url}: response exceeds 8 MiB")
        charset = response.headers.get_content_charset() or "utf-8"
        if charset in {"ascii", "us-ascii", "latin1", "latin-1", "iso-8859-1"}:
            charset = "windows-1252"  # Web charset labels for Western European HTML.
        if charset == "utf-8":
            charset = "utf-8-sig"
        return body.decode(charset)


REFERENCE = re.compile(r"(?:([a-z][a-z0-9+.-]*):)?(?://([^/?#]+))?([^?#]*)(?:\?[^#]*)?(?:#([\s\S]*))?", re.I | re.ASCII)
BAD_ESCAPE = re.compile(r"%(?![0-9a-f]{2})", re.I)


def escaped_path(path):
    # Keep existing escapes (including escaped dots) if the raw path is usable.
    if re.search(r"[^a-zA-Z0-9_.~/$&+,;=:@!()*'\[\]%-]", path):
        return quote_from_bytes(unquote_to_bytes(path), safe="/$&+,;=:@")
    return path


def post_link(origin, listing_path, href):
    match = REFERENCE.fullmatch(href)
    if not match or re.search(r"[\x00-\x1f\x7f]", href.partition("#")[0]):
        return None
    scheme, host, raw_path, fragment = match.groups()
    if BAD_ESCAPE.search(raw_path) or BAD_ESCAPE.search(fragment or "") or (scheme and not host):
        return None
    if host:
        authority = (scheme.lower() if scheme else origin.partition(":")[0]) + "://" + host
        if authority != origin:
            return None
    elif not raw_path.startswith("/") and ":" in raw_path.partition("/")[0]:
        return None

    ref = escaped_path(raw_path)
    full = ref if host or ref.startswith("/") else (
        listing_path[:listing_path.rfind("/") + 1] + ref if ref else listing_path
    )
    if not full.startswith("/"):
        return None
    # Match Go's original resolution: remove literal dot segments and keep
    # interior repeated slashes. urljoin also collapses some empty segments.
    path, first = "/", True
    for part in full.split("/"):
        if part == ".":
            first = False
        elif part == "..":
            slash = path.rfind("/")
            first = slash == 0
            path = "/" if first else path[:slash]
        else:
            path += ("" if first else "/") + part
            first = False
    if full.endswith(("/.", "/..")):
        path += "/"
    path = path[1:] if path.startswith("//") else path
    prefix = listing_path.rstrip("/") + "/"
    return origin + path if path.startswith(prefix) and path != prefix else None


def article_address(url):
    # Match the Worker's HTTP client on the wire, without changing RSS GUIDs.
    address = urlsplit(url)
    segments = address.path[1:].split("/")
    path = []
    for i, segment in enumerate(segments):
        dots = re.sub(r"%2e", ".", segment, flags=re.I)
        if dots not in {".", ".."}:
            path.append(segment)
            continue
        if dots == ".." and path:
            path.pop()
        if i == len(segments) - 1:
            path.append("")
    return urlunsplit(address._replace(path="/" + "/".join(path)))


class ThinkingMachinesParser(HTMLParser):
    def __init__(self, url):
        super().__init__()
        address = urlsplit(url)
        self.origin = f"{address.scheme}://{address.netloc}"
        self.listing_path = escaped_path(address.path)
        self.posts = {}
        self.url = None
        self.in_title = False

    def handle_starttag(self, tag, attrs):
        attrs = dict(attrs)  # HTMLParser decodes character references once.
        classes = (attrs.get("class") or "").split()
        if tag == "a" and "post-item-link" in classes:
            self.url = post_link(self.origin, self.listing_path, attrs.get("href") or "")
            self.title_parts, self.date_text, self.in_title = [], "", False
        elif self.url and tag == "h2" and "post-title" in classes:
            self.in_title = True
        elif self.url and tag == "time":
            self.date_text = attrs.get("datetime") or ""

    def handle_data(self, data):
        if self.in_title:
            self.title_parts.append(data)

    def handle_endtag(self, tag):
        if tag == "h2":
            self.in_title = False
        elif tag == "a" and self.url:
            title = " ".join("".join(self.title_parts).split())
            if not title:
                raise ValueError(f"Missing post title for {self.url}")
            try:
                parts = re.fullmatch(r"([0-9]{4})(-?)([0-9]{2})\2([0-9]{2})", self.date_text)
                if not parts:
                    raise ValueError("expected YYYY-MM-DD or YYYYMMDD")
                published = datetime(int(parts[1]), int(parts[3]), int(parts[4]), tzinfo=timezone.utc)
            except ValueError as error:
                raise ValueError(f"Invalid post date {self.date_text!r} for {self.url}") from error
            self.posts.setdefault(self.url, Post(title, self.url, published))
            self.url, self.in_title = None, False


class DescriptionParser(HTMLParser):
    def __init__(self):
        super().__init__()
        self.in_head = True
        self.descriptions = {}

    def handle_starttag(self, tag, attrs):
        if tag == "body":
            self.in_head = False
        if tag == "meta" and self.in_head:
            attrs = dict(attrs)
            kind = (attrs.get("name") or attrs.get("property") or "").lower()
            text = " ".join((attrs.get("content") or "").split())
            if kind in {"description", "og:description"} and text:
                self.descriptions.setdefault(kind, text)

    def handle_endtag(self, tag):
        if tag == "head":
            self.in_head = False


def article_description(body):
    parser = DescriptionParser()
    parser.feed(body)
    parser.close()
    return parser.descriptions.get("description") or parser.descriptions.get("og:description", "")


def thinking_posts(body, address):
    parser = ThinkingMachinesParser(address)
    parser.feed(body)
    parser.close()
    if not parser.posts:
        raise ValueError(f"No posts found at {address}; the page markup may have changed")
    return list(parser.posts.values())


class AtomTreeBuilder(ET.TreeBuilder):
    def doctype(self, name, pubid, system):
        raise ValueError("Unexpected Atom document type")


def atom_date(value):
    match = re.fullmatch(
        r"([0-9]{4})-([0-9]{2})-([0-9]{2})T([0-9]{2}):([0-9]{2}):([0-9]{2})"
        r"(?:[.,]([0-9]+))?(Z|([+-])([0-9]{2}):([0-9]{2}))", value,
    )
    if not match:
        raise ValueError("Invalid Atom publication date")
    hours, minutes = int(match[10] or 0), int(match[11] or 0)
    if hours > 24 or minutes > 60:
        raise ValueError("Invalid Atom time zone")
    offset = timedelta(hours=hours, minutes=minutes) * (-1 if match[9] == "-" else 1)
    nanos = int((match[7] or "")[:9].ljust(9, "0"))
    date = datetime(*map(int, match.groups()[:6]), tzinfo=timezone.utc) - offset
    if date == datetime(1, 1, 1, tzinfo=timezone.utc) and not nanos:
        raise ValueError("Zero Atom publication date")
    return date, nanos


def atom_text(entry, path):
    matches = entry.findall(path)
    if not matches:
        return ""
    node = matches[-1]
    # The Worker uses only direct text and CDATA, not text in child elements.
    return (node.text or "") + "".join(child.tail or "" for child in node)


def youtube_posts(body):
    root = ET.fromstring(body, parser=ET.XMLParser(target=AtomTreeBuilder()))
    if root.tag != ATOM + "feed":
        raise ValueError("Expected an Atom feed")
    posts = []
    for index, entry in enumerate(root.findall(ATOM + "entry"), 1):
        video_id = atom_text(entry, YOUTUBE + "videoId")
        title = atom_text(entry, ATOM + "title").strip(SPACE)
        if not re.fullmatch(r"[A-Za-z0-9_-]{11}", video_id) or not title:
            raise ValueError(f"Invalid YouTube feed entry {index}")
        published, nanos = atom_date(atom_text(entry, ATOM + "published"))
        description = atom_text(entry, MEDIA + "group/" + MEDIA + "description")
        posts.append(Post(title, "https://www.youtube.com/watch?v=" + video_id, published, description, nanos))
    return posts


XML_ESCAPES = {"&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&#34;", "'": "&#39;",
               "\t": "&#x9;", "\n": "&#xA;", "\r": "&#xD;"}
XML_SPECIAL = re.compile(r"[&<>\"'\t\n\r]|[^\t\n\r\x20-\ud7ff\ue000-\ufffd\U00010000-\U0010ffff]")


def xml(value):
    return XML_SPECIAL.sub(lambda match: XML_ESCAPES.get(match[0], "\ufffd"), value)


def preview(text):
    text = re.sub(f"[{SPACE}]+", " ", text.strip(SPACE))
    if len(text) <= 280:
        return text
    words = []
    width = 0
    for word in text.split(" "):
        width += len(word) + bool(words)
        if width > 279:
            break
        words.append(word)
    return " ".join(words) + "…"


def rss(source, posts):
    lines = ['<rss version="2.0">', '  <channel>', f'    <title>{xml(source.title)}</title>',
             f'    <link>{xml(source.url)}</link>', f'    <description>{xml(source.description)}</description>']
    for post in posts:
        url = xml(post.url)
        lines.extend(['    <item>', f'      <title>{xml(post.title)}</title>', f'      <link>{url}</link>',
                      f'      <guid isPermaLink="true">{url}</guid>'])
        description = preview(post.description)
        if description:
            # RSS descriptions contain HTML; escape the text before XML encoding it.
            lines.append(f'      <description>{xml(escape(description, quote=False))}</description>')
        lines.extend([f'      <pubDate>{format_datetime(post.published, usegmt=True)}</pubDate>', '    </item>'])
    return XML_HEADER + "\n".join(lines + ['  </channel>', '</rss>'])


def catalogs(repository, filenames):
    base = f"https://raw.githubusercontent.com/{repository}/feeds"
    filenames = sorted(filenames)
    outlines = [f'    <outline type="rss" text="{xml(name[:-4])}" xmlUrl="{xml(base + "/" + name)}" />'
                for name in filenames]
    opml = XML_HEADER + "\n".join(['<opml version="2.0">', '  <head><title>Brewery RSS feeds</title></head>',
                                    '  <body>', *outlines, '  </body>', '</opml>', ''])
    index = "\n".join(['# Published RSS feeds', '', f'[Download OPML to import all feeds]({base}/feeds.opml)', '',
                       *(f'- [{name}]({base}/{name})' for name in filenames), ''])
    return {'feeds.opml': opml, 'README.md': index}


def generate_feeds(sources, output_dir, repository, fetch=fetch_upstream):
    def fetch_description(post):
        return article_description(fetch(article_address(post.url), "text/html"))

    outputs = {}
    # Listings are processed one at a time; this pool is the global article cap.
    with ThreadPoolExecutor(max_workers=ARTICLE_CONCURRENCY) as pool:
        for source in sources:
            try:
                address = source.address()
                if source.parser == "youtube":
                    posts = youtube_posts(fetch(address, "application/atom+xml"))
                else:
                    posts = thinking_posts(fetch(address, "text/html"), address)
                posts.sort(key=lambda post: (post.published, post.nanoseconds), reverse=True)
                if source.parser == "thinking-machines":
                    for post, description in zip(posts, pool.map(fetch_description, posts)):
                        post.description = description
                outputs[source.filename] = rss(source, posts)
            except Exception as error:
                raise ValueError(f"Failed to generate {source.filename}: {error}") from error

    # Do not touch even local output files until every upstream has succeeded.
    outputs.update(catalogs(repository, outputs))
    output_dir.mkdir(parents=True, exist_ok=True)
    for name, content in outputs.items():
        (output_dir / name).write_bytes(content.encode("utf-8"))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--config", type=Path, default=DEFAULT_CONFIG)
    parser.add_argument("--output-dir", type=Path, required=True)
    parser.add_argument("--repository", default="bingyuanng/brewery", metavar="OWNER/REPO")
    args = parser.parse_args()
    if not re.fullmatch(r"[A-Za-z0-9-]+/[A-Za-z0-9_.-]+", args.repository):
        parser.error("--repository must be OWNER/REPO")
    try:
        generate_feeds(load_sources(args.config), args.output_dir, args.repository)
    except (ValueError, OSError) as error:
        print(error, file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
