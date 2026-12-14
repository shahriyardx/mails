/**
 * The one place the dashboard talks to the Go server: a typed fetch wrapper,
 * query keys, and a react-query hook per resource. Screens never call fetch.
 *
 * Errors from the server are {"error", "code"} and become ApiError.
 */
import {
  type InfiniteData,
  MutationCache,
  onlineManager,
  QueryCache,
  QueryClient,
  type QueryKey,
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { useEffect } from "react";
import { forgetMail, OFFLINE_MAX_AGE, QUEUED, trimSaved, wipeOffline } from "./offline";
import type {
  ApiKey,
  ApiKeyInput,
  ApiKeyList,
  Attachment,
  AuthStatus,
  BlockedSender,
  Contact,
  Counts,
  DeliveryFilter,
  Domain,
  DomainImport,
  DomainRef,
  Filter,
  FilterInput,
  ForwardAddress,
  ForwardingView,
  ForwardRule,
  InboundStatus,
  Label,
  LiveEvent,
  LogFilter,
  LogRow,
  Mailbox,
  MailboxInput,
  MailboxPatch,
  Message,
  MessageDetail,
  Metrics,
  OutgoingMail,
  Overview,
  Page,
  Preferences,
  PublishResult,
  PushState,
  ReportingStatus,
  SendResult,
  Setup,
  Suppression,
  Thread,
  ThreadChange,
  ThreadFilter,
  Webhook,
  WebhookDelivery,
  WebhookInput,
  WebhookPatch,
  WebhookResult,
} from "./types";

// ---- Client ---------------------------------------------------------------

export class ApiError extends Error {
  constructor(
    message: string,
    readonly status: number,
    readonly code: string,
  ) {
    super(message);
    this.name = "ApiError";
  }
}

type Query = Record<string, string | number | boolean | null | undefined>;

export function withQuery(path: string, query?: Query) {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(query ?? {})) {
    if (value !== undefined && value !== null && value !== "") params.set(key, String(value));
  }
  const qs = params.toString();
  return qs ? `${path}?${qs}` : path;
}

/**
 * Calls the API. A plain object body is sent as JSON, FormData as multipart.
 * Resolves to the parsed JSON (undefined for 204), rejects with ApiError.
 */
export async function api<T>(
  path: string,
  init: { method?: string; body?: unknown; query?: Query; signal?: AbortSignal } = {},
): Promise<T> {
  const { method = "GET", body, query, signal } = init;
  const headers: Record<string, string> = { Accept: "application/json" };
  let payload: BodyInit | undefined;
  if (body instanceof FormData) payload = body;
  else if (body !== undefined) {
    headers["Content-Type"] = "application/json";
    payload = JSON.stringify(body);
  }

  let response: Response;
  try {
    response = await fetch(withQuery(path, query), {
      method,
      headers,
      body: payload,
      signal,
      credentials: "same-origin",
    });
  } catch (error) {
    if (error instanceof DOMException && error.name === "AbortError") throw error;
    throw new ApiError("Could not reach the server. Check your connection.", 0, "network_error");
  }

  if (response.status === 204) return undefined as T;
  const text = await response.text();
  let data: unknown;
  try {
    data = text ? JSON.parse(text) : undefined;
  } catch {
    data = undefined;
  }
  if (!response.ok) {
    const err = (data ?? {}) as { error?: unknown; code?: unknown };
    throw new ApiError(
      typeof err.error === "string" && err.error
        ? err.error
        : `Request failed (${response.status})`,
      response.status,
      typeof err.code === "string" ? err.code : "http_error",
    );
  }
  return data as T;
}

/** A message fit for a toast, from anything thrown. */
export function errorMessage(error: unknown) {
  if (error instanceof Error && error.message) return error.message;
  return "Something went wrong";
}

// ---- Query client and keys ------------------------------------------------

export const keys = {
  auth: ["auth"] as const,
  threads: (filter?: ThreadFilter) =>
    filter ? (["threads", filter] as const) : (["threads"] as const),
  thread: (id?: string) => (id ? (["thread", id] as const) : (["thread"] as const)),
  counts: ["counts"] as const,
  labels: ["labels"] as const,
  mailboxes: ["mailboxes"] as const,
  contacts: (q: string) => ["contacts", q] as const,
  imageTrust: (senders: string[]) => ["image-trust", senders] as const,
  preferences: ["preferences"] as const,
  setup: ["setup"] as const,
};

/**
 * A 401 anywhere means the session ended: forget the mail saved on this
 * device and re-check auth so the gate shows sign-in.
 */
function onError(error: unknown) {
  if (error instanceof ApiError && error.status === 401) {
    void forgetMail(queryClient);
    void queryClient.invalidateQueries({ queryKey: keys.auth });
  }
}

export const queryClient = new QueryClient({
  queryCache: new QueryCache({ onError }),
  mutationCache: new MutationCache({ onError }),
  defaultOptions: {
    queries: {
      staleTime: 30_000,
      retry: (count, error) =>
        count < 2 && !(error instanceof ApiError && error.status >= 400 && error.status < 500),
      refetchOnWindowFocus: false,
      // Kept as long as the offline copy (src/lib/offline.ts), or saved mail
      // nobody is looking at would drop out of it after five minutes.
      gcTime: OFFLINE_MAX_AGE,
    },
    // Offline, a change fails at once with a clear error. Only the thread
    // actions below wait for the connection.
    mutations: { networkMode: "always" },
  },
});

