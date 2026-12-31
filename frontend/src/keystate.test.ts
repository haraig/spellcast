import { test } from "node:test";
import assert from "node:assert/strict";
import { afterSave, currentKey, placeholder, providerInfo, resultKind, storeInfo } from "./keystate.ts";

const claude = { name: "anthropic", type: "anthropic", baseURL: "", source: "MY_KEY", keyRequired: true };
const work = { name: "work", type: "openai", baseURL: "https://example.com/v1", source: "", keyRequired: true };

test("providerInfo names the API and an address from the config", () => {
  assert.equal(providerInfo(claude), "Anthropic API");
  assert.equal(providerInfo(work), "OpenAI-compatible API: https://example.com/v1");
});

test("only Anthropic keys have a known form", () => {
  assert.match(placeholder(claude), /^sk-ant-/);
  assert.equal(placeholder(work), "");
});

test("currentKey names the source, a missing key and a local server", () => {
  assert.equal(currentKey(claude), "Current key: MY_KEY.");
  assert.equal(currentKey(work), "No key set yet.");
  assert.equal(currentKey({ ...work, keyRequired: false }), "No key needed for a local server.");
});

test("a save changes only the saved provider", () => {
  const result = { provider: "work", saved: true, verified: false, message: "" };
  assert.deepEqual(afterSave([claude, work], result), [claude, { ...work, source: "credential store" }]);
  assert.deepEqual(afterSave([claude, work], { ...result, saved: false }), [claude, work]);
});

test("resultKind tells saved, saved but not verified, and not saved apart", () => {
  const result = { provider: "work", saved: true, verified: true, message: "" };
  assert.equal(resultKind(result), "ok");
  assert.equal(resultKind({ ...result, verified: false }), "");
  assert.equal(resultKind({ ...result, saved: false, verified: false }), "error");
});

test("storeInfo names the credential store of the system", () => {
  assert.equal(
    storeInfo("Windows Credential Manager"),
    "Stored in the Windows Credential Manager (name: spellcast). It is never written to the config file or the log.",
  );
});
