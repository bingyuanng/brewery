import { serve } from "./cdn/serve";
import { allowedFeedFilenames } from "./config";
import { publish } from "./publish";

interface Env {
  FEEDS: R2Bucket;
}

export default {
  fetch(request, env) {
    return serve(request, env.FEEDS, allowedFeedFilenames);
  },
  async scheduled(_event, env) {
    await publish(env.FEEDS);
  },
} satisfies ExportedHandler<Env>;