// TanStack starts out "online" and only learns from later online/offline
// events: a page opened with no connection would try, fail and show errors.
if (typeof navigator !== "undefined" && typeof navigator.onLine === "boolean") {
  onlineManager.setOnline(navigator.onLine);
}

/** Mail actions that may wait offline: archive, trash, star, read, labels, snooze. */
const queued = {
  change: [QUEUED, "change-threads"] as const,
  remove: [QUEUED, "delete-threads"] as const,
  restore: [QUEUED, "restore-threads"] as const,
};

const changeThreads = ({ ids, change }: { ids: string[]; change: ThreadChange }) =>
  api<{ ids: string[] }>("/api/app/threads", { method: "PATCH", body: { ids, ...change } });
const deleteThreads = ({ ids, permanent = false }: { ids: string[]; permanent?: boolean }) =>
  api("/api/app/threads/delete", { method: "POST", body: { ids, permanent } });
const restoreThreads = (ids: string[]) =>
  api("/api/app/threads/restore", { method: "POST", body: { ids } });

// Defaults let a paused action saved before a reload run once back online
// (the hooks below override them while the page that made it is open).
queryClient.setMutationDefaults(queued.change, {
  mutationFn: changeThreads,
  networkMode: "online",
  onSettled: (_data, _error, { ids }) => refreshThreads(queryClient, ids),
});
queryClient.setMutationDefaults(queued.remove, {
  mutationFn: deleteThreads,
  networkMode: "online",
  onSettled: (_data, _error, { ids }) => refreshThreads(queryClient, ids),
});
queryClient.setMutationDefaults(queued.restore, {
  mutationFn: restoreThreads,
  networkMode: "online",
  onSettled: (_data, _error, ids) => refreshThreads(queryClient, ids),
});

const OFFLINE_THREADS = 50;

/**
 * Saves the first 50 conversations of a list for offline reading, one at a
 * time after a short wait, skipping ones already fresh in the cache.
 */
export function useSaveForOffline(threads: Thread[], enabled: boolean) {
  const client = useQueryClient();
  const ids = enabled
    ? threads
        .slice(0, OFFLINE_THREADS)
        .map((t) => t.id)
        .join(",")
    : "";
  useEffect(() => {
    if (!ids) return;
    let stopped = false;
    let running = false;
    const run = async () => {
      if (running) return;
      running = true;
      for (const id of ids.split(",")) {
        if (stopped || !onlineManager.isOnline()) break;
        await client.prefetchQuery({
          queryKey: keys.thread(id),
          queryFn: ({ signal }) => api<Thread>(`/api/app/threads/${id}`, { signal }),
          staleTime: 10 * 60_000,
        });
      }
      running = false;
      if (!stopped) trimSaved(client);
    };
    const timer = setTimeout(run, 3000);
    // Opened offline: save them once the connection is back.
    const unsubscribe = onlineManager.subscribe((online) => {
      if (online) void run();
    });
    return () => {
      stopped = true;
      clearTimeout(timer);
      unsubscribe();
    };
  }, [client, ids]);
}

// ---- Auth -----------------------------------------------------------------

export function useAuthStatus() {
  return useQuery({
    queryKey: keys.auth,
    queryFn: ({ signal }) => api<AuthStatus>("/api/auth/status", { signal }),
    staleTime: Number.POSITIVE_INFINITY,
  });
}

export function useSignOut() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: () => api<void>("/api/auth/sign-out", { method: "POST" }),
    onSuccess: async () => {
      client.clear();
      await wipeOffline();
      window.location.assign("/sign-in");
    },
  });
}

// ---- Threads --------------------------------------------------------------

const PAGE_SIZE = 50;

