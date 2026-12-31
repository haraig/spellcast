// What the "Set API key" window shows, without the DOM (unit-tested).

// Match KeyProvider, KeyStatePayload and KeyResultPayload in internal/ui/apikey.go.
export interface KeyProvider {
  name: string;
  type: string;
  baseURL: string;
  source: string;
  keyRequired: boolean;
}
export interface StatePayload {
  providers: KeyProvider[];
  selected: string;
  store: string;
}
export interface ResultPayload {
  provider: string;
  saved: boolean;
  verified: boolean;
  message: string;
}

/** The line below the name: the kind of API and the address, if it is not the official one. */
export function providerInfo(p: KeyProvider): string {
  const api = p.type === "openai" ? "OpenAI-compatible API" : "Anthropic API";
  return p.baseURL ? `${api}: ${p.baseURL}` : api;
}

/** The line that says where a saved key goes. */
export function storeInfo(store: string): string {
  return `Stored in the ${store} (name: spellcast). It is never written to the config file or the log.`;
}

export function placeholder(p: KeyProvider): string {
  return p.type === "anthropic" ? "sk-ant-…" : "";
}

/** The line that says which key is in use. */
export function currentKey(p: KeyProvider): string {
  if (p.source) {
    return `Current key: ${p.source}.`;
  }
  return p.keyRequired ? "No key set yet." : "No key needed for a local server.";
}

/** The providers after a save: only the saved one changes. */
export function afterSave(providers: KeyProvider[], result: ResultPayload): KeyProvider[] {
  return providers.map((p) =>
    result.saved && p.name === result.provider ? { ...p, source: "credential store" } : p,
  );
}

/** The style of the result message. */
export function resultKind(result: ResultPayload): "" | "ok" | "error" {
  if (!result.saved) {
    return "error";
  }
  return result.verified ? "ok" : "";
}
