export interface NumericGlyphPart {
  key: string;
  char: string;
  numeric: boolean;
}

export interface SpringKeyframe extends Keyframe {
  offset: number;
  transform: string;
  opacity: number;
  filter: string;
}

export function splitNumericGlyphs(text: string): NumericGlyphPart[] {
  const chars = Array.from(text);
  let unit = chars.length;
  while (unit > 0 && !/[0-9]/.test(chars[unit - 1])) unit--;
  if (unit === 0) unit = chars.length;

  return chars.map((char, index) => {
    const numeric = /[0-9]/.test(char);
    if (index >= unit) {
      return { char, numeric, key: `unit:${chars.length - index}:${char}` };
    }
    return { char, numeric, key: numeric ? `digit:${index}` : `symbol:${index}:${char}` };
  });
}

export function findUnchangedPrefix(before: NumericGlyphPart[], after: NumericGlyphPart[]): number {
  const limit = Math.min(before.length, after.length);
  let index = 0;
  while (index < limit && before[index].char === after[index].char) {
    index++;
  }
  return index;
}

export function parseComparableNumeric(text: string): number | null {
  const cleaned = text
    .replace(/\u2212/g, "-")
    .replace(/[\s,\u00a0]/g, "")
    .replace(/[¥￥$€£%]/g, "");
  if (!cleaned || cleaned === "-" || cleaned === "+") return null;
  const parsed = Number(cleaned);
  return Number.isFinite(parsed) ? parsed : null;
}

export function isIncreasingNumeric(fromText: string, toText: string): boolean {
  const from = parseComparableNumeric(fromText);
  const to = parseComparableNumeric(toText);
  if (from === null || to === null) return true;
  return to >= from;
}

export function springResponse(seconds: number, damping: number, period: number): number {
  const w = (2 * Math.PI) / period;
  if (damping >= 1) {
    return 1 - (1 + w * seconds) * Math.exp(-w * seconds);
  }
  const wd = w * Math.sqrt(1 - damping * damping);
  return (
    1 -
    Math.exp(-damping * w * seconds) *
      (Math.cos(wd * seconds) + ((damping * w) / wd) * Math.sin(wd * seconds))
  );
}

const FRAME_DURATION_SECONDS = 0.52;
const SAMPLE_STEPS = 24;
const TRAVEL_EM = 0.58;
const MAX_BLUR_EM = 0.09;

const steadyFrameCache = new Map<string, SpringKeyframe[]>();

export function sampleSpringFrames(options: {
  outgoing: boolean;
  numeric: boolean;
  direction: 1 | -1;
}): SpringKeyframe[] {
  const { outgoing, numeric, direction } = options;
  const cacheKey = `${outgoing}:${numeric}:${direction}`;
  const cached = steadyFrameCache.get(cacheKey);
  if (cached) return cached;

  const frames: SpringKeyframe[] = [];
  for (let i = 0; i <= SAMPLE_STEPS; i++) {
    const offset = i / SAMPLE_STEPS;
    const isEnd = i === SAMPLE_STEPS;
    const seconds = offset * FRAME_DURATION_SECONDS;

    const pos = isEnd ? 1 : springResponse(seconds, 0.68, 0.32);
    const body = isEnd ? 1 : springResponse(seconds, 1, 0.24);
    const travel = direction * TRAVEL_EM;

    const y = outgoing ? -travel * pos : travel * (1 - pos);
    const scale = numeric
      ? outgoing
        ? 1 - 0.22 * body
        : 0.78 + 0.22 * body
      : 1;
    const opacity = outgoing ? Math.max(0, 1 - body) : Math.min(1, Math.max(0, body));
    const blur = isEnd
      ? outgoing
        ? MAX_BLUR_EM
        : 0
      : outgoing
        ? MAX_BLUR_EM * Math.min(1, body)
        : MAX_BLUR_EM * Math.max(0, 1 - body);

    frames.push({
      offset,
      transform: isEnd && !outgoing
        ? "translateY(0em) scale(1)"
        : `translateY(${y.toFixed(4)}em) scale(${scale.toFixed(4)})`,
      opacity: Number(opacity.toFixed(4)),
      filter: blur < 0.001 ? "blur(0px)" : `blur(${blur.toFixed(4)}em)`
    });
  }

  steadyFrameCache.set(cacheKey, frames);
  return frames;
}
