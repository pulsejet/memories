<?php

declare(strict_types=1);

/**
 * @copyright Copyright (c) 2026 Varun Patil <radialapps@gmail.com>
 * @author Varun Patil <radialapps@gmail.com>
 * @license GNU AGPL version 3 or any later version
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU Affero General Public License as
 * published by the Free Software Foundation, either version 3 of the
 * License, or (at your option) any later version.
 *
 * This program is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
 * GNU Affero General Public License for more details.
 *
 * You should have received a copy of the GNU Affero General Public License
 * along with this program. If not, see <http://www.gnu.org/licenses/>.
 */

namespace OCA\Memories\ClustersBackend;

use OCA\Memories\Db\SQL;
use OCA\Memories\Db\TimelineQuery;
use OCP\DB\QueryBuilder\IQueryBuilder;
use OCP\IRequest;

final class RatingsBackend extends Backend
{
    public const CLUSTER_TYPE = 'ratings';

    public function __construct(
        protected TimelineQuery $tq,
        protected IRequest $request,
        protected Covers $covers,
    ) {}

    #[\Override]
    public static function appName(): string
    {
        return 'Ratings';
    }

    #[\Override]
    public static function clusterType(): string
    {
        return self::CLUSTER_TYPE;
    }

    #[\Override]
    public function isEnabled(): bool
    {
        return true;
    }

    #[\Override]
    public function transformDayQuery(IQueryBuilder &$query, bool $aggregate): void
    {
        // Unrated is passed as NULL, since 0 is an empty parameter
        $rating = (int) $this->request->getParam(self::CLUSTER_TYPE);
        $query->andWhere($query->expr()->eq('m.rating', $query->createNamedParameter($rating, IQueryBuilder::PARAM_INT)));
    }

    #[\Override]
    public function getClustersInternal(int $fileid = 0): array
    {
        if ($fileid) {
            throw new \Exception('RatingsBackend: fileid filter not implemented');
        }

        // SELECT rating and count of photos
        $query = $this->tq->getBuilder();
        $query->select('m.rating')
            ->selectAlias($query->func()->count('m.fileid'), 'count')
            ->from('memories', 'm')
            ->groupBy('m.rating')
        ;

        // WHERE these photos are in the user's requested folder recursively
        $query = $this->tq->filterFilecache($query);

        // SELECT cover photo
        $query = SQL::materialize($query, 'mr');
        $this->covers->selectCover(
            query: $query,
            type: self::clusterType(),
            clusterTable: 'mr',
            clusterTableId: 'rating',
            objectTable: 'memories',
            objectTableObjectId: 'fileid',
            objectTableClusterId: 'rating',
        );

        // SELECT etag for the cover
        $query = SQL::materialize($query, 'mr');
        $this->tq->selectEtag($query, 'mr.cover', 'cover_etag');

        // ORDER BY best rating first
        $query->orderBy('mr.rating', 'DESC');

        // FETCH all ratings
        $ratings = $this->tq->executeQueryWithCTEs($query)->fetchAllAssociative();

        // Post process
        foreach ($ratings as &$row) {
            $row['name'] = (string) $row['rating'];
            $row['rating'] = (int) $row['rating'];
            $row['count'] = (int) $row['count'];
        }

        return $ratings;
    }

    #[\Override]
    public static function getClusterId(array $cluster): int|string
    {
        return $cluster['rating'];
    }

    #[\Override]
    public function getPhotos(string $name, ?int $limit = null, ?int $fileid = null): array
    {
        $query = $this->tq->getBuilder();

        // SELECT all photos with this rating
        $query->select('m.fileid', 'f.etag', 'm.rating')
            ->from('memories', 'm')
            ->where($query->expr()->eq('m.rating', $query->createNamedParameter((int) $name, IQueryBuilder::PARAM_INT)))
        ;

        // JOIN with the filecache table
        $query->innerJoin('m', 'filecache', 'f', $query->expr()->eq('m.fileid', 'f.fileid'));

        // WHERE these photos are in the user's requested folder recursively
        $query = $this->tq->filterFilecache($query);

        // MAX number of photos
        if (-6 === $limit) {
            $this->covers->filterCover(
                query: $query,
                type: self::clusterType(),
                objectTable: 'm',
                objectTableObjectId: 'fileid',
                objectTableClusterId: 'rating',
            );
        } elseif (null !== $limit) {
            $query->setMaxResults($limit);
        }

        // Filter by fileid if specified
        if (null !== $fileid) {
            $query->andWhere($query->expr()->eq('m.fileid', $query->createNamedParameter($fileid, IQueryBuilder::PARAM_INT)));
        }

        // FETCH photos
        return $this->tq->executeQueryWithCTEs($query)->fetchAllAssociative();
    }

    #[\Override]
    public function getClusterIdFrom(array $photo): int
    {
        return (int) $photo['rating'];
    }

    #[\Override]
    public function setCover(array $photo, bool $manual = false): void
    {
        $this->covers->setBackendCover($this, $photo, $manual);
    }
}
