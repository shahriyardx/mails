import { describe, expect, it } from "vitest";
import { onPage } from "./pages";

describe("onPage", () => {
  it.each([
    ["/settings/blocked", "blocked", true],
    ["/settings/blocked/", "blocked", true],
    ["/settings/blocked-senders", "blocked", false],
    ["/settings/blocked-senders", "blocked-senders", true],
    ["/settings/domains/dom_1", "domains", true],
  ])("%s on %s: %s", (pathname, path, want) => {
    expect(onPage(pathname, path)).toBe(want);
  });
});
