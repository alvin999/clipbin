//go:build windows || (darwin && cgo) || (linux && cgo)

package clipboard

import (
	"context"
	"fmt"

	xclip "golang.design/x/clipboard"
)

type designProvider struct {
	name string
}

func newDesignProvider(name string) (*designProvider, error) {
	if err := xclip.Init(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return &designProvider{name: name}, nil
}

func (p *designProvider) Name() string {
	return p.name
}

func (p *designProvider) Capabilities() Capabilities {
	return Capabilities{
		BackendName:   p.name,
		SupportsText:  true,
		SupportsImage: true,
		SupportsWatch: true,
	}
}

func (p *designProvider) ReadText(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	data := xclip.Read(xclip.FmtText)
	if len(data) == 0 {
		return "", ErrEmpty
	}
	return string(data), nil
}

func (p *designProvider) WriteText(ctx context.Context, text string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	xclip.Write(xclip.FmtText, []byte(text))
	return nil
}

func (p *designProvider) ReadImage(ctx context.Context) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	data := xclip.Read(xclip.FmtImage)
	if len(data) == 0 {
		return nil, ErrEmpty
	}
	return data, nil
}

func (p *designProvider) WriteImage(ctx context.Context, pngData []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	xclip.Write(xclip.FmtImage, pngData)
	return nil
}

func (p *designProvider) Watch(ctx context.Context) (<-chan Event, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	textCh := xclip.Watch(ctx, xclip.FmtText)
	imgCh := xclip.Watch(ctx, xclip.FmtImage)

	out := make(chan Event, 8)
	go func() {
		defer close(out)
		for textCh != nil || imgCh != nil {
			select {
			case <-ctx.Done():
				return
			case data, ok := <-textCh:
				if !ok {
					textCh = nil
					continue
				}
				if len(data) > 0 {
					out <- Event{Format: FormatText, Data: data}
				}
			case data, ok := <-imgCh:
				if !ok {
					imgCh = nil
					continue
				}
				if len(data) > 0 {
					out <- Event{Format: FormatImage, Data: data}
				}
			}
		}
	}()

	return out, nil
}
