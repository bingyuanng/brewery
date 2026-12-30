"""Build Brewery's RSS files from public source pages."""

import argparse
import json
import re
from dataclasses import dataclass, replace
from datetime import date, datetime, time, timezone
from email.utils import format_datetime
from html import escape
from html.parser import HTMLParser
from pathlib import Path
from textwrap import shorten
from urllib.parse import urljoin, urlsplit
from urllib.request import Request, urlopen
from xml.etree import ElementTree as ET

DEFAULT_CONFIG = Path(__file__).resolve().parents[1] / "feeds.json"
DESCRIPTION_LIMIT = 280


@dataclass(frozen=True)
class Source:
    filename: str
    url: str
    title: str
    description: str
    parser: str


@dataclass(frozen=True)
class Post:
    title: str
    url: str
    published: date
    description: str = ""


class ThinkingMachinesParser(HTMLParser):
    def __init__(self, listing_url: str):
        super().__init__()
        self.listing_url = listing_url
        listing = urlsplit(listing_url)
        self.origin = listing.scheme, listing.netloc
        self.post_prefix = listing.path.rstrip("/") + "/"
        self.posts: dict[str, Post] = {}
        self.url = ""
        self.title_parts: list[str] = []
        self.date_text = ""
        self.in_title = False

    def handle_starttag(self, tag, attrs):
        attrs = dict(attrs)
        classes = (attrs.get("class") or "").split()
        if tag == "a" and "post-item-link" in classes:
            link = urlsplit(urljoin(self.listing_url, attrs.get("href") or ""))
            if (
                (link.scheme, link.netloc) == self.origin
                and link.path.startswith(self.post_prefix)
                and link.path != self.post_prefix
            ):
                self.url = link._replace(query="", fragment="").geturl()
                self.title_parts = []
                self.date_text = ""
                self.in_title = False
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
            published = date.fromisoformat(self.date_text)
            self.posts.setdefault(self.url, Post(title, self.url, published))
            self.url = ""
            self.in_title = False


def parse_blog(html: str, listing_url: str) -> list[Post]:
    parser = ThinkingMachinesParser(listing_url)
    parser.feed(html)
    parser.close()
    if not parser.posts:
        raise ValueError(f"No posts found at {listing_url}; the page markup may have changed")
    return sorted(parser.posts.values(), key=lambda post: post.published, reverse=True)


PARSERS = {"thinking-machines": parse_blog}


def load_sources(path: Path) -> list[Source]:
    data = json.loads(path.read_text(encoding="utf-8"))
    if not isinstance(data, list) or not data:
        raise ValueError("Feed config must be a non-empty list of sources")

    sources = []
    filenames = set()
    for index, entry in enumerate(data, start=1):
        fields = ("filename", "url", "title", "description", "parser")
        if not isinstance(entry, dict) or set(entry) != set(fields) or not all(
            isinstance(entry[field], str) and entry[field].strip() for field in fields
        ):
            raise ValueError(f"Source {index} must provide: {', '.join(fields)}")

        source = Source(**entry)
        if not re.fullmatch(r"[a-z0-9][a-z0-9_-]*\.xml", source.filename):
            raise ValueError(f"Invalid feed filename: {source.filename}")
        if source.filename in filenames:
            raise ValueError(f"Duplicate feed filename: {source.filename}")
        url = urlsplit(source.url)
        if url.scheme not in {"http", "https"} or not url.hostname or url.username is not None:
            raise ValueError(f"Source {index} must use an HTTP(S) URL without credentials")
        if source.parser not in PARSERS:
            raise ValueError(f"Unknown parser for {source.filename}: {source.parser}")
        filenames.add(source.filename)
        sources.append(source)
    return sources


class DescriptionParser(HTMLParser):
    def __init__(self):
        super().__init__()
        self.in_head = True
        self.descriptions: dict[str, str] = {}

    def handle_starttag(self, tag, attrs):
        if tag == "body":
            self.in_head = False
        if tag != "meta" or not self.in_head:
            return
        attrs = dict(attrs)
        kind = (attrs.get("name") or attrs.get("property") or "").lower()
        text = " ".join((attrs.get("content") or "").split())
        if kind in {"description", "og:description"} and text:
            self.descriptions.setdefault(kind, text)

    def handle_endtag(self, tag):
        if tag == "head":
            self.in_head = False


def parse_description(html: str) -> str:
    parser = DescriptionParser()
    parser.feed(html)
    parser.close()
    text = parser.descriptions.get("description") or parser.descriptions.get("og:description", "")
    return shorten(text, width=DESCRIPTION_LIMIT, placeholder="…")


def fetch_html(url: str) -> str:
    request = Request(url, headers={"User-Agent": "Brewery RSS feed generator", "Accept": "text/html"})
    with urlopen(request, timeout=30) as response:
        return response.read().decode(response.headers.get_content_charset() or "utf-8")


def render_feed(source: Source, posts: list[Post]) -> ET.ElementTree:
    rss = ET.Element("rss", version="2.0")
    channel = ET.SubElement(rss, "channel")
    ET.SubElement(channel, "title").text = source.title
    ET.SubElement(channel, "link").text = source.url
    ET.SubElement(channel, "description").text = source.description
    for post in posts:
        item = ET.SubElement(channel, "item")
        ET.SubElement(item, "title").text = post.title
        ET.SubElement(item, "link").text = post.url
        ET.SubElement(item, "guid", isPermaLink="true").text = post.url
        if post.description:
            # RSS descriptions may be rendered as HTML; treat source metadata as text.
            ET.SubElement(item, "description").text = escape(post.description, quote=False)
        published = datetime.combine(post.published, time.min, timezone.utc)
        ET.SubElement(item, "pubDate").text = format_datetime(published, usegmt=True)
    ET.indent(rss)
    return ET.ElementTree(rss)


def generate_feeds(sources: list[Source], output_dir: Path) -> None:
    output_dir.mkdir(parents=True, exist_ok=True)
    for source in sources:
        parse = PARSERS[source.parser]
        posts = [
            replace(post, description=parse_description(fetch_html(post.url)))
            for post in parse(fetch_html(source.url), source.url)
        ]
        path = output_dir / source.filename
        render_feed(source, posts).write(path, encoding="utf-8", xml_declaration=True)
        print(f"Wrote {path} ({len(posts)} posts)")


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--config", type=Path, default=DEFAULT_CONFIG)
    parser.add_argument("--output-dir", type=Path, required=True)
    args = parser.parse_args()
    generate_feeds(load_sources(args.config), args.output_dir)


if __name__ == "__main__":
    main()
