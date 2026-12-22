import axios from '@nextcloud/axios';

import { API } from '@services/API';
import * as strings from '@services/strings';

import type { ICluster } from '@typings';
import type { AbortOpts } from '@services/utils/abort';

/**
 * Get list of star ratings.
 */
export async function getRatings({ signal }: AbortOpts = {}) {
  const ratings = (await axios.get<ICluster[]>(API.RATING_LIST(), { signal })).data;
  ratings.forEach((rating) => (rating.display_name = strings.ratingName(rating.name)));
  return ratings;
}
