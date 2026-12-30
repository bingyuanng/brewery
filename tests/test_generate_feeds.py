import unittest
from dataclasses import replace
from datetime import date
from html import unescape
from xml.etree import ElementTree as ET

from scripts.generate_feeds import (
    BLOG_URL,
    DESCRIPTION_LIMIT,
    Post,
    parse_blog,
    parse_description,
    render_feed,
)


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
        """)
        self.assertEqual(posts, [
            Post("News & Research", BLOG_URL + "newer/", date(2025, 10, 27)),
            Post("Older post", BLOG_URL + "older/", date(2025, 9, 10)),
        ])

        posts[0] = replace(posts[0], description="News & research <preview>")
        rss = ET.fromstring(ET.tostring(render_feed(posts).getroot()))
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
            parse_blog('<a href="/blog/">Connectionism</a>')


if __name__ == "__main__":
    unittest.main()
