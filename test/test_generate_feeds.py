import io
import json
from email.message import Message
from pathlib import Path
from tempfile import TemporaryDirectory
from threading import Barrier, Lock
import unittest
from unittest.mock import patch
from urllib.error import HTTPError
from xml.etree import ElementTree as ET

from scripts import generate_feeds as brewery

FIXTURES = Path(__file__).with_name("fixtures")
BLOG_URL = "https://thinkingmachines.ai/blog/"
ATOM_URL = "https://www.youtube.com/feeds/videos.xml?playlist_id=UULFsXVk37bltHxD1rDPwtNM8Q"
REPO = "example/brewery"
YOUTUBE = {
    "filename": "youtube.xml",
    "url": "https://www.youtube.com/channel/UCsXVk37bltHxD1rDPwtNM8Q/?ref=source&second=yes",
    "title": "Fixture 'channel' & \"notes\"",
    "description": "YouTube uploads",
    "parser": "youtube",
}


def fixture(name):
    return (FIXTURES / name).read_text(encoding="utf-8")


class Response(io.BytesIO):
    def __init__(self, body, content_type):
        super().__init__(body)
        self.status = 200
        self.headers = Message()
        self.headers["Content-Type"] = content_type


class Upstreams:
    def __init__(self):
        self.routes = {
            BLOG_URL: "listing.html", ATOM_URL: "youtube.atom",
            **{BLOG_URL + name + "/": name + ".html" for name in ("newer", "same-day", "older", "empty")},
            **{BLOG_URL + path: "empty.html" for path in ("case%7Ctest/", "existing/", "after-up/", "tab-frag/")},
        }
        self.overrides = {}
        self.requests = []
        self.active = 0
        self.peak = 0
        self.article_requests = 0
        self.lock = Lock()
        self.first_three = Barrier(3)

    def open(self, request, timeout):
        url = request.full_url
        article = url.startswith(BLOG_URL) and url != BLOG_URL
        with self.lock:
            self.requests.append((url, request.get_header("Accept")))
            if article:
                self.active += 1
                self.peak = max(self.peak, self.active)
                self.article_requests += 1
                wait = self.article_requests <= 3
        try:
            if article and wait:
                self.first_three.wait(timeout=5)
            original = fixture(self.routes[url])
            response = self.overrides.get(url, original)
            if isinstance(response, int):
                raise HTTPError(url, response, "Source unavailable", {}, None)
            charset = "windows-1252" if url == BLOG_URL + "newer/" else "utf-8"
            content_type = "application/atom+xml" if url == ATOM_URL else "text/html"
            if isinstance(response, str):
                response = response.encode(charset)
            return Response(response, f"{content_type}; charset={charset}")
        finally:
            if article:
                with self.lock:
                    self.active -= 1


