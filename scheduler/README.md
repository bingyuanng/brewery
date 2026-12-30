# Brewery scheduler

A Cloudflare Worker triggers **Publish RSS feeds** on `main` every two hours on the hour (`00:00`, `02:00`, `04:00` UTC, and so on). GitHub still generates and publishes the feeds.

## Deploy from GitHub Actions

1. In Cloudflare, create an API token using the **Edit Cloudflare Workers** template and scope it to the account where the Worker will run.
2. In the Brewery repository, go to **Settings → Secrets and variables → Actions**. Add repository secrets `CLOUDFLARE_API_TOKEN` and `CLOUDFLARE_ACCOUNT_ID`.
3. Push this workflow to `main`. [Deploy Brewery scheduler](../.github/workflows/deploy-scheduler.yml) runs on pushes or merges that change `scheduler/` or the deploy workflow. You can also run it manually on `main`. Don't enable Workers Builds for the same Worker if GitHub Actions is deploying it.
4. Create a [fine-grained GitHub token](https://github.com/settings/personal-access-tokens/new) restricted to `bingyuanng/brewery` with **Actions: Read and write**. In Cloudflare, open `brewery-scheduler` and add it under **Settings → Variables and Secrets** as a Worker secret named `GITHUB_TOKEN`. This is separate from the GitHub Actions deploy secrets.

## Deploy locally instead

From `scheduler/`, run:

```sh
npx wrangler login
npx wrangler secret put GITHUB_TOKEN
npx wrangler deploy
```

Paste the fine-grained GitHub token at the secret prompt. Do not commit it.

## Switch schedules

Confirm a Cloudflare Cron Event produces a successful `workflow_dispatch` run in [GitHub Actions](https://github.com/bingyuanng/brewery/actions/workflows/feeds.yml). Then remove only the `schedule:` block from [the publish workflow](../.github/workflows/feeds.yml) to prevent duplicate runs. Keep `workflow_dispatch:` enabled.