export function useThreads(filter: ThreadFilter) {
  return useInfiniteQuery({
    queryKey: keys.threads(filter),
    queryFn: ({ pageParam, signal }) =>
      api<Page<Thread>>("/api/app/threads", {
        query: { ...filter, cursor: pageParam, limit: PAGE_SIZE },
        signal,
      }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => (last.has_more ? (last.next_cursor ?? undefined) : undefined),
  });
}

export function useThread(id: string | undefined) {
  return useQuery({
    queryKey: keys.thread(id),
    queryFn: ({ signal }) => api<Thread>(`/api/app/threads/${id}`, { signal }),
    enabled: Boolean(id),
  });
}

/** Sidebar numbers, narrowed to a mailbox or domain when one is open. */
export function useCounts(scope: { mailbox?: string; domain?: string } = {}) {
  return useQuery({
    queryKey: [...keys.counts, scope],
    queryFn: ({ signal }) => api<Counts>("/api/app/counts", { query: scope, signal }),
    placeholderData: (previous) => previous,
  });
}

type ThreadPages = InfiniteData<Page<Thread>>;

/** Applies fn to every cached thread list, keeping a snapshot to roll back. */
function editLists(client: QueryClient, fn: (t: Thread, filter: ThreadFilter) => Thread | null) {
  const snapshot = client.getQueriesData<ThreadPages>({ queryKey: keys.threads() });
  for (const [key, data] of snapshot) {
    if (!data) continue;
    const filter = (key[1] ?? {}) as ThreadFilter;
    client.setQueryData<ThreadPages>(key, {
      ...data,
      pages: data.pages.map((page) => ({
        ...page,
        data: page.data.flatMap((t) => {
          const next = fn(t, filter);
          return next ? [next] : [];
        }),
      })),
    });
  }
  return () => {
    for (const [key, data] of snapshot) client.setQueryData(key, data);
  };
}

function refreshThreads(client: QueryClient, ids: string[]) {
  void client.invalidateQueries({ queryKey: keys.threads() });
  void client.invalidateQueries({ queryKey: keys.counts });
  for (const id of ids) void client.invalidateQueries({ queryKey: keys.thread(id) });
}

/**
 * Changes threads (move, read, star, labels). The lists update at once: a
 * moved thread leaves them, read/star flip in place. Rolled back on error.
 */
export function useChangeThreads() {
  const client = useQueryClient();
  return useMutation({
    mutationKey: queued.change,
    mutationFn: changeThreads,
    networkMode: "online",
    onMutate: async ({ ids, change }) => {
      await client.cancelQueries({ queryKey: keys.threads() });
      return changeLists(client, ids, change);
    },
    onError: (_error, _vars, rollback) => rollback?.(),
    onSettled: (_data, _error, { ids }) => refreshThreads(client, ids),
  });
}

const MOVED_OUT = new Set(["inbox", "archive", "spam", "trash"]);

/**
 * The optimistic part of useChangeThreads. A moved thread leaves only the
 * Inbox, Archive, Spam or Trash list it is moving out of; Starred, Sent,
 * Drafts and label views keep it (the server keeps it there too, or the
 * refetch says otherwise). Read/star flip in place. Returns the rollback.
 */
export function changeLists(client: QueryClient, ids: string[], change: ThreadChange) {
  const set = new Set(ids);
  return editLists(client, (t, filter) => {
    if (!set.has(t.id)) return t;
    if (change.snoozed_until !== undefined) {
      // Snoozing leaves the Inbox; waking leaves Snoozed.
      const leaves = change.snoozed_until ? filter.folder === "inbox" : filter.folder === "snoozed";
      return leaves ? null : { ...t, snoozed_until: change.snoozed_until };
    }
    if (change.folder) {
      const leaves = MOVED_OUT.has(filter.folder ?? "") && filter.folder !== change.folder;
      return leaves ? null : t;
    }
    return {
      ...t,
      ...(change.is_read !== undefined && {
        unread_count: change.is_read ? 0 : Math.max(1, t.unread_count),
      }),
      ...(change.is_starred !== undefined && { is_starred: change.is_starred }),
    };
  });
}

/** Moves threads to trash, or deletes them for good with permanent. */
export function useDeleteThreads() {
  const client = useQueryClient();
  return useMutation({
    mutationKey: queued.remove,
    mutationFn: deleteThreads,
    networkMode: "online",
    onMutate: async ({ ids }) => {
      await client.cancelQueries({ queryKey: keys.threads() });
      const set = new Set(ids);
      return editLists(client, (t) => (set.has(t.id) ? null : t));
    },
    onError: (_error, _vars, rollback) => rollback?.(),
    onSettled: (_data, _error, { ids }) => refreshThreads(client, ids),
  });
}

/** Puts trashed threads back where they were. */
export function useRestoreThreads() {
  const client = useQueryClient();
  return useMutation({
    mutationKey: queued.restore,
    mutationFn: restoreThreads,
    networkMode: "online",
    onSettled: (_data, _error, ids) => refreshThreads(client, ids),
  });
}

export function useEmptyTrash() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (scope: { mailbox?: string; domain?: string }) =>
      api<{ threads: number }>("/api/app/trash/empty", { method: "POST", query: scope }),
    onSettled: () => refreshThreads(client, []),
  });
}

// ---- Labels, mailboxes, contacts -----------------------------------------

export function useLabels() {
  return useQuery({
    queryKey: keys.labels,
    queryFn: ({ signal }) => api<Page<Label>>("/api/app/labels", { signal }),
    select: (page) => page.data,
  });
}

export function useCreateLabel() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (input: { name: string; color: string }) =>
      api<Label>("/api/app/labels", { method: "POST", body: input }),
    onSettled: () => client.invalidateQueries({ queryKey: keys.labels }),
  });
}

export function useMailboxes() {
  return useQuery({
    queryKey: keys.mailboxes,
    queryFn: ({ signal }) => api<{ data: Mailbox[] }>("/api/app/mailboxes", { signal }),
    select: (res) => res.data,
    staleTime: 5 * 60_000,
  });
}

export function useContacts(q: string) {
  return useQuery({
    queryKey: keys.contacts(q),
    queryFn: ({ signal }) =>
      api<Page<Contact>>("/api/app/contacts", { query: { q, limit: 8 }, signal }),
    select: (page) => page.data,
    enabled: q.trim().length > 0,
    staleTime: 60_000,
  });
}

// ---- Remote images -------------------------------------------------------

