/**
 * Minimal TextEncoder/TextDecoder polyfills (UTF-8 only) for engines
 * that lack them (QuickJS-ng via fastschema/qjs has no text-encoding
 * builtins, unlike Javy's -J text-encoding=y).
 */

// UTF-8 encode without TextEncoder. Lone surrogates are replaced
// with U+FFFD (WHATWG replacement mode) so the output is always
// well-formed UTF-8.
function utf8Encode(str: string): Uint8Array {
  const out: number[] = [];
  for (let i = 0; i < str.length; i++) {
    let cp = str.codePointAt(i)!;
    if (cp > 0xffff) i++; // surrogate pair consumed by codePointAt
    if (cp >= 0xd800 && cp <= 0xdfff) cp = 0xfffd; // lone surrogate
    if (cp <= 0x7f) {
      out.push(cp);
    } else if (cp <= 0x7ff) {
      out.push(0xc0 | (cp >> 6), 0x80 | (cp & 0x3f));
    } else if (cp <= 0xffff) {
      out.push(0xe0 | (cp >> 12), 0x80 | ((cp >> 6) & 0x3f), 0x80 | (cp & 0x3f));
    } else {
      out.push(
        0xf0 | (cp >> 18),
        0x80 | ((cp >> 12) & 0x3f),
        0x80 | ((cp >> 6) & 0x3f),
        0x80 | (cp & 0x3f),
      );
    }
  }
  return new Uint8Array(out);
}

// UTF-8 decode without TextDecoder. Malformed input (truncated,
// overlong, out-of-range, or surrogate code points) is replaced with
// U+FFFD (WHATWG replacement mode) instead of producing garbage or
// throwing, matching TextDecoder's default behavior.
function utf8Decode(bytes: Uint8Array): string {
  const replacement = '\uFFFD';
  let out = '';
  let i = 0;
  const cont = (j: number): number | null =>
    j < bytes.length && (bytes[j]! & 0xc0) === 0x80 ? bytes[j]! & 0x3f : null;

  while (i < bytes.length) {
    const b = bytes[i]!;
    let cp: number;
    let bad = false;
    if (b < 0x80) {
      cp = b;
      i += 1;
    } else if (b < 0xc2) {
      bad = true; // continuation byte or overlong 2-byte lead
      cp = 0;
      i += 1;
    } else if (b < 0xe0) {
      const c1 = cont(i + 1);
      if (c1 === null) bad = true;
      cp = ((b & 0x1f) << 6) | (c1 ?? 0);
      i += bad ? 1 : 2;
    } else if (b < 0xf0) {
      const c1 = cont(i + 1);
      const c2 = c1 === null ? null : cont(i + 2);
      if (c1 === null || c2 === null) bad = true;
      cp = ((b & 0x0f) << 12) | ((c1 ?? 0) << 6) | (c2 ?? 0);
      if (!bad && (cp < 0x800 || (cp >= 0xd800 && cp <= 0xdfff))) bad = true; // overlong or surrogate
      i += c1 === null ? 1 : c2 === null ? 2 : 3;
    } else if (b < 0xf5) {
      const c1 = cont(i + 1);
      const c2 = c1 === null ? null : cont(i + 2);
      const c3 = c2 === null ? null : cont(i + 3);
      if (c1 === null || c2 === null || c3 === null) bad = true;
      cp = ((b & 0x07) << 18) | ((c1 ?? 0) << 12) | ((c2 ?? 0) << 6) | (c3 ?? 0);
      if (!bad && (cp < 0x10000 || cp > 0x10ffff)) bad = true; // overlong or out of range
      i += c1 === null ? 1 : c2 === null ? 2 : c3 === null ? 3 : 4;
    } else {
      bad = true;
      cp = 0;
      i += 1;
    }
    out += bad ? replacement : String.fromCodePoint(cp);
  }
  return out;
}

declare global {
  // eslint-disable-next-line @typescript-eslint/no-empty-object-type
  interface TextEncoder {
    encode(input?: string): Uint8Array;
  }
  // eslint-disable-next-line @typescript-eslint/no-empty-object-type
  interface TextDecoder {
    decode(input?: Uint8Array): string;
  }
}

if (typeof globalThis.TextEncoder === 'undefined') {
  // @ts-expect-error polyfill subset
  globalThis.TextEncoder = class {
    encode(input = ''): Uint8Array {
      return utf8Encode(input);
    }
  };
}

if (typeof globalThis.TextDecoder === 'undefined') {
  // @ts-expect-error polyfill subset
  globalThis.TextDecoder = class {
    decode(input = new Uint8Array()): string {
      return utf8Decode(input);
    }
  };
}
