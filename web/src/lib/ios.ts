/** iPhone or iPad. iPadOS's Safari says it's a Mac, but a Mac has no touch screen. */
export const isIOS = () =>
  /iPad|iPhone|iPod/.test(navigator.userAgent) || (/Macintosh/.test(navigator.userAgent) && navigator.maxTouchPoints > 1);
