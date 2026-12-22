//go:build !ios

package sound

import "context"

func (s *Sound) open(ctx context.Context) (func() error, error) {
	return s.openOutput(ctx)
}
