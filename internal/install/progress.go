package install

import (
	"fmt"
	"io"
	"time"
)

type progressReader struct {
	r     io.Reader
	total int64
	got   int64
	label string
	out   io.Writer
	last  time.Time
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	if n > 0 {
		p.got += int64(n)
		p.render(false)
	}
	if err == io.EOF {
		p.render(true)
	} else if err != nil && p.got > 0 && p.out != nil {
		fmt.Fprintln(p.out)
	}
	return n, err
}

func (p *progressReader) render(done bool) {
	if p.out == nil {
		return
	}
	now := time.Now()
	if !done && !p.last.IsZero() && now.Sub(p.last) < 200*time.Millisecond {
		return
	}
	p.last = now
	var msg string
	if p.total > 0 {
		pct := p.got * 100 / p.total
		if pct > 100 {
			pct = 100
		}
		msg = fmt.Sprintf("%s  %d%%  %s / %s", p.label, pct, humanBytes(p.got), humanBytes(p.total))
	} else {
		msg = fmt.Sprintf("%s  %s", p.label, humanBytes(p.got))
	}
	fmt.Fprintf(p.out, "\r%-64s", msg)
	if done {
		fmt.Fprintln(p.out)
	}
}

func humanBytes(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	default:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	}
}
