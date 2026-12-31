import { test } from "node:test";
import assert from "node:assert/strict";
import { shortcut } from "./os.ts";

test("shortcut names the modifier of the system", () => {
  assert.equal(shortcut("D", false), "Ctrl+D");
  assert.equal(shortcut("Enter", true), "Cmd+Enter");
});
