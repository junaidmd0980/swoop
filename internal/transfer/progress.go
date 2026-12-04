package transfer

import "io"

type ProgressReader struct {
	r        io.Reader
	done     int64
	total    int64
	onUpdate func(done, total int64)
}

func NewProgressReader(r io.Reader, total int64, onUpdate func(done, total int64)) *ProgressReader {
	return &ProgressReader{
		r:        r,
		total:    total,
		onUpdate: onUpdate,
	}
}

func (p *ProgressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	if n > 0 {
		p.done += int64(n)
		if p.onUpdate != nil {
			p.onUpdate(p.done, p.total)
		}
	}
	return n, err
}
