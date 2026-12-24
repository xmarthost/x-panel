// SPDX-License-Identifier: Apache-2.0

package agent

import (
	"errors"
	"io"
	"os/exec"
)

// pipeReader passes on the output of a program. Its end is only reported once
// the program has ended well; otherwise the reading program is stopped before
// it can take a cut-off stream for a complete one.
type pipeReader struct {
	r        io.Reader
	src, dst *exec.Cmd
	waited   bool
	err      error
}

func (p *pipeReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	if err == nil || n > 0 {
		return n, nil
	}
	if !p.waited {
		p.waited = true
		if p.err = p.src.Wait(); p.err != nil {
			_ = p.dst.Process.Kill()
		}
	}
	if p.err != nil {
		return 0, p.err
	}
	return 0, err
}

// pipeCmds runs src | dst. srcErr and dstErr tell which of them failed; a dst
// stopped because of src counts as an error of src. wrap (may be nil) changes
// the stream.
//
// Not src.Run() with a StdoutPipe: that closes the pipe as soon as src ends,
// while dst may still have to read what is in it.
func pipeCmds(src, dst *exec.Cmd, wrap func(io.Reader) io.Reader) (srcErr, dstErr error) {
	out, err := src.StdoutPipe()
	if err != nil {
		return err, nil
	}
	p := &pipeReader{r: out, src: src, dst: dst}
	dst.Stdin = p
	if wrap != nil {
		dst.Stdin = wrap(p)
	}
	if err := src.Start(); err != nil {
		return err, nil
	}
	dstErr = dst.Run()
	if !p.waited { // dst ended first
		_ = src.Process.Kill()
		_ = src.Wait()
		if dstErr == nil {
			dstErr = errors.New("ended before reading everything")
		}
		return nil, dstErr
	}
	if p.err != nil {
		return p.err, nil
	}
	return nil, dstErr
}
