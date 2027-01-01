package recognise

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// ErrMemory means that other programs are using the memory the model needs.
var ErrMemory = errors.New("not enough free memory to cut the product out")

// Cutter runs recogniser/cutout.py, which finds the outline of the product in a photo on this computer.
type Cutter struct{ python, script, model string }

// NewCutter checks that everything it needs is there.
func NewCutter(python, script, model string) (*Cutter, error) {
	for _, p := range []string{python, script, model} {
		if _, err := os.Stat(p); err != nil {
			return nil, fmt.Errorf("cutting products out needs %s", p)
		}
	}
	return &Cutter{python, script, model}, nil
}

// Outline returns a grey PNG of the same shape as the photo: white is product.
func (c *Cutter) Outline(ctx context.Context, photo []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, c.python, "-X", "utf8", c.script, c.model)
	var out, problem bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(photo), &out, &problem
	if err := cmd.Run(); err != nil {
		if strings.Contains(problem.String(), "NO MEMORY") {
			return nil, ErrMemory
		}
		lines := strings.Split(strings.TrimSpace(problem.String()), "\n")
		return nil, fmt.Errorf("cut out: %w: %s", err, lines[len(lines)-1])
	}
	return out.Bytes(), nil
}
