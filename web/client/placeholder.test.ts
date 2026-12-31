import assert from "node:assert/strict";
import { test } from "node:test";

import { placeholderGreeting } from "./placeholder.ts";

void test("placeholderGreeting greets a name", () => {
  assert.equal(placeholderGreeting("Ada"), "hello, Ada");
});
