import { describe, expect, it } from "vitest";
import { match } from "./palette.svelte";

describe("match", () => {
  it("verlangt alle Wörter und bevorzugt Wortanfänge", () => {
    expect(match({ label: "Insert Table" }, "tab ins")).toBeGreaterThan(0);
    expect(match({ label: "Insert Table" }, "tab xyz")).toBe(0);
    expect(match({ label: "Insert Table" }, "")).toBe(1);
    const start = match({ label: "Check conformance" }, "conf");
    const inner = match({ label: "PDF/A-3b reconformance" }, "conf");
    expect(start).toBeGreaterThan(inner);
  });
  it("sucht auch im Hinweis, etwa der ID", () => {
    expect(match({ label: "Subform", hint: "adressfenster" }, "adress")).toBeGreaterThan(0);
  });
});
