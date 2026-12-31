/**
 * Minimal TextEncoder/TextDecoder polyfills (UTF-8 only) for engines
 * that lack them (QuickJS-ng via fastschema/qjs has no text-encoding
 * builtins, unlike Javy's -J text-encoding=y).
 */

// UTF-8 encode without TextEncoder.
function utf8Encode(str: string): Uint8Array {
  const out: number[] = [];
  for (let i = 0; i < str.length; i++) {
    let cp = str.codePointAt(i)!;
    if (cp > 0xffff) i++; // surrogate pair consumed by codePointAt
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

// UTF-8 decode without TextDecoder.
function utf8Decode(bytes: Uint8Array): string {
  let out = '';
  let i = 0;
  while (i < bytes.length) {
    const b = bytes[i]!;
    let cp: number;
    if (b < 0x80) {
      cp = b;
      i += 1;
    } else if (b < 0xe0) {
      cp = ((b & 0x1f) << 6) | (bytes[i + 1]! & 0x3f);
      i += 2;
    } else if (b < 0xf0) {
      cp = ((b & 0x0f) << 12) | ((bytes[i + 1]! & 0x3f) << 6) | (bytes[i + 2]! & 0x3f);
      i += 3;
    } else {
      cp =
        ((b & 0x07) << 18) |
        ((bytes[i + 1]! & 0x3f) << 12) |
        ((bytes[i + 2]! & 0x3f) << 6) |
        (bytes[i + 3]! & 0x3f);
      i += 4;
    }
    out += String.fromCodePoint(cp);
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
