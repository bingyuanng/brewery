# Brewery

Brewery turns public web pages into RSS feeds. GitHub Actions rebuilds the XML files every two hours and commits changes to the `feeds` branch. No GitHub Pages setup is needed.

| Source | Feed path |
| --- | --- |
| [Connectionism, the Thinking Machines Lab blog](https://thinkingmachines.ai/blog/) | `thinking-machines-blog.xml` |

Push the workflow to the default branch of a public GitHub repo, then select **Actions → Publish RSS feeds → Run workflow**. The first successful run creates the `feeds` branch. The workflow token needs permission to write contents to that branch.

Subscribe to `https://raw.githubusercontent.com/<owner>/brewery/feeds/thinking-machines-blog.xml`, replacing `<owner>` with your GitHub username or organization.

Edit [`feeds.json`](feeds.json) to manage sources. Each entry specifies the listing URL, output filename, feed title and description, and parser. The generator builds one XML file per entry. A site with different page markup needs a compatible parser; a URL alone isn’t enough.

To generate and test locally from the repo root:

```sh
python3 scripts/generate_feeds.py --output-dir "$(mktemp -d)"
python3 -B -m unittest discover -s tests
```