export function useImageTrust(senders: string[]) {
  const list = [...new Set(senders.map((s) => s.toLowerCase()))].sort();
  return useQuery({
    queryKey: keys.imageTrust(list),
    queryFn: ({ signal }) =>
      api<Record<string, boolean>>("/api/app/image-trust", {
        query: { senders: list.join(",") },
        signal,
      }),
    enabled: list.length > 0,
    staleTime: 5 * 60_000,
  });
}

export function useSetImageTrust() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (input: { sender: string; allowed: boolean }) =>
      api<void>("/api/app/image-trust", { method: "PUT", body: input }),
    onSettled: () => client.invalidateQueries({ queryKey: ["image-trust"] }),
  });
}

// ---- Preferences, setup --------------------------------------------------

export function usePreferences() {
  return useQuery({
    queryKey: keys.preferences,
    queryFn: ({ signal }) => api<Preferences>("/api/app/preferences", { signal }),
    staleTime: Number.POSITIVE_INFINITY,
  });
}

/** Saves display choices, applied at once (optimistic). */
export function useSavePreferences() {
  const client = useQueryClient();
  return useMutation({
    mutationKey: keys.preferences,
    mutationFn: (patch: Partial<Preferences>) =>
      api<Preferences>("/api/app/preferences", { method: "PATCH", body: patch }),
    onMutate: (patch) => {
      const before = client.getQueryData<Preferences>(keys.preferences);
      if (before) client.setQueryData(keys.preferences, { ...before, ...patch });
      return before;
    },
    onError: (_error, _patch, before) => client.setQueryData(keys.preferences, before),
    onSuccess: (saved) => {
      // A newer save is still on its way: this answer is already out of date
      // (quick theme flips would otherwise paint each old answer in turn).
      if (client.isMutating({ mutationKey: keys.preferences }) > 1) return;
      client.setQueryData(keys.preferences, saved);
    },
  });
}

export function useSetup() {
  return useQuery({
    queryKey: keys.setup,
    queryFn: ({ signal }) => api<Setup>("/api/app/setup", { signal }),
    staleTime: 5 * 60_000,
  });
}

// ---- Settings pages ------------------------------------------------------

export const settingsKeys = {
  domains: ["domains"] as const,
  inbound: ["inbound"] as const,
  forwarding: ["forwarding"] as const,
  filters: ["filters"] as const,
  suppressions: (q?: string) =>
    q === undefined ? (["suppressions"] as const) : (["suppressions", q] as const),
  push: ["push"] as const,
  blockedSenders: ["blocked-senders"] as const,
};

function invalidate(client: QueryClient, ...queryKeys: QueryKey[]) {
  for (const queryKey of queryKeys) void client.invalidateQueries({ queryKey });
}

type DomainList = { data: Domain[]; warning: string };

/** The domain list, re-synced from SES by the server when stale. */
export function useDomains() {
  return useQuery({
    queryKey: settingsKeys.domains,
    queryFn: ({ signal }) => api<DomainList>("/api/app/domains", { signal }),
  });
}

/** Puts a changed domain back into the cached list. */
function storeDomain(client: QueryClient, domain: Domain) {
  client.setQueryData<DomainList>(
    settingsKeys.domains,
    (list) => list && { ...list, data: list.data.map((d) => (d.id === domain.id ? domain : d)) },
  );
}

/** Adding, importing or removing a domain changes mailboxes' links, setup and forwarding. */
function afterDomainsChange(client: QueryClient) {
  invalidate(client, settingsKeys.domains, keys.mailboxes, keys.setup, settingsKeys.forwarding);
}

export function useAddDomain() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (name: string) =>
      api<Domain>("/api/app/domains", { method: "POST", body: { name } }),
    onSettled: () => afterDomainsChange(client),
  });
}

export function useImportDomains() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: () => api<DomainImport>("/api/app/domains/import", { method: "POST" }),
    onSettled: () => afterDomainsChange(client),
  });
}

/** Re-checks SES and DNS now. */
export function useVerifyDomain() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => api<Domain>(`/api/app/domains/${id}/verify`, { method: "POST" }),
    onSuccess: (domain) => {
      storeDomain(client, domain);
      invalidate(client, keys.setup);
    },
  });
}

/** Swaps SES's three DKIM CNAMEs for one TXT record with a key we make. */
export function useOwnDkim() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => api<Domain>(`/api/app/domains/${id}/own-dkim`, { method: "POST" }),
    onSuccess: (domain) => storeDomain(client, domain),
  });
}

/** Writes a domain's DNS records into Cloudflare, then re-checks it. */
export function usePublishDns() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (id: string) =>
      api<PublishResult>(`/api/app/domains/${id}/dns/publish`, { method: "POST" }),
    onSuccess: (result) => storeDomain(client, result.domain),
  });
}

/** Flips forward_off in the cached forwarding page; the refetch after settles it. */
function skipWiderRules(
  client: QueryClient,
  kind: "domains" | "mailboxes",
  id: string,
  forwardOff: boolean,
) {
  client.setQueryData<ForwardingView>(
    settingsKeys.forwarding,
    (view) =>
      view && {
        ...view,
        [kind]: view[kind].map((s) => (s.id === id ? { ...s, forward_off: forwardOff } : s)),
      },
  );
}