class GeneratorTest(unittest.TestCase):
    def setUp(self):
        self.scratch = TemporaryDirectory()
        self.addCleanup(self.scratch.cleanup)
        self.root = Path(self.scratch.name)
        self.output = self.root / "output"
        self.upstreams = Upstreams()
        transport = patch.object(brewery, "urlopen", self.upstreams.open)
        transport.start()
        self.addCleanup(transport.stop)
        self.blog = brewery.load_sources(brewery.DEFAULT_CONFIG)[0]
        self.youtube = brewery.Source(**YOUTUBE)

    def generate(self, *sources):
        brewery.generate_feeds(sources, self.output, REPO)

    def snapshot(self):
        return {path.name: path.read_bytes() for path in self.output.iterdir()}

    def test_fixture_parity_and_catalog(self):
        self.generate(self.youtube, self.blog)
        files = self.snapshot()
        for name in (self.blog.filename, self.youtube.filename):
            self.assertEqual(files[name], (FIXTURES / ("go-" + name)).read_bytes())
        self.assertEqual(set(files), {self.blog.filename, self.youtube.filename, "README.md", "feeds.opml"})
        base = f"https://raw.githubusercontent.com/{REPO}/feeds/"
        self.assertEqual(ET.fromstring(files["feeds.opml"]).findall("body/outline")[0].attrib,
                         {"type": "rss", "text": "thinking-machines-blog", "xmlUrl": base + self.blog.filename})
        self.assertEqual(files["README.md"].decode(), "\n".join([
            "# Published RSS feeds", "", f"[Download OPML to import all feeds]({base}feeds.opml)", "",
            f"- [{self.blog.filename}]({base}{self.blog.filename})", f"- [youtube.xml]({base}youtube.xml)", "",
        ]))
        self.assertEqual(self.upstreams.requests[0], (ATOM_URL, "application/atom+xml"))
        self.assertCountEqual(self.upstreams.requests[1:], [
            (BLOG_URL + path, "text/html") for path in ("", "newer/", "same-day/", "older/", "empty/")
        ])
        self.assertEqual(self.upstreams.peak, 3)

    def test_blog_guids_keep_escaping(self):
        self.upstreams.overrides[BLOG_URL] = "".join(
            f'<a class="post-item-link" href="{href}"><h2 class="post-title">'
            f'{title}</h2><time datetime="2025-09-10"></time></a>' for href, title in [
                ("/blog/case|test/", "Pipe"), ("%2e%2e/blog/existing/", "Escaped dots"),
                ("bad%path/", "Malformed escape"), ("/blog/../..//blog/after-up/", "Parent segments"),
                ("/blog/tab-frag/#&#9;x", "Tab in fragment"),
            ]
        )
        self.generate(self.blog)
        items = ET.parse(self.output / self.blog.filename).findall("channel/item")
        urls = [BLOG_URL + path for path in ("case%7Ctest/", "%2e%2e/blog/existing/", "after-up/", "tab-frag/")]
        self.assertEqual([(item.findtext("link"), item.findtext("guid")) for item in items], [(url, url) for url in urls])
        self.assertCountEqual([url for url, _ in self.upstreams.requests], [
            BLOG_URL, *(BLOG_URL + path for path in ("case%7Ctest/", "existing/", "after-up/", "tab-frag/")),
        ])

    def test_global_concurrency_and_repeatable_output(self):
        second = brewery.Source("second.xml", self.blog.url, self.blog.title, self.blog.description, self.blog.parser)
        self.generate(self.blog, second)
        before = self.snapshot()
        self.assertEqual(before[self.blog.filename], before[second.filename])
        self.generate(self.blog, second)
        self.assertEqual(before, self.snapshot())
        self.assertEqual(self.upstreams.peak, 3)

    def test_later_failure_leaves_all_output_unchanged(self):
        self.generate(self.youtube, self.blog)
        before = self.snapshot()
        self.upstreams.overrides[ATOM_URL] = fixture("youtube.atom").replace("No description", "Changed title")
        for url, body in [
            (BLOG_URL + "same-day/", 503),
            (BLOG_URL, fixture("listing.html").replace("20250910", "2025-02-29")),
            (BLOG_URL, "<main>No matching cards</main>"),
            (BLOG_URL, fixture("listing.html").encode("utf-8") + b"\xff"),
        ]:
            with self.subTest(url=url, body=type(body)):
                self.upstreams.overrides[url] = body
                with self.assertRaisesRegex(ValueError, "Failed to generate thinking-machines-blog.xml"):
                    self.generate(self.youtube, self.blog)
                self.assertEqual(before, self.snapshot())
                del self.upstreams.overrides[url]

    def test_invalid_atom(self):
        atom = fixture("youtube.atom")
        for body in [
            atom.replace("<y:videoId>XyZaBc67890</y:videoId>", ""),
            atom.replace("</a:feed>", ""),
            atom.replace("http://www.w3.org/2005/Atom", "https://wrong-namespace.example.test"),
            atom.replace("2025-10-26T00:00:00Z", "2025-02-29T00:00:00Z"),
            atom.replace("<a:feed", "<!DOCTYPE a:feed [<!ENTITY author 'Example'>]><a:feed", 1),
        ]:
            with self.assertRaisesRegex(ValueError, "Failed to generate youtube.xml"):
                self.upstreams.overrides[ATOM_URL] = body
                self.generate(self.youtube)
            self.assertFalse(self.output.exists())

    def test_invalid_config_blocks_all_requests(self):
        config = self.root / "config.json"
        for override in [
            {"url": "https://www.youtube.com/@not-a-channel"}, {"url": "https://user@www.youtube.com/"},
            {"filename": self.blog.filename}, {"filename": "../escape.xml"}, {"unexpected": "key"},
            {"description": " "}, {"parser": "unknown"},
        ]:
            config.write_text(json.dumps([vars(self.blog), dict(YOUTUBE, **override)]), encoding="utf-8")
            argv = ["generate_feeds.py", "--config", str(config), "--output-dir", str(self.output)]
            with self.subTest(override=override), patch("sys.argv", argv), patch("sys.stderr", io.StringIO()):
                self.assertEqual(brewery.main(), 1)
        self.assertEqual(self.upstreams.requests, [])
        self.assertFalse(self.output.exists())

    def test_response_size_limit(self):
        with patch.object(brewery, "MAX_BYTES", 10):
            with self.assertRaisesRegex(ValueError, "response exceeds 8 MiB"):
                brewery.fetch_upstream(BLOG_URL, "text/html")


if __name__ == "__main__":
    unittest.main()
