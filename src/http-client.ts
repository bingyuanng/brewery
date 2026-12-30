const maxBytes = 8 * 1024 * 1024;

// Bound the decoded HTTP response as well as its total fetch time. The same
// stream is consumed by HTMLRewriter or by the Atom parser, without buffering HTML.
export async function fetchUpstream(address: string, accept: string): Promise<ReadableStream<Uint8Array>> {
  const response = await fetch(address, {
    headers: { Accept: accept, "User-Agent": "Brewery RSS feed generator" },
    signal: AbortSignal.timeout(30_000),
  });
  if (!response.ok || !response.body) {
    await response.body?.cancel();
    throw new Error(address + ": HTTP " + response.status + " " + response.statusText);
  }

  try {
    const charset = /(?:^|;)\s*charset\s*=\s*(?:"([^"]+)"|([^;\s]+))/i.exec(response.headers.get("Content-Type") ?? "");
    const decoder = new TextDecoder(charset?.[1] ?? charset?.[2] ?? "utf-8", { fatal: true });
    const encoder = new TextEncoder();
    let bytes = 0;
    return response.body.pipeThrough(new TransformStream<Uint8Array, Uint8Array>({
      transform(chunk, controller) {
        bytes += chunk.byteLength;
        if (bytes > maxBytes) throw new Error(address + ": response exceeds 8 MiB");
        const decoded = decoder.decode(chunk, { stream: true });
        if (decoder.encoding === "utf-8") controller.enqueue(chunk);
        else if (decoded) controller.enqueue(encoder.encode(decoded));
      },
      flush(controller) {
        const rest = decoder.decode();
        if (rest) controller.enqueue(encoder.encode(rest));
      },
    }));
  } catch (error) {
    await response.body.cancel();
    throw error;
  }
}
