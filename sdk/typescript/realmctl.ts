// Server-side, Node 24+. No runtime dependencies. The schema is generated
// from the OpenAPI document embedded in the realmctl binary.
import { createHash, createHmac, randomBytes, timingSafeEqual } from "node:crypto";
import type { components } from "./schema.d.ts";

export type Schemas = components["schemas"];
export type RuleInput = Schemas["RuleInput"];
export type Change = Schemas["RuleEdit"];
export type Receipt = Schemas["Receipt"];
export type PathInput = Schemas["PathInput"];
export type PathIntent = Schemas["PathIntent"];
export type Intent = Schemas["Intent"];
export type Job = Schemas["Job"];
export type Preview = Versioned<Schemas["PlanPreview"]>;
export type Page = { limit?: number; offset?: number };
export type Delta = Page & { since?: string };
export type Versioned<T> = { data: T; etag: string };
type Detail = Partial<Schemas["Problem"]> & { error?: string };

export const local = "http://127.0.0.1:8687";
export class Problem extends Error {
  status: number;
  detail: Detail;
  retryAfter?: number;
  constructor(status: number, detail: Detail, retryAfter?: number) {
    super(`HTTP ${status} ${detail.code || detail.error || "invalid_response"}`);
    this.status = status;
    this.retryAfter = retryAfter;
    this.detail = detail;
  }
}

function serverOrigin(value: string) {
  const url = new URL(value);
  if (
    url.username ||
    url.password ||
    url.pathname !== "/" ||
    url.search ||
    url.hash ||
    !(
      url.protocol === "https:" ||
      (url.protocol === "http:" && ["127.0.0.1", "[::1]"].includes(url.hostname))
    )
  )
    throw Error("Expected an HTTPS origin or literal loopback HTTP");
  return url.origin;
}
function id(value: string) {
  if (!/^[A-Za-z0-9_-]{1,64}$/.test(value)) throw Error("Invalid resource ID");
  return value;
}
function query({ limit = 25, offset = 0, since }: Delta) {
  if (!Number.isInteger(limit) || limit < 1 || limit > 100 ||
      !Number.isInteger(offset) || offset < 0 || offset > 10000000)
    throw Error("Expected limit 1..100 and a nonnegative offset");
  const fields = new URLSearchParams({ limit: String(limit), offset: String(offset) });
  if (since !== undefined) fields.set("since", since);
  return "?" + fields.toString();
}
async function checked(url: string, options: RequestInit) {
  const r = await fetch(url, {
    ...options,
    redirect: "error",
    signal: options.signal ?? AbortSignal.timeout(70000),
  });
  if (!r.ok) {
    const after = r.headers.get("Retry-After") || "";
    throw new Problem(r.status, (await r.json().catch(() => ({}))) as Detail,
      /^[0-9]{1,8}$/.test(after) ? Number(after) : undefined);
  }
  return r;
}

