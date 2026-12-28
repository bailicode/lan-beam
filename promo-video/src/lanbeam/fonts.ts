import { useEffect, useState } from 'react';
import { continueRender, delayRender, staticFile } from 'remotion';

let fontLoadedPromise: Promise<void> | null = null;

const ensurePublicSans = (): Promise<void> => {
  if (typeof document === 'undefined' || typeof FontFace === 'undefined') {
    return Promise.resolve();
  }
  if (!fontLoadedPromise) {
    const face = new FontFace(
      'Public Sans',
      `url(${staticFile('fonts/public-sans-latin.woff2')}) format('woff2')`,
      {
        weight: '100 900',
        style: 'normal',
        unicodeRange: 'U+0000-00FF, U+0131, U+0152-0153, U+02BB-02BC, U+02C6, U+02DA, U+02DC, U+2000-206F, U+20AC, U+2122, U+2191, U+2193, U+2212, U+2215, U+FEFF, U+FFFD',
      },
    );
    fontLoadedPromise = face
      .load()
      .then((loaded) => {
        document.fonts.add(loaded);
      })
      .catch((err) => {
        console.warn('Public Sans font load warning:', err);
      });
  }
  return fontLoadedPromise;
};

/**
 * Synchronously registers delayRender('fonts') during initial render
 * so Remotion --concurrency tabs never render a fallback-font flash.
 */
export const useLanBeamFonts = () => {
  const [handle] = useState(() => delayRender('fonts'));
  useEffect(() => {
    let done = false;
    ensurePublicSans().finally(() => {
      if (!done) {
        done = true;
        continueRender(handle);
      }
    });
    return () => {
      if (!done) {
        done = true;
        continueRender(handle);
      }
    };
  }, [handle]);
};
