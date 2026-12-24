import type { IConfig } from '@typings';

/** System configuration */
export type ISystemConfig = {
  'memories.exiftool': string;
  'memories.exiftool_no_local': boolean;
  'memories.index.mode': string;
  'memories.index.path': string;
  'memories.index.folder.blocklist': string[];
  'memories.index.mime.blocklist': string[];

  'memories.gis_type': number;
  'memories.places.search.url': string;
  'memories.map.tile_servers': IConfig['map_tile_servers'];

  'memories.viewer.high_res_cond_default': IConfig['high_res_cond_default'];
  'memories.viewer.video.autoplay': IConfig['video_autoplay'];

  'memories.vod.disable': boolean;
  'memories.vod.playback.enabled': boolean;
  'memories.vod.ffmpeg': string;
  'memories.vod.ffprobe': string;
  'memories.vod.path': string;
  'memories.vod.bind': string;
  'memories.vod.nc_url': string;
  'memories.vod.connect': string[];
  'memories.vod.external': boolean;
  'memories.vod.qf': number;
  'memories.video_default_quality': string;

  'memories.vod.vaapi': boolean;
  'memories.vod.vaapi.low_power': boolean;
  'memories.vod.vaapi.device': string;

  'memories.vod.nvenc': boolean;
  'memories.vod.nvenc.temporal_aq': boolean;
  'memories.vod.nvenc.scale': string;
  'memories.vod.nvenc.tonemap_cuda': boolean;

  'memories.vod.use_transpose': boolean;
  'memories.vod.use_transpose.force_sw': boolean;
  'memories.vod.use_gop_size': boolean;

  'memories.db.triggers.fcu': boolean;

  'memories.vips.path': string;
  'memories.vips.enabled': boolean;
  'memories.vips.raw.enabled': boolean;

  enabledPreviewProviders: string[];
  preview_max_x: number;
  preview_max_y: number;
  preview_max_memory: number;
  preview_max_filesize_image: number;
};

export type IBinaryStatus = 'ok' | 'not_found' | 'not_executable' | 'test_ok' | string;

export type IServiceStatus = {
  server: string;
  healthy: boolean;
  detail: string;
  latencyMs?: number | null;
  pingMs?: number | null;
};

export type ISystemStatus = {
  last_index_job_start: number;
  last_index_job_duration: number;
  last_index_job_status: string;
  last_index_job_status_type: 'success' | 'warning' | 'error';

  bad_encryption: boolean;
  db_is_sqlite?: boolean;
  innodb_buffer_pool_size?: number;

  fpm?: {
    max_children_reached: number;
  } | null;

  indexed_count: number;
  failure_count: number;
  mimes: string[];
  imagick: string | false;
  vips: IBinaryStatus;
  gis_type: number;
  gis_count?: number;
  exiftool: IBinaryStatus;
  perl: IBinaryStatus;
  ffmpeg_preview: IBinaryStatus;
  ffmpeg: IBinaryStatus;
  ffprobe: IBinaryStatus;
  govod: IBinaryStatus;
  govod_servers: IServiceStatus[];
  vaapi_dev: 'ok' | 'not_found' | 'not_readable';

  action_token: string;
};