/** Domain switches (capture every address, skip forwarding), applied at once. */
export function useUpdateDomain() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({
      id,
      ...patch
    }: {
      id: string;
      auto_create_mailboxes?: boolean;
      forward_off?: boolean;
    }) => api<Domain>(`/api/app/domains/${id}`, { method: "PATCH", body: patch }),
    onMutate: async ({ id, ...patch }) => {
      await client.cancelQueries({ queryKey: settingsKeys.domains });
      const before = client.getQueryData<DomainList>(settingsKeys.domains);
      if (before) {
        client.setQueryData<DomainList>(settingsKeys.domains, {
          ...before,
          data: before.data.map((d) => (d.id === id ? { ...d, ...patch } : d)),
        });
      }
      if (patch.forward_off !== undefined) {
        skipWiderRules(client, "domains", id, patch.forward_off);
      }
      return before;
    },
    onError: (_error, _vars, before) => before && client.setQueryData(settingsKeys.domains, before),
    onSettled: () => invalidate(client, settingsKeys.domains, settingsKeys.forwarding),
  });
}

export function useRemoveDomain() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({ id, deleteInSes }: { id: string; deleteInSes: boolean }) =>
      api<{ deleted_in_ses: boolean }>(`/api/app/domains/${id}`, {
        method: "DELETE",
        query: { delete_in_ses: deleteInSes || undefined },
      }),
    onSettled: () => {
      afterDomainsChange(client);
      // The domain's webhooks (and their deliveries) go with it.
      invalidate(client, ["webhooks"], ["webhook-deliveries"]);
    },
  });
}

export function useCreateMailbox() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (input: MailboxInput) =>
      api<Mailbox>("/api/app/mailboxes", { method: "POST", body: input }),
    onSettled: () =>
      invalidate(client, keys.mailboxes, keys.setup, settingsKeys.forwarding, keys.counts),
  });
}

/** Changes a mailbox, applied at once. A new default clears the old one. */
export function useUpdateMailbox() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({ id, ...patch }: MailboxPatch & { id: string }) =>
      api<Mailbox>(`/api/app/mailboxes/${id}`, { method: "PATCH", body: patch }),
    onMutate: async ({ id, ...patch }) => {
      await client.cancelQueries({ queryKey: keys.mailboxes });
      const before = client.getQueryData<{ data: Mailbox[] }>(keys.mailboxes);
      if (before) {
        client.setQueryData(keys.mailboxes, {
          data: before.data.map((m) =>
            m.id === id ? { ...m, ...patch } : patch.is_default ? { ...m, is_default: false } : m,
          ),
        });
      }
      if (patch.forward_off !== undefined) {
        skipWiderRules(client, "mailboxes", id, patch.forward_off);
      }
      return before;
    },
    onError: (_error, _vars, before) => before && client.setQueryData(keys.mailboxes, before),
    onSettled: () => invalidate(client, keys.mailboxes, settingsKeys.forwarding),
  });
}

/** Deletes a mailbox and all its mail. */
export function useDeleteMailbox() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (id: string) =>
      api(`/api/app/mailboxes/${id}`, { method: "DELETE", query: { confirm: true } }),
    onSettled: () =>
      invalidate(
        client,
        keys.mailboxes,
        keys.setup,
        settingsKeys.forwarding,
        keys.threads(),
        keys.counts,
      ),
  });
}

/** Cloudflare: the token, the inbound worker and each zone's routing. */
export function useInbound() {
  return useQuery({
    queryKey: settingsKeys.inbound,
    queryFn: ({ signal }) => api<InboundStatus>("/api/app/inbound", { signal }),
  });
}

/**
 * Every inbound call answers with the fresh status: connect/disconnect the
 * token, deploy/remove the worker, route/unroute a zone.
 */
export type InboundAction =
  | { method: "POST"; path: "/connect"; body: { token: string } }
  | { method: "DELETE"; path: "/connect" | "/worker" }
  | { method: "POST"; path: "/deploy" | `/zones/${string}/route` }
  | { method: "POST"; path: `/zones/${string}/unroute`; query?: { disable_routing: true } };

export function useInboundAction() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (action: InboundAction) =>
      api<InboundStatus>(`/api/app/inbound${action.path}`, {
        method: action.method,
        body: "body" in action ? action.body : undefined,
        query: "query" in action ? action.query : undefined,
      }),
    onSuccess: (status) => client.setQueryData(settingsKeys.inbound, status),
    onSettled: () => invalidate(client, keys.setup, settingsKeys.forwarding),
  });
}

export function useForwarding() {
  return useQuery({
    queryKey: settingsKeys.forwarding,
    queryFn: ({ signal }) => api<ForwardingView>("/api/app/forwarding", { signal }),
  });
}

function useForwardingMutation<V, R>(fn: (vars: V) => Promise<R>) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSettled: () => invalidate(client, settingsKeys.forwarding),
  });
}

/** Cloudflare emails the address a link; rules using it wait for the click. */
export const useAddForwardAddress = () =>
  useForwardingMutation((address: string) =>
    api<ForwardAddress>("/api/app/forwarding/addresses", { method: "POST", body: { address } }),
  );

/** Pulls verification state (and addresses added by hand) from Cloudflare. */
export const useRefreshForwarding = () =>
  useForwardingMutation(() => api("/api/app/forwarding/refresh", { method: "POST" }));

