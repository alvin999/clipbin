package clipboard

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// CommandSpec parameterizes an external CLI clipboard backend (e.g. wl-clipboard, pbcopy, xclip).
type CommandSpec struct {
	Name          string
	ReadTextCmd   []string
	WriteTextCmd  []string
	ReadImageCmd  []string
	WriteImageCmd []string
	TrimTrailing  bool
	PollInterval  time.Duration
}

type cmdProvider struct {
	spec CommandSpec
}

func newCommandProvider(spec CommandSpec) *cmdProvider {
	return &cmdProvider{spec: spec}
}

func (p *cmdProvider) Name() string {
	return p.spec.Name
}

func (p *cmdProvider) Capabilities() Capabilities {
	return Capabilities{
		BackendName:   p.spec.Name,
		SupportsText:  len(p.spec.ReadTextCmd) > 0 && len(p.spec.WriteTextCmd) > 0,
		SupportsImage: len(p.spec.ReadImageCmd) > 0 && len(p.spec.WriteImageCmd) > 0,
		SupportsWatch: len(p.spec.ReadTextCmd) > 0,
	}
}

func (p *cmdProvider) ReadText(ctx context.Context) (string, error) {
	if len(p.spec.ReadTextCmd) == 0 {
		return "", ErrUnsupported
	}
	out, err := runCmd(ctx, p.spec.ReadTextCmd, nil)
	if err != nil {
		return "", err
	}
	text := string(out)
	if p.spec.TrimTrailing {
		text = strings.TrimRight(text, "\r\n")
	}
	if text == "" {
		return "", ErrEmpty
	}
	return text, nil
}

func (p *cmdProvider) WriteText(ctx context.Context, text string) error {
	if len(p.spec.WriteTextCmd) == 0 {
		return ErrUnsupported
	}
	_, err := runCmd(ctx, p.spec.WriteTextCmd, []byte(text))
	return err
}

func (p *cmdProvider) ReadImage(ctx context.Context) ([]byte, error) {
	if len(p.spec.ReadImageCmd) == 0 {
		return nil, ErrUnsupported
	}
	out, err := runCmd(ctx, p.spec.ReadImageCmd, nil)
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, ErrEmpty
	}
	return out, nil
}

func (p *cmdProvider) WriteImage(ctx context.Context, pngData []byte) error {
	if len(p.spec.WriteImageCmd) == 0 {
		return ErrUnsupported
	}
	_, err := runCmd(ctx, p.spec.WriteImageCmd, pngData)
	return err
}

func (p *cmdProvider) Watch(ctx context.Context) (<-chan Event, error) {
	if len(p.spec.ReadTextCmd) == 0 {
		return nil, ErrUnsupported
	}
	return PollWatch(ctx, p.spec.PollInterval, p.ReadText), nil
}

func runCmd(ctx context.Context, args []string, stdin []byte) ([]byte, error) {
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return nil, ctx.Err()
		}
		errMsg := strings.TrimSpace(stderr.String())
		if errMsg == "" {
			return nil, fmt.Errorf("%s: %w", args[0], err)
		}
		return nil, fmt.Errorf("%s: %w (%s)", args[0], err, errMsg)
	}
	return stdout.Bytes(), nil
}

func hasBinary(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}
