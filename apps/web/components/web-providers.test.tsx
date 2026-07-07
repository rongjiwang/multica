import { describe, expect, it } from "vitest";
import { isNoAuthWorkbenchPath } from "./web-providers";

describe("isNoAuthWorkbenchPath", () => {
  it("only bypasses app auth providers for the local workbench route", () => {
    expect(isNoAuthWorkbenchPath("/workbench")).toBe(true);
    expect(isNoAuthWorkbenchPath("/workbench/")).toBe(true);
    expect(isNoAuthWorkbenchPath("/workbench/details")).toBe(true);
    expect(isNoAuthWorkbenchPath("/login")).toBe(false);
    expect(isNoAuthWorkbenchPath("/acme/issues")).toBe(false);
  });
});
