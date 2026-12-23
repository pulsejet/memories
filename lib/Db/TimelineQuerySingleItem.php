<?php

declare(strict_types=1);

namespace OCA\Memories\Db;

use OCA\Memories\ClustersBackend\PlacesBackend;
use OCA\Memories\Util;
use OCP\DB\QueryBuilder\IQueryBuilder;

trait TimelineQuerySingleItem
{
    use TimelineQueryBase;

    public function getSingleItem(int $fileId): ?array
    {
        $query = $this->connection->getQueryBuilder();
        $query->selectAlias('m.fileid', 'fileid')
            ->selectAlias('m.datetaken', 'datetaken')
            ->selectAlias('m.dayid', 'dayid')
            ->selectAlias('m.w', 'w')
            ->selectAlias('m.h', 'h')
            ->selectAlias('m.liveid', 'liveid')
            ->selectAlias('m.isvideo', 'isvideo')
            ->selectAlias('m.pano', 'pano')
            ->selectAlias('m.rating', 'rating')
            ->selectAlias('m.video_duration', 'video_duration')
            ->selectAlias('f.etag', 'etag')
            ->selectAlias('m.indexed_at', 'indexed_at')
            ->selectAlias('f.name', 'basename')
            ->selectAlias('f.size', 'size')
            ->selectAlias('m.epoch', 'epoch')
            ->selectAlias('mimetypes.mimetype', 'mimetype')
            ->from('memories', 'm')
            ->where($query->expr()->eq('m.fileid', $query->createNamedParameter($fileId, IQueryBuilder::PARAM_INT)))
        ;

        // JOIN filecache for etag
        $query->innerJoin('m', 'filecache', 'f', $query->expr()->eq('f.fileid', 'm.fileid'));

        // JOIN with mimetypes to get the mimetype
        $query->join('f', 'mimetypes', 'mimetypes', $query->expr()->eq('f.mimetype', 'mimetypes.id'));

        // FETCH the photo
        $photo = $query->executeQuery()->fetchAssociative();

        // Check if photo was found
        if (false === $photo) {
            return null;
        }

        // Post process the record
        $this->postProcessDayPhoto($photo);

        return $photo;
    }

    public function getInfoById(int $id, bool $basic): array
    {
        $qb = $this->connection->getQueryBuilder();
        $qb->select('fileid', 'dayid', 'datetaken', 'w', 'h', 'pano')
            ->from('memories')
            ->where($qb->expr()->eq('fileid', $qb->createNamedParameter($id, \PDO::PARAM_INT)))
        ;

        if (!$basic) {
            $qb->addSelect('exif');
        }

        $row = $qb->executeQuery()->fetchAssociative();
        if (false === $row) {
            throw \OCA\Memories\Exceptions::NotFoundFile($id);
        }

        // Basic information to return
        $info = [
            'fileid' => (int) $row['fileid'],
            'dayid' => (int) $row['dayid'],
            'w' => (int) $row['w'],
            'h' => (int) $row['h'],
            'datetaken' => Util::sqlUtcToTimestamp($row['datetaken']),
        ];

        // Only include pano for panoramas
        if ($row['pano']) {
            $info['pano'] = (int) $row['pano'];
        }

        // Return if only basic info is needed
        if ($basic) {
            return $info;
        }

        // Get exif data for metadata
        if (!empty($row['exif'])) {
            try {
                $info['exif'] = json_decode($row['exif'], true);
            } catch (\Throwable $e) {
                // Ignore
            }
        }

        // Get address from places
        $names = array_values(array_unique(array_column($this->getPlacesById($id), 'name')));

        if (\count($names)) {
            // Get translated address
            $info['address'] = implode(', ', $names);
            $info['address_short'] = $names[0];
        }

        return $info;
    }

    /**
     * Individual places of a file, leaf first, names in the caller's language.
     *
     * @return list<array{osm_id: int, admin_level: int, name: string}>
     */
    public function getPlacesById(int $id): array
    {
        if ($this->systemConfig->gisType() <= 0) {
            return [];
        }

        // Get places for this file, most specific first
        $qb = $this->connection->getQueryBuilder();
        $places = $qb->select('e.osm_id', 'e.admin_level', 'e.name', 'e.other_names')
            ->from('memories_places', 'mp')
            ->innerJoin('mp', 'memories_planet', 'e', $qb->expr()->eq('mp.osm_id', 'e.osm_id'))
            ->andWhere($qb->expr()->eq('mp.fileid', $qb->createNamedParameter($id, \PDO::PARAM_INT)))
            ->andWhere($qb->expr()->gt('e.admin_level', $qb->expr()->literal(0, \PDO::PARAM_INT)))
            ->addOrderBy('e.admin_level', 'DESC')
            ->executeQuery()
            ->fetchAllAssociative()
        ;

        if (!\count($places)) {
            return [];
        }

        // Get user language (the Lens service user on the daemon path)
        $lang = $this->systemConfig->getUserLang();

        return array_map(
            static fn ($p): array => [
                'osm_id' => (int) $p['osm_id'],
                'admin_level' => (int) $p['admin_level'],
                'name' => PlacesBackend::translateName($lang, $p['name'], $p['other_names']),
            ],
            $places,
        );
    }
}
