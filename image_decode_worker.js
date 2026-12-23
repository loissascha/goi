// Embedded in the WASM application; no extra deployment files or network requests.
self.onmessage = async ({data}) => {
  let bitmap;
  try {
    bitmap = await createImageBitmap(new Blob([data.bytes]), {imageOrientation: "none"});
    const {width, height} = bitmap;
    if (width !== data.width || height !== data.height) {
      self.postMessage(null);
      return;
    }
    const canvas = new OffscreenCanvas(width, height);
    const ctx = canvas.getContext("2d", {willReadFrequently: true});
    ctx.drawImage(bitmap, 0, 0);
    const pixels = ctx.getImageData(0, 0, width, height).data;
    self.postMessage(pixels, [pixels.buffer]);
  } catch {
    // Let Go retry this image using its registered decoder.
    self.postMessage(null);
  } finally {
    bitmap?.close();
  }
};
