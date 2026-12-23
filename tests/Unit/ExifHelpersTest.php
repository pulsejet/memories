<?php

declare(strict_types=1);

namespace OCA\Memories\Tests\Unit;

use OCA\Memories\Exif;
use OCA\Memories\Tests\Injected;
use OCA\Memories\Tests\TestCase;
use PHPUnit\Framework\Attributes\CoversClass;

/**
 * @internal
 */
#[CoversClass(Exif::class)]
final class ExifHelpersTest extends TestCase
{
    #[Injected]
    private Exif $exif;

    public function testGetBuid(): void
    {
        $withId = $this->exif->getBUID('IMG_001.jpg', 'ABCDEF123456', 999);
        self::assertSame(md5('IMG_001.jpgiuid=ABCDEF123456'), $withId);

        // Short IDs (< 4 chars) fall back to size so unstable IDs are ignored
        self::assertSame(md5('IMG_001.jpgsize=999'), $this->exif->getBUID('IMG_001.jpg', 'ab', 999));
        self::assertSame(md5('IMG_001.jpgsize=999'), $this->exif->getBUID('IMG_001.jpg', null, 999));
    }

    public function testForgetTimezone(): void
    {
        $dt = $this->exif->forgetTimezone(new \DateTime('2023-03-05 18:58:17+05:30'));
        self::assertSame('2023-03-05 18:58:17', $dt->format('Y-m-d H:i:s'));
        self::assertSame('UTC', $dt->getTimezone()->getName());
    }

    public function testGetDimensions(): void
    {
        self::assertSame([4000, 3000], $this->exif->getDimensions([
            Exif::EXIF_KEY_IMAGE_WIDTH => 4000,
            Exif::EXIF_KEY_IMAGE_HEIGHT => 3000,
        ]));
        self::assertSame([3000, 4000], $this->exif->getDimensions([
            Exif::EXIF_KEY_IMAGE_WIDTH => 4000,
            Exif::EXIF_KEY_IMAGE_HEIGHT => 3000,
            Exif::EXIF_KEY_ROTATION => 90,
        ]));
        self::assertSame([3000, 4000], $this->exif->getDimensions([
            Exif::EXIF_KEY_IMAGE_WIDTH => 4000,
            Exif::EXIF_KEY_IMAGE_HEIGHT => 3000,
            Exif::EXIF_KEY_ROTATION => 270,
        ]));
        self::assertSame([4000, 3000], $this->exif->getDimensions([
            Exif::EXIF_KEY_IMAGE_WIDTH => 4000,
            Exif::EXIF_KEY_IMAGE_HEIGHT => 3000,
            Exif::EXIF_KEY_ROTATION => 180,
        ]));
        self::assertSame([4000, 3000], $this->exif->getDimensions([
            Exif::EXIF_KEY_IMAGE_WIDTH => 4000,
            Exif::EXIF_KEY_IMAGE_HEIGHT => 3000,
            Exif::EXIF_KEY_ROTATION => 0,
        ]));
        foreach ([5, 6, 7, 8] as $orientation) {
            self::assertSame([3000, 4000], $this->exif->getDimensions([
                Exif::EXIF_KEY_IMAGE_WIDTH => 4000,
                Exif::EXIF_KEY_IMAGE_HEIGHT => 3000,
                Exif::EXIF_KEY_ORIENTATION => $orientation,
            ]), "orientation {$orientation}");
        }
        foreach ([1, 2, 3, 4] as $orientation) {
            self::assertSame([4000, 3000], $this->exif->getDimensions([
                Exif::EXIF_KEY_IMAGE_WIDTH => 4000,
                Exif::EXIF_KEY_IMAGE_HEIGHT => 3000,
                Exif::EXIF_KEY_ORIENTATION => $orientation,
            ]), "orientation {$orientation}");
        }
        self::assertSame([0, 0], $this->exif->getDimensions([]));
        self::assertSame([0, 0], $this->exif->getDimensions([
            Exif::EXIF_KEY_IMAGE_WIDTH => 0,
            Exif::EXIF_KEY_IMAGE_HEIGHT => 3000,
        ]));
        self::assertSame([0, 0], $this->exif->getDimensions([
            Exif::EXIF_KEY_IMAGE_WIDTH => 4000,
            Exif::EXIF_KEY_IMAGE_HEIGHT => -1,
        ]));
        self::assertSame([0, 0], $this->exif->getDimensions([
            Exif::EXIF_KEY_IMAGE_WIDTH => 200000,
            Exif::EXIF_KEY_IMAGE_HEIGHT => 3000,
        ]));
        self::assertSame([0, 0], $this->exif->getDimensions([
            Exif::EXIF_KEY_IMAGE_WIDTH => 4000,
            Exif::EXIF_KEY_IMAGE_HEIGHT => 200000,
        ]));
    }

    public function testGetPanoType(): void
    {
        self::assertSame(Exif::PANO_SPHERE, $this->exif->getPanoType(['ProjectionType' => 'equirectangular'], 4000, 2000));
        self::assertSame(Exif::PANO_SPHERE, $this->exif->getPanoType(['ProjectionType' => 'cylindrical'], 4000, 2000));
        self::assertSame(Exif::PANO_SPHERE, $this->exif->getPanoType(['ProjectionType' => ' Equirectangular '], 4000, 3000));
        self::assertSame(Exif::PANO_SPHERE, $this->exif->getPanoType(['UsePanoramaViewer' => true], 4000, 3000));
        self::assertSame(Exif::PANO_WIDE, $this->exif->getPanoType([], 4000, 2000));
        self::assertSame(Exif::PANO_WIDE, $this->exif->getPanoType([], 6000, 3000));
        self::assertSame(Exif::PANO_NONE, $this->exif->getPanoType([], 4000, 3000));
        self::assertSame(Exif::PANO_NONE, $this->exif->getPanoType([], 0, 0));
    }

    public function testGetRating(): void
    {
        self::assertSame(4, $this->exif->getRating(['Rating' => 4]));
        self::assertSame(5, $this->exif->getRating(['Rating' => '5']));
        self::assertSame(0, $this->exif->getRating([]));
        self::assertSame(0, $this->exif->getRating(['Rating' => 0]));
        self::assertSame(0, $this->exif->getRating(['Rating' => -1])); // rejected
        self::assertSame(0, $this->exif->getRating(['Rating' => 99]));
        self::assertSame(0, $this->exif->getRating(['Rating' => ''])); // XMP-iptcExt
        self::assertSame(0, $this->exif->getRating(['Rating' => [['RatingValue' => '12']]]));
    }
}
