/**
 * Minimal TextEncoder/TextDecoder polyfills (UTF-8 only) for engines
 * that lack them (QuickJS-ng via fastschema/qjs has no text-encoding
 * builtins, unlike Javy's -J text-encoding=y).
 */

export {};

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

// UTF-8 decode without TextDecoder. Follows the WHATWG encoding
// standard's UTF-8 decoder: each invalid byte of a maximal subpart
// produces one U+FFFD, and the byte that failed validation is
// reprocessed as the start of a new sequence. A leading BOM is
// removed (default TextDecoder behavior).
function utf8Decode(bytes: Uint8Array): string {
  const replacement = '\uFFFD';
  let out = '';
  let i = 0;
  // Strip a leading UTF-8 BOM (default ignoreBOM=false behavior).
  if (bytes.length >= 3 && bytes[0] === 0xef && bytes[1] === 0xbb && bytes[2] === 0xbf) {
    i = 3;
  }
  while (i < bytes.length) {
    const b = bytes[i]!;
    if (b < 0x80) {
      out += String.fromCodePoint(b);
      i += 1;
      continue;
    }
    if (b < 0xc2 || b > 0xf4) {
      // Continuation byte as lead, or invalid lead (overlong / out of range).
      out += replacement;
      i += 1;
      continue;
    }
    // Determine sequence length and the valid range of the second byte.
    let len = 0;
    let lower = 0x80;
    let upper = 0xbf;
    if (b < 0xe0) {
      len = 2;
    } else if (b < 0xf0) {
      len = 3;
      if (b === 0xe0) lower = 0xa0; // no overlong
      if (b === 0xed) upper = 0x9f; // no surrogates
    } else {
      len = 4;
      if (b === 0xf0) lower = 0x90; // no overlong
      if (b === 0xf4) upper = 0x8f; // max U+10FFFF
    }
    // Consume valid continuation bytes; stop at the first invalid one
    // or at end of input. j ends at the count of bytes belonging to
    // this sequence's maximal subpart (lead byte + valid continuations).
    let j = 1;
    while (j < len && i + j < bytes.length) {
      const c = bytes[i + j]!;
      if (j === 1 && (c < lower || c > upper)) break;
      if (j > 1 && (c & 0xc0) !== 0x80) break;
      j++;
    }
    if (j < len) {
      // Invalid or truncated: one U+FFFD per maximal subpart; the byte
      // that failed validation is reprocessed as a new lead.
      out += replacement;
      i += j;
      continue;
    }
    let cp = b & (len === 2 ? 0x1f : len === 3 ? 0x0f : 0x07);
    for (let j = 1; j < len; j++) cp = (cp << 6) | (bytes[i + j]! & 0x3f);
    out += String.fromCodePoint(cp);
    i += len;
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
