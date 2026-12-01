package remote

import (
	"ramos/internal/terminal"
	zmodem "github.com/hq0101/zmodem-go"
)

// zmodemProcess adds the terminal Wait contract, which is terminal semantics
// rather than protocol semantics and therefore stays out of the library.
type zmodemProcess struct {
	*zmodem.Process
	upstream terminal.Process
}

func wrapZmodem(p terminal.Process) *zmodemProcess {
	return &zmodemProcess{Process: zmodem.Wrap(p), upstream: p}
}

func (p *zmodemProcess) Wait() (int, error) { return p.upstream.Wait() }
