// @vitest-environment jsdom
import { act, createElement } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, describe, expect, it, vi } from "vitest";
import { Avatar } from "@/components/kit";
import { AvatarProvider } from "./avatars";

const source = { baseUrl: "https://mails.test", apiKey: "mk_secret" };

async function render(address: string) {
  const host = document.createElement("div");
  const root = createRoot(host);
  await act(async () => {
    root.render(
      createElement(
        AvatarProvider,
        { value: source },
        createElement(Avatar, { name: "Ada", address }),
      ),
    );
  });
  // Let the fetch and blob promises settle.
  await act(async () => {
    await new Promise((r) => setTimeout(r, 0));
  });
  return host;
}

describe("sender pictures", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("fetches with the key, once per address, and shows the picture", async () => {
    // A string body, not jsdom's Blob: Node 22's Response cannot read that
    // Blob (it has no stream()), so the picture never arrives there.
    const fetch = vi.fn(
      async () => new Response("png", { headers: { "Content-Type": "image/png" } }),
    );
    vi.stubGlobal("fetch", fetch);
    URL.createObjectURL = vi.fn(() => "blob:ada");

    const host = await render("ada@pics.test");
    await render("Ada@Pics.test");

    expect(fetch).toHaveBeenCalledTimes(1);
    const [url, init] = fetch.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toBe("https://mails.test/api/v1/avatar?address=ada%40pics.test");
    expect((init.headers as Record<string, string>).Authorization).toBe("Bearer mk_secret");
    expect(init.credentials).toBe("omit");
    expect(host.querySelector("img")?.getAttribute("src")).toBe("blob:ada");
    expect(host.textContent).toBe("A"); // initials stay under the picture
  });

  it("keeps the initials when there is no picture", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response(null, { status: 404 })),
    );
    const host = await render("nobody@pics.test");
    expect(host.querySelector("img")).toBeNull();
    expect(host.textContent).toBe("A");
  });
});