export class Realmctl {
  #base: string;
  #token: string;
  constructor(token: string, origin = local) {
    if (!/^(rci|rca)_[a-zA-Z0-9_-]{43}$/.test(token))
      throw Error("Expected an application key or an OAuth access token");
    this.#base = serverOrigin(origin) + "/api/v1";
    this.#token = token;
  }
  async #json<T>(
    path: string,
    method = "GET",
    payload?: unknown,
    etag?: string,
    key?: string,
    preview?: string,
    mode?: "check" | "cancel",
  ): Promise<Versioned<T>> {
    const headers: Record<string, string> = { Authorization: "Bearer " + this.#token };
    if (payload !== undefined) headers["Content-Type"] = "application/json";
    if (method !== "GET" && mode !== "check") {
      if (!etag) throw Error("Keep the original strong ETag");
      headers["If-Match"] = etag;
      if (!path.endsWith("/preview") && mode !== "cancel") {
        if (!key) throw Error("Supply an idempotency key");
        headers["Idempotency-Key"] = key;
      }
    }
    if (preview) headers["X-Preview-ID"] = preview;
    const res = await checked(this.#base + path, { method, headers, body: JSON.stringify(payload) });
    return { data: (await res.json()) as T, etag: res.headers.get("ETag") || "" };
  }
  async capabilities() {
    return (await this.#json<Schemas["Capabilities"]>("/capabilities")).data;
  }
  async servers() {
    return (await this.#json<Schemas["Servers"]>("/servers")).data.items;
  }
  async alerts() {
    return (await this.#json<Schemas["Alerts"]>("/alerts")).data.items;
  }
  async metrics(server: string) {
    return (await this.#json<Schemas["Metrics"]>("/servers/" + id(server) + "/metrics")).data;
  }
  async operation(operation: string) {
    return (await this.#json<Schemas["Operation"]>("/operations/" + id(operation))).data;
  }
  rules(server: string) {
    return this.#json<Schemas["Rules"]>("/servers/" + id(server) + "/rules");
  }
  rule(server: string, rule: string) {
    return this.#json<Schemas["Rule"]>("/servers/" + id(server) + "/rules/" + id(rule));
  }
  async create(server: string, input: RuleInput, etag: string, key: string) {
    return (await this.#json<Receipt>("/servers/" + id(server) + "/rules", "POST", input, etag, key)).data;
  }
  async update(server: string, rule: string, input: RuleInput, etag: string, key: string) {
    return (
      await this.#json<Receipt>("/servers/" + id(server) + "/rules/" + id(rule), "PUT", input, etag, key)
    ).data;
  }
  async toggle(server: string, rule: string, enabled: boolean, etag: string, key: string) {
    return (
      await this.#json<Receipt>(
        "/servers/" + id(server) + "/rules/" + id(rule),
        "PATCH",
        { enabled },
        etag,
        key,
      )
    ).data;
  }
  async delete(server: string, rule: string, etag: string, key: string) {
    return (
      await this.#json<Receipt>(
        "/servers/" + id(server) + "/rules/" + id(rule),
        "DELETE",
        undefined,
        etag,
        key,
      )
    ).data;
  }
  async preview(server: string, changes: Change[], etag: string) {
    return (
      await this.#json<Schemas["Preview"]>(
        "/servers/" + id(server) + "/changes/preview",
        "POST",
        { changes },
        etag,
      )
    ).data;
  }
  async commit(server: string, changes: Change[], etag: string, key: string, previewID: string) {
    return (
      await this.#json<Receipt>(
        "/servers/" + id(server) + "/changes",
        "POST",
        { changes },
        etag,
        key,
        previewID,
      )
    ).data;
  }

  async serverPage(page: Page = {}) {
    return (await this.#json<Schemas["Servers"]>("/servers" + query(page))).data;
  }
  async server(server: string) {
    return (await this.#json<Schemas["ServerDetail"]>("/servers/" + id(server))).data;
  }
  async permissions(server: string) {
    return (await this.#json<Schemas["ServerPermissions"]>("/servers/" + id(server) + "/permissions")).data;
  }
  async ports(server: string) {
    return (await this.#json<Schemas["PortPool"]>("/servers/" + id(server) + "/ports")).data;
  }
  async checkPorts(server: string, input: Schemas["PortQuery"]) {
    return (await this.#check<Schemas["PortChecks"]>("/servers/" + id(server) + "/ports", input)).data;
  }
  rulePage(server: string, page: Page = {}) {
    return this.#json<Schemas["Rules"]>("/servers/" + id(server) + "/rules" + query(page));
  }
  async usage() {
    return (await this.#json<Schemas["Usage"]>("/usage")).data;
  }
  async events(page: Delta = {}) {
    return (await this.#json<Schemas["Events"]>("/events" + query(page))).data;
  }
  async paths(page: Delta = {}) {
    return (await this.#json<Schemas["Paths"]>("/paths" + query(page))).data;
  }
  path(pathID: string) {
    return this.#json<Schemas["Path"]>("/paths/" + id(pathID));
  }
  async health(page: Delta = {}) {
    return (await this.#json<Schemas["HealthPage"]>("/paths/health" + query(page))).data;
  }
  async pathHealth(pathID: string) {
    return (await this.#json<Schemas["Health"]>("/paths/" + id(pathID) + "/health")).data;
  }
  async checkPath(pathID: string) {
    return (await this.#check<Schemas["Queued"]>("/paths/" + id(pathID) + "/check")).data;
  }
  async checkPaths(pathIDs: string[]) {
    return (await this.#check<Schemas["Queued"]>("/paths/check", { path_ids: pathIDs })).data;
  }
  async testPoints(page: Page = {}) {
    return (await this.#json<Schemas["TestPoints"]>("/test-points" + query(page))).data;
  }
  async proposals(page: Delta = {}) {
    return (await this.#json<Schemas["Proposals"]>("/proposals" + query(page))).data;
  }
  proposal(proposalID: string) {
    return this.#json<Job>("/proposals/" + id(proposalID));
  }
  async cancelProposal(proposalID: string, etag: string) {
    return (await this.#json<Job>("/proposals/" + id(proposalID) + "/cancel", "POST", undefined, etag, undefined, undefined, "cancel")).data;
  }
  #check<T>(path: string, input?: unknown) {
    return this.#json<T>(path, "POST", input, undefined, undefined, undefined, "check");
  }
  previewIntent(intent: Intent) {
    return this.#check<Schemas["PlanPreview"]>("/changes/preview", intent);
  }
  previewPaths(intent: PathIntent) {
    return this.#check<Schemas["PlanPreview"]>("/paths/preview", intent);
  }
  previewProposal(intent: Intent) {
    return this.#check<Schemas["PlanPreview"]>("/proposals/preview", intent);
  }
  async #submit(path: string, method: string, data: unknown, plan: Preview, key: string) {
    if (!plan.data.preview_id || plan.etag !== '"' + plan.data.preview_id + '"')
      throw Error("Expected the original plan and its strong ETag");
    if (path !== "/proposals" && !plan.data.can_execute)
      throw Error("This plan requires an explicit proposal");
    return (await this.#json<Job>(path, method, data, plan.etag, key, plan.data.preview_id)).data;
  }
  submitIntent(intent: Intent, plan: Preview, key: string) {
    return this.#submit("/changes", "POST", intent, plan, key);
  }
  submitPaths(intent: PathIntent, plan: Preview, key: string) {
    return this.#submit("/paths", "POST", intent, plan, key);
  }
  updatePath(pathID: string, spec: PathInput, plan: Preview, key: string) {
    return this.#submit("/paths/" + id(pathID), "PUT", spec, plan, key);
  }
  deletePath(pathID: string, plan: Preview, key: string) {
    return this.#submit("/paths/" + id(pathID), "DELETE", undefined, plan, key);
  }
  submitProposal(intent: Intent, plan: Preview, key: string) {
    return this.#submit("/proposals", "POST", intent, plan, key);
  }

  // One bounded subscription. Reconnect with backoff once the server ends it.
  async *snapshots(signal?: AbortSignal): AsyncGenerator<Schemas["Snapshot"]> {
    const res = await checked(this.#base + "/stream", {
      headers: { Authorization: "Bearer " + this.#token },
      signal,
    });
    if (!res.body || !res.headers.get("content-type")?.startsWith("text/event-stream"))
      throw Error("Unexpected response");
    const reader = res.body.getReader(),
      decoder = new TextDecoder();
    let buffer = "";
    try {
      for (;;) {
        const { value, done } = await reader.read();
        if (done) return;
        buffer += decoder.decode(value, { stream: true });
        for (let i = buffer.indexOf("\n\n"); i >= 0; i = buffer.indexOf("\n\n")) {
          const frame = buffer.slice(0, i);
          buffer = buffer.slice(i + 2);
          if (frame.startsWith("event: snapshot\ndata: "))
            yield JSON.parse(frame.slice(frame.indexOf("data: ") + 6));
        }
      }
    } finally {
      await reader.cancel();
    }
  }
}

export class OAuth {
  #origin: string;
  #redirect: string;
  #client: string;
  #auth: string;
  constructor(clientID: string, secret: string, redirect: string, origin = local) {
    this.#origin = serverOrigin(origin);
    this.#client = id(clientID);
    this.#redirect = redirect;
    this.#auth = "Basic " + Buffer.from(clientID + ":" + secret).toString("base64");
  }
  authorize(scopes: Schemas["Scope"][]) {
    const state = randomBytes(32).toString("base64url"),
      verifier = randomBytes(48).toString("base64url");
    const challenge = createHash("sha256").update(verifier).digest("base64url");
    const args = new URLSearchParams({
      client_id: this.#client,
      response_type: "code",
      redirect_uri: this.#redirect,
      state,
      scope: scopes.join(" "),
      code_challenge_method: "S256",
      code_challenge: challenge,
      resource: this.#origin + "/api/v1",
    });
    return { url: this.#origin + "/oauth/authorize?" + args, state, verifier };
  }
  async #form<T>(endpoint: string, value: Record<string, string>): Promise<T> {
    const res = await checked(this.#origin + "/oauth/" + endpoint, {
      method: "POST",
      headers: { Authorization: this.#auth },
      body: new URLSearchParams(value),
    });
    return endpoint === "revoke" ? (undefined as T) : ((await res.json()) as T);
  }
  exchange(callback: string, state: string, verifier: string) {
    const u = new URL(callback),
      q = u.searchParams;
    if (
      !state ||
      u.hash ||
      callback.split("?")[0] !== this.#redirect ||
      q.get("iss") !== this.#origin ||
      q.get("state") !== state ||
      !q.get("code") ||
      ["iss", "code", "state"].some((k) => q.getAll(k).length !== 1)
    )
      throw Error("Invalid callback or declined grant");
    return this.#form<Schemas["Token"]>("token", {
      grant_type: "authorization_code",
      code: q.get("code")!,
      redirect_uri: this.#redirect,
      code_verifier: verifier,
    });
  }
  refresh(token: string) {
    return this.#form<Schemas["Token"]>("token", { grant_type: "refresh_token", refresh_token: token });
  }
  revoke(token: string) {
    return this.#form<void>("revoke", { token });
  }
  device(scopes: Schemas["Scope"][]) {
    return this.#form<Schemas["Device"]>("device_authorization", { scope: scopes.join(" ") });
  }
  poll(deviceCode: string) {
    return this.#form<Schemas["Token"]>("token", {
      grant_type: "urn:ietf:params:oauth:grant-type:device_code",
      device_code: deviceCode,
    });
  }
}

function sign(secret: string, prefix: string, raw: Uint8Array) {
  return "sha256=" + createHmac("sha256", secret).update(prefix).update(raw).digest("hex");
}
// Persist delivery IDs in your application before acknowledging a delivery.
export function verifyDelivery(secret: string, headers: Headers, raw: Uint8Array, maxAge = 300) {
  const ts = headers.get("X-Realmctl-Timestamp") || "",
    key = headers.get("X-Realmctl-Delivery") || "";
  if (
    !/^[0-9]+$/.test(ts) ||
    !/^[0-9a-f]{32}$/.test(key) ||
    Math.abs(Date.now() / 1000 - Number(ts)) > maxAge
  )
    throw Error("Invalid or expired delivery");
  const expected = Buffer.from(sign(secret, ts + "." + key + ".", raw)),
    actual = Buffer.from(headers.get("X-Realmctl-Signature") || "");
  if (expected.length !== actual.length || !timingSafeEqual(expected, actual))
    throw Error("Invalid signature");
  const result = JSON.parse(Buffer.from(raw).toString()) as Schemas["Event"] | Schemas["ConnectorPoll"];
  if (("nonce" in result ? result.nonce : result.id) !== key) throw Error("Unexpected delivery ID");
  return result;
}
export function connectorResponse(secret: string, nonce: string, job: Schemas["ConnectorAction"]) {
  const body = Buffer.from(JSON.stringify(job));
  return { body, signature: sign(secret, "reply." + nonce + ".", body) };
}
