import axios from '@nextcloud/axios';

import { API } from '@services/API';
import { t } from '@services/l10n';
import { showError } from '@services/utils/dialog';
import * as utils from '@services/utils/common';
import * as strings from '@services/strings';

import type { ICluster, IExif, IImageInfo, IPhoto } from '@typings';
import type { AbortOpts } from '@services/utils/abort';

/**
 * Get list of star ratings.
 */
export async function getRatings({ signal }: AbortOpts = {}) {
  const ratings = (await axios.get<ICluster[]>(API.RATING_LIST(), { signal })).data;
  ratings.forEach((rating) => (rating.display_name = strings.ratingName(rating.name)));
  return ratings;
}

/**
 * Save the star rating of a photo to its file.
 *
 * @param info Image info of the file, including EXIF
 * @param rating New rating, 0 to clear it
 * @param photo Displayed photo to update on success
 */
export async function setRating(info: IImageInfo, rating: number, photo?: IPhoto | null) {
  const { fileid, exif, datetaken } = info;
  const raw: IExif = { Rating: rating };

  // Without an EXIF date, writing the file would reset the date taken
  if (!exif?.DateTimeOriginal && !exif?.CreateDate) {
    raw.AllDates = utils.getExifDateStr(new Date(datetaken * 1000));
  }

  try {
    await axios.patch<IImageInfo>(API.IMAGE_SETEXIF(fileid), { raw });
    if (photo?.fileid === fileid) photo.rating = rating;
    utils.bus.emit('files:file:updated', { fileid });
  } catch (e: any) {
    console.error(e);
    showError(e.response?.data?.message ?? t('memories', 'Failed to save rating'));
  }
}
