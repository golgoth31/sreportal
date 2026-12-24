const RASTER_SIZE = 48;

/** Draws an SVG on a transparent square canvas and returns its RGBA bytes. */
export async function rasterizeSvg(svg: string): Promise<Uint8ClampedArray> {
  const root = new DOMParser().parseFromString(
    svg,
    "image/svg+xml",
  ).documentElement;
  // Some browsers refuse to draw an SVG that has only a viewBox.
  root.setAttribute("width", String(RASTER_SIZE));
  root.setAttribute("height", String(RASTER_SIZE));

  const image = new Image();
  image.src = `data:image/svg+xml,${encodeURIComponent(
    new XMLSerializer().serializeToString(root),
  )}`;
  await image.decode();

  const canvas = document.createElement("canvas");
  canvas.width = RASTER_SIZE;
  canvas.height = RASTER_SIZE;
  const context = canvas.getContext("2d");
  if (!context) {
    throw new Error("2D canvas is not available");
  }
  context.drawImage(image, 0, 0, RASTER_SIZE, RASTER_SIZE);
  return context.getImageData(0, 0, RASTER_SIZE, RASTER_SIZE).data;
}
