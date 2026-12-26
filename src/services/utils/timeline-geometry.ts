const DESKTOP_TARGET_ROW_HEIGHT = 200;
const MOBILE_TARGET_ROW_HEIGHT = 120;
const MIN_ROW_HEIGHT = 40;
const MAX_HEADER_HEIGHT = 67;
const JUSTIFIED_ROW_HEIGHT_MARGIN = 1.2;

/** Conservative height safely below Firefox's maximum element size. */
export const MAX_SAFE_TIMELINE_HEIGHT = 16_000_000;

const HEIGHT_PROBE_SIZE = 20_000_000;
let heightProbeResult: boolean | null = null;

export type TimelineRowGeometry = {
  numCols: number;
  rowHeight: number;
  limited: boolean;
};

/** Detect browsers that cannot lay out very large elements. */
export function hasElementHeightLimit(): boolean {
  if (heightProbeResult !== null) return heightProbeResult;
  if (typeof document === 'undefined') return false;

  const probe = document.createElement('div');
  probe.style.cssText = `position:fixed;left:-10px;top:0;width:1px;height:${HEIGHT_PROBE_SIZE}px;visibility:hidden;pointer-events:none`;
  document.documentElement.appendChild(probe);
  heightProbeResult = probe.offsetHeight < HEIGHT_PROBE_SIZE;
  probe.remove();
  return heightProbeResult;
}

function geometryFor(
  rowWidth: number,
  targetRowHeight: number,
  squareMode: boolean,
): Omit<TimelineRowGeometry, 'limited'> {
  if (squareMode) {
    const numCols = Math.max(3, Math.floor(rowWidth / targetRowHeight));
    return {
      numCols,
      rowHeight: Math.floor(rowWidth / numCols),
    };
  }

  return {
    rowHeight: targetRowHeight,
    numCols: Math.ceil(rowWidth / ((targetRowHeight * 4) / 3)),
  };
}

/** Estimate the virtual timeline height, including head rows and justified-layout variance. */
export function estimateTimelineHeight(
  days: readonly { count: number }[],
  numCols: number,
  rowHeight: number,
  squareMode: boolean,
): number {
  const rowHeightMargin = squareMode ? 1 : JUSTIFIED_ROW_HEIGHT_MARGIN;
  return days.reduce((height, day) => {
    if (day.count <= 0) return height;
    const rows = Math.ceil(day.count / numCols);
    return height + MAX_HEADER_HEIGHT + rows * rowHeight * rowHeightMargin;
  }, 0);
}

/**
 * Reduce the target row height until the estimated virtual height fits in
 * browsers with a maximum element size. Denser thumbnails are preferable to
 * Firefox collapsing the recycler wrapper to zero height.
 */
export function getTimelineRowGeometry({
  rowWidth,
  mobile,
  squareThumbs,
  days,
  maxHeight = MAX_SAFE_TIMELINE_HEIGHT,
}: {
  rowWidth: number;
  mobile: boolean;
  squareThumbs: boolean;
  days: readonly { count: number }[];
  maxHeight?: number;
}): TimelineRowGeometry {
  const squareMode = mobile || squareThumbs;
  const targetRowHeight = mobile ? MOBILE_TARGET_ROW_HEIGHT : DESKTOP_TARGET_ROW_HEIGHT;
  const base = geometryFor(rowWidth, targetRowHeight, squareMode);

  if (
    !Number.isFinite(maxHeight) ||
    estimateTimelineHeight(days, base.numCols, base.rowHeight, squareMode) <= maxHeight
  ) {
    return { ...base, limited: false };
  }

  for (let candidate = targetRowHeight - 1; candidate >= MIN_ROW_HEIGHT; candidate--) {
    const geometry = geometryFor(rowWidth, candidate, squareMode);
    if (estimateTimelineHeight(days, geometry.numCols, geometry.rowHeight, squareMode) <= maxHeight) {
      return { ...geometry, limited: true };
    }
  }

  return { ...geometryFor(rowWidth, MIN_ROW_HEIGHT, squareMode), limited: true };
}