export const useRemoveForwardAddress = () =>
  useForwardingMutation(({ id, cloudflare }: { id: string; cloudflare: boolean }) =>
    api(`/api/app/forwarding/addresses/${id}`, {
      method: "DELETE",
      query: { cloudflare: cloudflare || undefined },
    }),
  );

/** No domain_id and no mailbox_id: the rule covers the whole instance. */
export const useAddForwardRule = () =>
  useForwardingMutation((rule: { address_id: string; domain_id?: string; mailbox_id?: string }) =>
    api<ForwardRule>("/api/app/forwarding/rules", { method: "POST", body: rule }),
  );

export const useRemoveForwardRule = () =>
  useForwardingMutation((id: string) =>
    api(`/api/app/forwarding/rules/${id}`, { method: "DELETE" }),
  );

/** Renames or recolours a label, applied at once. */
export function useUpdateLabel() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({ id, ...input }: { id: string; name?: string; color?: string }) =>
      api<Label>(`/api/app/labels/${id}`, { method: "PATCH", body: input }),
    onMutate: async ({ id, ...input }) => {
      await client.cancelQueries({ queryKey: keys.labels });
      const before = client.getQueryData<Page<Label>>(keys.labels);
      if (before) {
        client.setQueryData(keys.labels, {
          ...before,
          data: before.data.map((l) => (l.id === id ? { ...l, ...input } : l)),
        });
      }
      return before;
    },
    onError: (_error, _vars, before) => before && client.setQueryData(keys.labels, before),
    onSettled: () => invalidate(client, keys.labels, keys.threads(), keys.thread()),
  });
}

export function useDeleteLabel() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => api(`/api/app/labels/${id}`, { method: "DELETE" }),
    onSettled: () =>
      invalidate(client, keys.labels, keys.threads(), keys.thread(), settingsKeys.filters),
  });
}

export function useFilters() {
  return useQuery({
    queryKey: settingsKeys.filters,
    queryFn: ({ signal }) => api<Page<Filter>>("/api/app/filters", { signal }),
    select: (page) => page.data,
  });
}

/** Creates a filter (no id) or replaces one; an edit shows at once. */
export function useSaveFilter() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({ id, input }: { id?: string; input: FilterInput }) =>
      id
        ? api<Filter>(`/api/app/filters/${id}`, { method: "PUT", body: input })
        : api<Filter>("/api/app/filters", { method: "POST", body: input }),
    onMutate: async ({ id, input }) => {
      if (!id) return undefined;
      await client.cancelQueries({ queryKey: settingsKeys.filters });
      const before = client.getQueryData<Page<Filter>>(settingsKeys.filters);
      if (before) {
        client.setQueryData(settingsKeys.filters, {
          ...before,
          data: before.data.map((f) => (f.id === id ? { ...f, ...input } : f)),
        });
      }
      return before;
    },
    onError: (_error, _vars, before) => before && client.setQueryData(settingsKeys.filters, before),
    onSettled: () => invalidate(client, settingsKeys.filters),
  });
}

export function useDeleteFilter() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => api(`/api/app/filters/${id}`, { method: "DELETE" }),
    onSettled: () => invalidate(client, settingsKeys.filters),
  });
}

/** The blocked list, newest first, paged; q matches part of the address. */
export function useSuppressions(q: string) {
  return useInfiniteQuery({
    queryKey: settingsKeys.suppressions(q),
    queryFn: ({ pageParam, signal }) =>
      api<Page<Suppression>>("/api/app/suppressions", {
        query: { q, cursor: pageParam, limit: PAGE_SIZE },
        signal,
      }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => (last.has_more ? (last.next_cursor ?? undefined) : undefined),
    placeholderData: (previous) => previous,
  });
}

export function useBlockAddress() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (input: { address: string; reason: string }) =>
      api<Suppression>("/api/app/suppressions", { method: "POST", body: input }),
    onSettled: () => invalidate(client, settingsKeys.suppressions()),
  });
}

export function useUnblockAddress() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => api(`/api/app/suppressions/${id}`, { method: "DELETE" }),
    onSettled: () => invalidate(client, settingsKeys.suppressions()),
  });
}

/** Senders whose new mail goes straight to Spam (Report spam adds them). */
export function useBlockedSenders() {
  return useQuery({
    queryKey: settingsKeys.blockedSenders,
    queryFn: ({ signal }) => api<Page<BlockedSender>>("/api/app/blocked-senders", { signal }),
  });
}

export function useUnblockSender() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (address: string) =>
      api(`/api/app/blocked-senders/${encodeURIComponent(address)}`, { method: "DELETE" }),
    onSettled: () => invalidate(client, settingsKeys.blockedSenders),
  });
}

export function usePush() {
  return useQuery({
    queryKey: settingsKeys.push,
    queryFn: ({ signal }) => api<PushState>("/api/app/push", { signal }),
  });
}

export function usePushSubscribe() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (sub: {
      endpoint: string;
      keys: { p256dh: string; auth: string };
      label: string;
    }) => api<void>("/api/app/push/subscribe", { method: "POST", body: sub }),
    onSettled: () => invalidate(client, settingsKeys.push),
  });
}

