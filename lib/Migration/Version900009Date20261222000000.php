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

namespace OCA\Memories\Migration;

use OCP\DB\ISchemaWrapper;
use OCP\DB\QueryBuilder\IQueryBuilder;
use OCP\DB\Types;
use OCP\IDBConnection;
use OCP\Migration\IOutput;
use OCP\Migration\SimpleMigrationStep;

final class Version900009Date20261222000000 extends SimpleMigrationStep
{
    public function __construct(private IDBConnection $dbc) {}

    /**
     * @param \Closure(): ISchemaWrapper $schemaClosure
     */
    #[\Override]
    public function preSchemaChange(IOutput $output, \Closure $schemaClosure, array $options): void {}

    /**
     * @param \Closure(): ISchemaWrapper $schemaClosure
     */
    #[\Override]
    public function changeSchema(IOutput $output, \Closure $schemaClosure, array $options): ?ISchemaWrapper
    {
        /** @var ISchemaWrapper $schema */
        $schema = $schemaClosure();

        $table = $schema->getTable('memories');

        // Star rating, 0 if unrated
        if (!$table->hasColumn('rating')) {
            $table->addColumn('rating', Types::INTEGER, [
                'notnull' => true,
                'default' => 0,
            ]);
        }

        if (!$table->hasIndex('memories_rating_idx')) {
            $table->addIndex(['rating'], 'memories_rating_idx');
        }

        return $schema;
    }

    /**
     * @param \Closure(): ISchemaWrapper $schemaClosure
     */
    #[\Override]
    public function postSchemaChange(IOutput $output, \Closure $schemaClosure, array $options): void
    {
        // Backfill from the EXIF already stored in the index
        $query = $this->dbc->getQueryBuilder();
        $result = $query->select('fileid', 'exif')
            ->from('memories')
            ->where($query->expr()->like('exif', $query->createNamedParameter('%"Rating":%')))
            ->executeQuery()
        ;

        $fileIds = [];
        while ($row = $result->fetchAssociative()) {
            // Same as Exif::getRating, but a stale class may be loaded during the update
            $rating = filter_var(json_decode((string) $row['exif'], true)['Rating'] ?? 0, FILTER_VALIDATE_INT) ?: 0;
            if ($rating >= 1 && $rating <= 5) {
                $fileIds[$rating][] = (int) $row['fileid'];
            }
        }
        $result->closeCursor();

        foreach ($fileIds as $rating => $ids) {
            foreach (array_chunk($ids, 1000) as $chunk) {
                $query = $this->dbc->getQueryBuilder();
                $query->update('memories')
                    ->set('rating', $query->createNamedParameter($rating, IQueryBuilder::PARAM_INT))
                    ->where($query->expr()->in('fileid', $query->createNamedParameter($chunk, IQueryBuilder::PARAM_INT_ARRAY)))
                    ->executeStatement()
                ;
            }
        }
    }
}
