import { describe, expect, test } from "bun:test";
import {
  findUnchangedPrefix,
  isIncreasingNumeric,
  parseComparableNumeric,
  sampleSpringFrames,
  splitNumericGlyphs
} from "./number-roll";

describe("number-roll", () => {
  test("splitNumericGlyphs classifies digits, symbols, and trailing units", () => {
    expect(splitNumericGlyphs("¥12,345.67").map((p) => p.key)).toEqual([
      "symbol:0:¥",
      "digit:1",
      "digit:2",
      "symbol:3:,",
      "digit:4",
      "digit:5",
      "digit:6",
      "symbol:7:.",
      "digit:8",
      "digit:9"
    ]);

    expect(splitNumericGlyphs("45.2%")).toEqual([
      { char: "4", numeric: true, key: "digit:0" },
      { char: "5", numeric: true, key: "digit:1" },
      { char: ".", numeric: false, key: "symbol:2:." },
      { char: "2", numeric: true, key: "digit:3" },
      { char: "%", numeric: false, key: "unit:1:%" }
    ]);

    expect(splitNumericGlyphs("-¥88.00").map((p) => p.numeric)).toEqual([
      false,
      false,
      true,
      true,
      false,
      true,
      true
    ]);

    expect(splitNumericGlyphs("0")).toEqual([{ char: "0", numeric: true, key: "digit:0" }]);
    expect(splitNumericGlyphs("")).toEqual([]);
  });

  test("findUnchangedPrefix keeps static prefixes anchored and handles length changes", () => {
    const a = splitNumericGlyphs("¥12,300.00");
    const b = splitNumericGlyphs("¥12,890.00");
    expect(findUnchangedPrefix(a, b)).toBe(4);

    const c = splitNumericGlyphs("¥999.00");
    const d = splitNumericGlyphs("¥1,000.00");
    expect(findUnchangedPrefix(c, d)).toBe(1);

    expect(findUnchangedPrefix(a, a)).toBe(a.length);
  });

  test("isIncreasingNumeric compares currencies, negatives, unicode minus, and percentages", () => {
    expect(parseComparableNumeric("−¥1,234.56")).toBe(-1234.56);
    expect(parseComparableNumeric("—")).toBeNull();

    expect(isIncreasingNumeric("¥100.00", "¥250.50")).toBe(true);
    expect(isIncreasingNumeric("¥250.50", "¥100.00")).toBe(false);
    expect(isIncreasingNumeric("-¥120.00", "-¥50.00")).toBe(true);
    expect(isIncreasingNumeric("-¥50.00", "−¥120.00")).toBe(false);
    expect(isIncreasingNumeric("12.4%", "28.9%")).toBe(true);
    expect(isIncreasingNumeric("28.9%", "12.4%")).toBe(false);
    expect(isIncreasingNumeric("—", "¥10.00")).toBe(true);
  });

  test("sampleSpringFrames starts at 0, settles cleanly at 1, and flips direction", () => {
    const inUp = sampleSpringFrames({ outgoing: false, numeric: true, direction: 1 });
    const inDown = sampleSpringFrames({ outgoing: false, numeric: true, direction: -1 });
    const outUp = sampleSpringFrames({ outgoing: true, numeric: true, direction: 1 });

    expect(inUp[0].offset).toBe(0);
    expect(inUp.at(-1)).toEqual({
      offset: 1,
      transform: "translateY(0em) scale(1)",
      opacity: 1,
      filter: "blur(0px)"
    });

    expect(outUp[0].offset).toBe(0);
    expect(outUp[0].opacity).toBe(1);
    expect(outUp.at(-1)?.offset).toBe(1);
    expect(outUp.at(-1)?.opacity).toBe(0);

    expect(inUp[0].transform).toContain("translateY(0.5800em)");
    expect(inDown[0].transform).toContain("translateY(-0.5800em)");
  });
});
