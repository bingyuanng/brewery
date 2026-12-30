export const feedContentType = "application/rss+xml; charset=utf-8";
export const manifestKey = "brewery/catalog.json";
export const feedKey = (filename: string) => "brewery/feeds/" + filename;
export const feedFilename = (name: unknown): name is string =>
  typeof name === "string" && /^[a-z0-9][a-z0-9_-]*\.xml$/.test(name);