/** Forgets one browser, or every browser when passed `{ all: true }`. */
export function usePushUnsubscribe() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (target: string | { all: true }) =>
      api<void>("/api/app/push/unsubscribe", {
        method: "POST",
        body: typeof target === "string" ? { endpoint: target } : target,
      }),
    onSettled: () => invalidate(client, settingsKeys.push),
  });
}

export function usePushTest() {
  return useMutation({
    mutationFn: () => api<{ delivered: number }>("/api/app/push/test", { method: "POST" }),
  });
}

/** Sets the brand name and/or marks the setup wizard finished. */
export function useSaveSetup() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (patch: { brand_name?: string; completed?: boolean }) =>
      api<Setup>("/api/app/setup", { method: "PATCH", body: patch }),
    onSuccess: (setup) => client.setQueryData(keys.setup, setup),
  });
}

// ---- Writing mail --------------------------------------------------------

export function uploadFile(file: File, signal?: AbortSignal) {
  const form = new FormData();
  form.append("file", file);
  return api<Attachment>("/api/app/uploads", { method: "POST", body: form, signal });
}

export function useSend() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (mail: OutgoingMail) =>
      api<SendResult>("/api/app/send", { method: "POST", body: mail }),
    onSettled: (result) => refreshThreads(client, result ? [result.thread_id] : []),
  });
}

/** Calls back a send still inside its undo window: the mail is a draft again. */
export async function undoSend(id: string) {
  const draft = await api<Message>(`/api/app/emails/${id}/cancel`, { method: "POST" });
  refreshThreads(queryClient, [draft.thread_id]);
  return draft;
}

/** Creates (no draft_id) or replaces a draft. Quiet: no list refresh needed. */
export function saveDraft(mail: OutgoingMail) {
  return api<SendResult>("/api/app/drafts", { method: "POST", body: mail });
}

export function useDeleteDraft() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => api<void>(`/api/app/drafts/${id}`, { method: "DELETE" }),
    onSettled: () => refreshThreads(client, []),
  });
}

// ---- API keys, webhooks, logs, metrics, overview -------------------------

/** Domains for pickers (reach, webhook scope, metrics filter). */
export function useDomainRefs() {
  return useQuery({
    queryKey: ["domains", "refs"],
    queryFn: ({ signal }) =>
      api<{ data: DomainRef[] | null }>("/api/app/domains?light=true", { signal }),
    select: (res) => (res.data ?? []).map(({ id, name }) => ({ id, name })),
    staleTime: 5 * 60_000,
  });
}

export function useApiKeys() {
  return useQuery({
    queryKey: ["api-keys"],
    queryFn: ({ signal }) => api<ApiKeyList>("/api/app/api-keys", { signal }),
  });
}

/** Resolves to the key and its token, the only time the token is readable. */
export function useCreateApiKey() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (input: ApiKeyInput) =>
      api<{ key: ApiKey; token: string }>("/api/app/api-keys", { method: "POST", body: input }),
    onSettled: () => client.invalidateQueries({ queryKey: ["api-keys"] }),
  });
}

export function useRenameApiKey() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({ id, name }: { id: string; name: string }) =>
      api<ApiKey>(`/api/app/api-keys/${id}`, { method: "PATCH", body: { name } }),
    onSettled: () => client.invalidateQueries({ queryKey: ["api-keys"] }),
  });
}

export function useRevokeApiKey() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => api<void>(`/api/app/api-keys/${id}`, { method: "DELETE" }),
    onSettled: () => client.invalidateQueries({ queryKey: ["api-keys"] }),
  });
}

/** Removes a revoked key from the list for good. */
export function usePurgeApiKey() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (id: string) =>
      api<void>(`/api/app/api-keys/${id}?purge=true`, { method: "DELETE" }),
    onSettled: () => client.invalidateQueries({ queryKey: ["api-keys"] }),
  });
}

export function useWebhooks() {
  return useQuery({
    queryKey: ["webhooks"],
    queryFn: ({ signal }) =>
      api<{ data: Webhook[]; events: string[] }>("/api/app/webhooks", { signal }),
  });
}

/** Resolves to the endpoint with its secret, shown once. */
export function useCreateWebhook() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (input: WebhookInput) =>
      api<Webhook>("/api/app/webhooks", { method: "POST", body: input }),
    onSettled: () => client.invalidateQueries({ queryKey: ["webhooks"] }),
  });
}

/** With rotate_secret the reply carries the new secret, once. */
export function useUpdateWebhook() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: ({ id, patch }: { id: string; patch: WebhookPatch }) =>
      api<Webhook>(`/api/app/webhooks/${id}`, { method: "PATCH", body: patch }),
    onSettled: () => client.invalidateQueries({ queryKey: ["webhooks"] }),
  });
}

export function useDeleteWebhook() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => api(`/api/app/webhooks/${id}`, { method: "DELETE" }),
    onSettled: () => invalidate(client, ["webhooks"], ["webhook-deliveries"]),
  });
}

export function usePingWebhook() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (id: string) =>
      api<WebhookResult>(`/api/app/webhooks/${id}/ping`, { method: "POST" }),
    onSettled: () => {
      void client.invalidateQueries({ queryKey: ["webhooks"] });
      void client.invalidateQueries({ queryKey: ["webhook-deliveries"] });
    },
  });
}

