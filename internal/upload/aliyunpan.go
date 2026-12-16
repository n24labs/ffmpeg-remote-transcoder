package upload

import (
	"context"
	"fmt"
)

// Aliyunpan is a placeholder for the planned aliyunpan backend
// (see the reserved aliyunpan section in config.yaml).
type Aliyunpan struct{}

func (a *Aliyunpan) Name() string { return "aliyunpan" }

func (a *Aliyunpan) Upload(context.Context, Request, func(Progress)) error {
	return fmt.Errorf("aliyunpan uploader: %w", ErrNotImplemented)
}
