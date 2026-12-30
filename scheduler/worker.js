const dispatchURL =
  "https://api.github.com/repos/bingyuanng/brewery/actions/workflows/feeds.yml/dispatches";

export default {
  async scheduled(_event, env) {
    if (!env.GITHUB_TOKEN) {
      throw new Error("Missing GITHUB_TOKEN Worker secret");
    }

    const response = await fetch(dispatchURL, {
      method: "POST",
      headers: {
        Authorization: `Bearer ${env.GITHUB_TOKEN}`,
        Accept: "application/vnd.github+json",
        "Content-Type": "application/json",
        "User-Agent": "brewery-scheduler",
        "X-GitHub-Api-Version": "2026-03-10",
      },
      body: JSON.stringify({ ref: "main" }),
    });

    if (!response.ok) {
      throw new Error(`GitHub workflow dispatch failed: HTTP ${response.status}`);
    }

    console.log("GitHub accepted the Brewery workflow dispatch");
  },
};
