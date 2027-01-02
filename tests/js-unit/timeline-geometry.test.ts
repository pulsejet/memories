import assert from 'node:assert/strict';
import test from 'node:test';

import {
  estimateTimelineHeight,
  getTimelineRowGeometry,
  MAX_SAFE_TIMELINE_HEIGHT,
} from '../../src/services/utils/timeline-geometry';

function issueDays() {
  const total = 371_913;
  const count = 5_568;
  const base = Math.floor(total / count);
  const remainder = total % count;
  return Array.from({ length: count }, (_, i) => ({ count: base + (i < remainder ? 1 : 0) }));
}

test('keeps the default geometry for ordinary libraries', () => {
  const geometry = getTimelineRowGeometry({
    rowWidth: 1055,
    mobile: false,
    squareThumbs: false,
    days: [{ count: 100 }],
  });

  assert.deepEqual(geometry, { numCols: 4, rowHeight: 200, limited: false });
});

test('increases density until the Firefox regression case fits the safe height', () => {
  const days = issueDays();
  const unboundedEstimate = estimateTimelineHeight(days, 4, 200, false);
  assert.ok(unboundedEstimate > MAX_SAFE_TIMELINE_HEIGHT);

  const geometry = getTimelineRowGeometry({
    rowWidth: 1055,
    mobile: false,
    squareThumbs: false,
    days,
  });

  assert.equal(geometry.limited, true);
  assert.ok(geometry.rowHeight < 200);
  assert.ok(geometry.numCols >= 4);
  assert.ok(estimateTimelineHeight(days, geometry.numCols, geometry.rowHeight, false) <= MAX_SAFE_TIMELINE_HEIGHT);
});

test('uses exact square row heights when estimating constrained layouts', () => {
  const days = issueDays().map((day) => ({ count: day.count * 2 }));
  const geometry = getTimelineRowGeometry({
    rowWidth: 600,
    mobile: true,
    squareThumbs: false,
    days,
  });

  assert.equal(geometry.limited, true);
  assert.ok(estimateTimelineHeight(days, geometry.numCols, geometry.rowHeight, true) <= MAX_SAFE_TIMELINE_HEIGHT);
});
