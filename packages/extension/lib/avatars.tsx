import { createContext, useContext, useEffect, useState } from "react";
import type { Settings } from "./settings";

/**
 * Sender pictures, from the instance's GET /api/v1/avatar (Gravatar, brand
 * logo or site icon, looked up by the server so no outside service learns
 * who mails you). An <img> cannot send the API key, so the picture is
 * fetched with it and shown from a blob: URL.
 *
 * One request per address per popup: the answers are kept here, and the
 * server's Cache-Control (a day for a hit, an hour for a miss) lets the
 * browser answer the next popup itself.
 */

type Source = Pick<Settings, "baseUrl" | "apiKey">;

const AvatarSource = createContext<Source | null>(null);

export const AvatarProvider = AvatarSource.Provider;

const pictures = new Map<string, Promise<string | null>>();

function load(source: Source, address: string): Promise<string | null> {
  const key = `${source.baseUrl}|${address.toLowerCase()}`;
  let picture = pictures.get(key);
  if (!picture) {
    picture = fetch(`${source.baseUrl}/api/v1/avatar?address=${encodeURIComponent(address)}`, {
      headers: { Authorization: `Bearer ${source.apiKey}` },
      credentials: "omit",
    })
      .then(async (response) => {
        const type = response.headers.get("Content-Type") ?? "";
        if (!response.ok || !type.startsWith("image/")) return null;
        return URL.createObjectURL(await response.blob());
      })
      .catch(() => null);
    pictures.set(key, picture);
  }
  return picture;
}

/** The picture's URL for an address, or null while loading or when none. */
export function useAvatar(address?: string | null): string | null {
  const source = useContext(AvatarSource);
  const [url, setUrl] = useState<string | null>(null);

  useEffect(() => {
    setUrl(null);
    if (!source?.baseUrl || !source.apiKey || !address) return;
    let alive = true;
    void load(source, address).then((found) => {
      if (alive) setUrl(found);
    });
    return () => {
      alive = false;
    };
  }, [source, address]);

  return url;
}
