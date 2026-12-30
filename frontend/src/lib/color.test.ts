import { describe, expect, test } from "bun:test";
import { hsvToHex, hsvToRgb, parseHexToRgb, resolveCssColorToRgb, rgbToHex, rgbToHsv } from "@/lib/color";

describe("color utilities", () => {
  test("parseHexToRgb parses 3-digit and 6-digit hex with trimming and case insensitivity", () => {
    expect(parseHexToRgb("#4d908e")).toEqual({ r: 77, g: 144, b: 142 });
    expect(parseHexToRgb("  #E07A5F ")).toEqual({ r: 224, g: 122, b: 95 });
    expect(parseHexToRgb("#abc")).toEqual({ r: 170, g: 187, b: 204 });
    expect(parseHexToRgb("#000")).toEqual({ r: 0, g: 0, b: 0 });
    expect(parseHexToRgb("#FFF")).toEqual({ r: 255, g: 255, b: 255 });
  });

  test("parseHexToRgb rejects invalid hex strings", () => {
    for (const bad of ["", "#12", "#12345", "#1234567", "#GGGGGG", "4D908E"]) {
      expect(parseHexToRgb(bad)).toBeNull();
    }
  });

  test("rgbToHex pads leading zeros and clamps out-of-range or fractional channels", () => {
    expect(rgbToHex({ r: 0, g: 5, b: 15 })).toBe("#00050F");
    expect(rgbToHex({ r: -10, g: 300, b: 127.6 })).toBe("#00FF80");
    expect(rgbToHex({ r: 77, g: 144, b: 142 })).toBe("#4D908E");
  });

  test("rgbToHsv and hsvToRgb convert primaries and achromatic colors accurately", () => {
    const cases = [
      { hex: "#FF0000", rgb: { r: 255, g: 0, b: 0 }, hsv: { h: 0, s: 100, v: 100 } },
      { hex: "#FFFF00", rgb: { r: 255, g: 255, b: 0 }, hsv: { h: 60, s: 100, v: 100 } },
      { hex: "#00FF00", rgb: { r: 0, g: 255, b: 0 }, hsv: { h: 120, s: 100, v: 100 } },
      { hex: "#00FFFF", rgb: { r: 0, g: 255, b: 255 }, hsv: { h: 180, s: 100, v: 100 } },
      { hex: "#0000FF", rgb: { r: 0, g: 0, b: 255 }, hsv: { h: 240, s: 100, v: 100 } },
      { hex: "#FF00FF", rgb: { r: 255, g: 0, b: 255 }, hsv: { h: 300, s: 100, v: 100 } },
      { hex: "#000000", rgb: { r: 0, g: 0, b: 0 }, hsv: { h: 0, s: 0, v: 0 } },
      { hex: "#FFFFFF", rgb: { r: 255, g: 255, b: 255 }, hsv: { h: 0, s: 0, v: 100 } }
    ];

    for (const item of cases) {
      expect(rgbToHsv(item.rgb)).toEqual(item.hsv);
      expect(hsvToRgb(item.hsv)).toEqual(item.rgb);
      expect(hsvToHex(item.hsv)).toBe(item.hex);
    }

    const midGray = rgbToHsv({ r: 128, g: 128, b: 128 });
    expect(midGray.h).toBe(0);
    expect(midGray.s).toBe(0);
    expect(midGray.v).toBeCloseTo((128 / 255) * 100, 5);
    expect(hsvToHex(midGray)).toBe("#808080");
  });

  test("round-trips arbitrary category colors and wraps hue cleanly", () => {
    for (const hex of ["#4D908E", "#E07A5F"]) {
      const rgb = parseHexToRgb(hex)!;
      expect(hsvToHex(rgbToHsv(rgb))).toBe(hex);
    }

    expect(hsvToHex({ h: 360, s: 100, v: 100 })).toBe("#FF0000");
    expect(hsvToHex({ h: -60, s: 100, v: 100 })).toBe("#FF00FF");
    expect(resolveCssColorToRgb(" #4d908e ")).toEqual({ r: 77, g: 144, b: 142 });
  });
});
