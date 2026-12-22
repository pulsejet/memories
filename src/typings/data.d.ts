declare module '@typings' {
  export type IFileInfo = {
    /** Same as fileid */
    id: number;
    /** Database file ID */
    fileid: number;
    /** Full file name, e.g. /pi/test/Qx0dq7dvEXA.jpg */
    filename: string;
    /** Original file name, e.g. /files/admin/pi/test/Qx0dq7dvEXA.jpg */
    originalFilename: string;
    /** Base name of file e.g. Qx0dq7dvEXA.jpg */
    basename: string;
  };

  export type IUploadNativeX = {
    /** AUID of the local file (NativeX) */
    auid: string;
    /** Name to upload the file as */
    filename: string;
  };

  export type IDay = {
    /** Day ID */
    dayid: number;
    /** Number of photos in this day */
    count: number;
    /** Photo rows in the day */
    rows?: IPhotoRow[];
    /** Saved row geometry for route restoration (client-only) */
    savedRows?: IRowSavedState[];
    /** List of photos for this day */
    detail?: IPhoto[];
    /** This day has some local photos */
    haslocal?: boolean;
  };

  export type IPhoto = {
    /** Nextcloud ID of file */
    fileid: number;
    /**
     * Vue key unique to this object.
     * 1/ File ID by default.
     * 2/ Indexed if duplicates present.
     * 3/ Face ID for people views.
     */
    key?: string;
    /** Etag from server */
    etag?: string;
    /** Unix timestamp of last index */
    indexed_at?: number;
    /** Base name of file */
    basename?: string;
    /** Mime type of file */
    mimetype?: string;
    /** Bit flags */
    flag: number;
    /** DayID from server */
    dayid: number;
    /** DayID (real, dayid=monthid) */
    dayid_real?: number;
    /** Width of full image */
    w?: number;
    /** Height of full image */
    h?: number;
    /** Live Photo identifier */
    liveid?: string;
    /** Panorama type (see Exif::PANO_*) */
    pano?: number;
    /** Star rating (1-5), absent if unrated */
    rating?: number;
    /** File owner display name */
    shared_by?: string;
    /** File size in bytes */
    size?: number;

    /** Grid display width px */
    dispW?: number;
    /** Grid display height px */
    dispH?: number;
    /** Grid display X px */
    dispX?: number;
    /** Grid display Y px */
    dispY?: number;
    /** Grid display row id (relative to head) */
    dispRowNum?: number;

    /** Reference to day object */
    d?: IDay;
    /** Reference to exif object */
    imageInfo?: IImageInfo | null;
    /** Trash info (trash view only) */
    trashInfo?: ITrashInfo;

    /** Face detection ID */
    faceid?: number;
    /** Face dimensions */
    facerect?: IFaceRect;

    /** Video flag from server */
    isvideo?: boolean;
    /** Video duration from server */
    video_duration?: number;
    /** Favorite flag from server */
    isfavorite?: boolean;
    /** Local file from native */
    islocal?: boolean;
    /**
     * Photo is hidden from timeline; discard immediately.
     * This field exists so that we can merge with locals.
     */
    ishidden?: boolean;

    /** AUID of file (client-computed) */
    auid?: string;
    /** BUID of file (optional, NativeX) */
    buid?: string;
    /** MediaStore URI of file (optional, NativeX) */
    local_uri?: string;
    /** Epoch of file (optional, NativeX) */
    epoch?: number;
    /** Local copy matched by AUID/BUID (post-merge) */
    local_photo?: IPhoto;
    /** Local copy has a remote counterpart (local only) */
    local_has_remote?: boolean;

    /** Date taken UTC value (lazy fetched) */
    datetaken?: number;

    /** Stacked RAW photos */
    stackraw?: IPhoto[];

    /** Identical files hidden by de-duplication */
    dups?: IPhoto[];
  };

  export interface IImageInfo {
    fileid: number;
    dayid: number;
    etag: string;
    h: number;
    w: number;
    datetaken: number;

    permissions: string;
    basename: string;
    mimetype: string;
    size: number;
    mtime: number;

    owneruid: string;
    ownername: string;

    filename?: string;
    intimeline?: boolean;
    address?: string;
    address_short?: string;
    tags?: { [id: string]: string };

    exif?: IExif;

    clusters?: {
      albums?: IAlbum[];
      recognize?: IFace[];
      facerecognition?: IFace[];
    };
  }

  export interface IExif {
    Rotation?: number;
    Orientation?: number;
    ImageWidth?: number;
    ImageHeight?: number;
    Megapixels?: number;

    Title?: string;
    Description?: string;
    Rating?: number;
    Make?: string;
    Model?: string;

    CreateDate?: string;
    DateTimeOriginal?: string;
    DateTimeEpoch?: number;
    OffsetTimeOriginal?: string;
    OffsetTime?: string;
    LocationTZID?: string;
    AllDates?: string; // only for setting

    ExposureTime?: number;
    ShutterSpeed?: number;
    ShutterSpeedValue?: number;
    Aperture?: number;
    ApertureValue?: number;
    ISO?: number;
    FNumber?: number;
    FocalLength?: number;

    ExifVersion?: string;
    ColorSpace?: number;

    GPSAltitude?: number;
    GPSLatitude?: number;
    GPSLongitude?: number;
  }

  export type IShare = {
    id: string;
    label: string;
    token: string;
    url: string;
    hasPassword: boolean;
    expiration: number | null;
    editable: number;
  };

  export interface ITrashInfo {
    /** Trash DAV path */
    trashPath: string;
    /** Original location before deletion */
    origPath?: string;
  }
}
