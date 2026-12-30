import { describe, expect, it } from "bun:test";
import {
  checkBadgeVariant,
  closureBadgeVariant,
  formatCashbackRatePct,
  formatQty,
  formatSignedPct
} from "@/components/kakeibo/offramp/formatters";

describe("offramp status badge variants", () => {
  it("maps structured closure status codes deterministically", () => {
    expect(closureBadgeVariant("closed")).toBe("success");
    expect(closureBadgeVariant("partial")).toBe("info");
    expect(closureBadgeVariant("in_transit")).toBe("warning");
    expect(closureBadgeVariant("not_arrived")).toBe("warning");
    expect(closureBadgeVariant("over_allocated")).toBe("destructive");
    expect(closureBadgeVariant("not_started")).toBe("secondary");
    expect(closureBadgeVariant("void")).toBe("secondary");
    expect(closureBadgeVariant(undefined)).toBe("secondary");
  });

  it("maps structured check status codes deterministically", () => {
    expect(checkBadgeVariant("ok")).toBe("success");
    expect(checkBadgeVariant("")).toBe("success");
    expect(checkBadgeVariant("planned_unexecuted")).toBe("secondary");
    expect(checkBadgeVariant("excluded")).toBe("secondary");
    expect(checkBadgeVariant("void")).toBe("secondary");
    expect(checkBadgeVariant("pending_audit")).toBe("warning");
    expect(checkBadgeVariant("planned_has_arrival")).toBe("warning");
    expect(checkBadgeVariant("in_transit")).toBe("warning");
    expect(checkBadgeVariant("error")).toBe("destructive");
  });
});

describe("offramp numeric formatters", () => {
  it("formats quantities, cashback percentages, and signed ratios", () => {
    expect(formatQty("1234.5", 4, 2)).toBe("1,234.50");
    expect(formatQty("1234.56789", 3, 2)).toBe("1,234.567");
    expect(formatCashbackRatePct("0.015000")).toBe("1.50%");
    expect(formatSignedPct("-1.82")).toBe("-1.82%");
    expect(formatSignedPct("2.34")).toBe("+2.34%");
    expect(formatSignedPct("0.00")).toBe("0.00%");
  });
});
