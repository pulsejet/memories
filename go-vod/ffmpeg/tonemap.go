package ffmpeg

import (
	"context"
	"fmt"
	"time"
)

// ProbeVAAPIOpenCL tests decoding, scaling, interop and encoding a real frame.
// Filter/device listings alone cannot establish whether hwmap works.
func ProbeVAAPIOpenCL(ctx context.Context, s Spec) error {
	s.VAAPIOpenCL = true
	return probeTonemap(ctx, s, "VA-API/OpenCL")
}

// ProbeNVENCCUDA checks the optional tonemap_cuda filter on the actual source.
func ProbeNVENCCUDA(ctx context.Context, s Spec) error {
	s.NVENCCUDA = true
	return probeTonemap(ctx, s, "NVENC/CUDA")
}

func probeTonemap(ctx context.Context, s Spec, backend string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	if err := ProbeFrame(ctx, s); err != nil {
		return fmt.Errorf("%s probe: %w", backend, err)
	}
	return nil
}