export function useWebhookDeliveries(filter: DeliveryFilter) {
  return useInfiniteQuery({
    queryKey: ["webhook-deliveries", filter],
    queryFn: ({ pageParam, signal }) =>
      api<Page<WebhookDelivery>>("/api/app/webhooks/deliveries", {
        query: { ...filter, cursor: pageParam },
        signal,
      }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => (last.has_more ? (last.next_cursor ?? undefined) : undefined),
  });
}

export function useReplayDelivery() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (id: string) =>
      api<WebhookResult>(`/api/app/webhooks/deliveries/${id}/replay`, { method: "POST" }),
    onSettled: () => {
      void client.invalidateQueries({ queryKey: ["webhooks"] });
      void client.invalidateQueries({ queryKey: ["webhook-deliveries"] });
    },
  });
}

export function useLogs(filter: LogFilter) {
  return useInfiniteQuery({
    queryKey: ["logs", filter],
    queryFn: ({ pageParam, signal }) =>
      api<Page<LogRow>>("/api/app/logs", { query: { ...filter, cursor: pageParam }, signal }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => (last.has_more ? (last.next_cursor ?? undefined) : undefined),
    placeholderData: (previous) => previous,
  });
}

/** One message with its delivery events. */
export function useMessage(id: string | undefined) {
  return useQuery({
    queryKey: ["message", id],
    queryFn: ({ signal }) => api<MessageDetail>(`/api/app/messages/${id}`, { signal }),
    enabled: Boolean(id),
  });
}

/**
 * Leave a mailing list with one click (RFC 8058). The server marks every
 * message from that sender, so the open thread is fetched again.
 */
export function useUnsubscribe() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (message: Message) =>
      api<Message>(`/api/app/messages/${message.id}/unsubscribe`, { method: "POST" }),
    onSettled: (_data, _error, message) => invalidate(client, keys.thread(message.thread_id)),
  });
}

export function useMetrics(range: number, domainId?: string) {
  return useQuery({
    queryKey: ["metrics", range, domainId ?? ""],
    queryFn: ({ signal }) =>
      api<Metrics>("/api/app/metrics", { query: { range, domain_id: domainId }, signal }),
    placeholderData: (previous) => previous,
  });
}

export function useReporting() {
  return useQuery({
    queryKey: ["reporting"],
    queryFn: ({ signal }) => api<ReportingStatus>("/api/app/reporting", { signal }),
  });
}

/** Creates or repairs the whole reporting chain in AWS. */
export function useSetUpReporting() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: () => api<ReportingStatus>("/api/app/reporting/setup", { method: "POST" }),
    onSuccess: (status) => client.setQueryData(["reporting"], status),
  });
}

/** Chooses the optional SES events; required ones always stay on. */
export function useReportingEvents() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (types: string[]) =>
      api<ReportingStatus>("/api/app/reporting/events", { method: "PUT", body: { types } }),
    onSuccess: (status) => client.setQueryData(["reporting"], status),
  });
}

export function useOverview() {
  return useQuery({
    queryKey: ["overview"],
    queryFn: ({ signal }) => api<Overview>("/api/app/overview", { signal }),
  });
}

// ---- Live updates --------------------------------------------------------

/** Which cached queries an event makes stale. Exported for tests. */
export function staleKeys(event: LiveEvent): QueryKey[] {
  const out: QueryKey[] = [keys.threads(), keys.counts];
  const ids = event.data?.thread_ids ?? (event.data?.thread_id ? [event.data.thread_id] : []);
  if (event.type === "message.updated" && ids.length === 0) out.push(keys.thread());
  for (const id of ids) out.push(keys.thread(id));
  return out;
}

const RECONNECT_MS = 3_000;
const RECONNECT_MAX_MS = 60_000;

/**
 * Listens on /api/events (SSE) and refetches what each event touches. After
 * a dropped connection everything is refetched, since events may be missed.
 * The browser retries a dropped stream itself, but gives up for good on a
 * non-200 answer (a restart, a 502); then we open a new one after a pause.
 */
export function useLiveUpdates(enabled: boolean) {
  const client = useQueryClient();
  useEffect(() => {
    if (!enabled) return;
    let source: EventSource;
    let timer: ReturnType<typeof setTimeout> | undefined;
    let delay = RECONNECT_MS;
    let dropped = false;
    const connect = () => {
      source = new EventSource("/api/events");
      source.onopen = () => {
        if (dropped) void client.invalidateQueries();
        dropped = false;
        delay = RECONNECT_MS;
      };
      source.onerror = () => {
        dropped = true;
        if (source.readyState !== EventSource.CLOSED) return;
        timer = setTimeout(connect, delay);
        delay = Math.min(delay * 2, RECONNECT_MAX_MS);
      };
      source.onmessage = (message) => {
        let event: LiveEvent;
        try {
          event = JSON.parse(message.data);
        } catch {
          return;
        }
        for (const queryKey of staleKeys(event)) void client.invalidateQueries({ queryKey });
      };
    };
    connect();
    return () => {
      clearTimeout(timer);
      source.close();
    };
  }, [enabled, client]);
}
