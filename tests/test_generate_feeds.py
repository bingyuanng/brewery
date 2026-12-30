import json
import unittest
from dataclasses import asdict, replace
from datetime import date
from html import unescape
from pathlib import Path
from tempfile import TemporaryDirectory
from unittest.mock import patch
from xml.etree import ElementTree as ET

from scripts.generate_feeds import (
    DESCRIPTION_LIMIT,
    Post,
    Source,
    generate_feeds,
    load_sources,
    parse_blog,
    parse_description,
    render_feed,
)

BLOG_URL = "https://example.com/blog/"
SOURCE = Source("example.xml", BLOG_URL, "Example blog", "Research notes", "thinking-machines")


class FeedTests(unittest.TestCase):
    def test_parse_and_render(self):
        posts = parse_blog("""
            <nav><a href="/blog/">Connectionism</a></nav>
            <ol class="post-group">
              <li><a class="post-item-link" href="/blog/older/">
                <h2 class="post-title">Older post</h2>
                <time datetime="2025-09-10">Sep 10, 2025</time>
              </a></li>
              <li><a class="post-item-link featured" href="/blog/newer/?ref=listing">
                <h2 class="post-title">News &amp; <em>Research</em></h2>
                <time datetime="2025-10-27">Oct 27, 2025</time>
              </a></li>
              <li><a class="post-item-link" href="/blog/newer/#intro">
                <h2 class="post-title">Duplicate</h2>
                <time datetime="2025-10-27">Oct 27, 2025</time>
              </a></li>
            </ol>
        """, BLOG_URL)
        self.assertEqual(posts, [
            Post("News & Research", BLOG_URL + "newer/", date(2025, 10, 27)),
            Post("Older post", BLOG_URL + "older/", date(2025, 9, 10)),
        ])

        posts[0] = replace(posts[0], description="News & research <preview>")
        rss = ET.fromstring(ET.tostring(render_feed(SOURCE, posts).getroot()))
        self.assertEqual(rss.attrib["version"], "2.0")
        self.assertEqual(rss.findtext("channel/link"), BLOG_URL)
        item = rss.find("channel/item")
        self.assertEqual(item.findtext("title"), "News & Research")
        self.assertEqual(item.findtext("guid"), item.findtext("link"))
        self.assertEqual(item.findtext("pubDate"), "Mon, 27 Oct 2025 00:00:00 GMT")
        self.assertEqual(unescape(item.findtext("description")), "News & research <preview>")
        self.assertIsNone(rss.findall("channel/item")[1].find("description"))

    def test_description_prefers_standard_metadata(self):
        html = '''<head>
            <meta property="og:description" content="Social preview">
            <meta name="description" content=" A short &amp; useful\n                 article preview. ">
        </head>'''
        self.assertEqual(parse_description(html), "A short & useful article preview.")

    def test_description_falls_back_to_open_graph_and_trims(self):
        text = "Research notes. " * 80
        html = f'''<head>
            <meta name="description" content=" ">
            <meta property="og:description" content="{text}">
        </head>'''
        preview = parse_description(html)
        self.assertLessEqual(len(preview), DESCRIPTION_LIMIT)
        self.assertTrue(preview.endswith("…"))
        self.assertTrue(text.startswith(preview[:-1]))

    def test_description_ignores_body_metadata(self):
        self.assertEqual(parse_description('<body><meta name="description" content="Ignore"></body>'), "")

    def test_missing_posts_fails(self):
        with self.assertRaisesRegex(ValueError, "No posts found"):
            parse_blog('<a href="/blog/">Example blog</a>', BLOG_URL)

    def test_generates_one_file_per_configured_source(self):
        other = replace(SOURCE, filename="second.xml", url="https://example.org/news/", title="Other source")
        listing = '''<a class="post-item-link" href="new/">
            <h2 class="post-title">A post</h2><time datetime="2025-10-27"></time>
        </a>'''
        def fetch(url):
            if url in (SOURCE.url, other.url):
                return listing
            self.assertIn(url, (SOURCE.url + "new/", other.url + "new/"))
            return '<head><meta name="description" content="An excerpt"></head>'

        with TemporaryDirectory() as directory:
            root = Path(directory)
            config = root / "feeds.json"
            config.write_text(json.dumps([asdict(SOURCE), asdict(other)]), encoding="utf-8")
            output = root / "output"
            with patch("scripts.generate_feeds.fetch_html", side_effect=fetch):
                generate_feeds(load_sources(config), output)
            self.assertEqual({p.name for p in output.iterdir()}, {SOURCE.filename, other.filename})
            for source in (SOURCE, other):
                channel = ET.parse(output / source.filename).find("channel")
                self.assertEqual(channel.findtext("title"), source.title)
                self.assertEqual(channel.findtext("link"), source.url)
                self.assertEqual(channel.findtext("item/link"), source.url + "new/")
                self.assertEqual(channel.findtext("item/description"), "An excerpt")

    def test_rejects_unsafe_filenames_and_duplicates(self):
        with TemporaryDirectory() as directory:
            config = Path(directory) / "feeds.json"
            for sources, message in (
                ([replace(SOURCE, filename="../bad.xml")], "Invalid feed filename"),
                ([SOURCE, SOURCE], "Duplicate feed filename"),
                ([replace(SOURCE, parser="missing")], "Unknown parser"),
            ):
                with self.subTest(message=message):
                    config.write_text(json.dumps([asdict(source) for source in sources]), encoding="utf-8")
                    with self.assertRaisesRegex(ValueError, message):
                        load_sources(config)


if __name__ == "__main__":
    unittest.main()
